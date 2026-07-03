package llm

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// BulkheadCfg 控制舱壁(并发隔离)行为(.claude/llm-reliability.md §2.1)。
type BulkheadCfg struct {
	Concurrency int           // 同时允许的并发请求数,默认 20
	WaitTimeout time.Duration // 闸门满时的最长等待,默认 2s;超时返回 ErrBulkheadFull
}

// DefaultBulkheadCfg 默认舱壁配置。
func DefaultBulkheadCfg() BulkheadCfg {
	return BulkheadCfg{
		Concurrency: 20,
		WaitTimeout: 2 * time.Second,
	}
}

// bulkheadProvider 是装饰器栈中 Retry 外层、Breaker 内层的并发隔离装饰器。
//
// 用 buffered channel 当信号量实现 per-provider 并发上限。
//
//   - 拿到槽位才调用内层;拿不到则在 WaitTimeout 内等,超时立即拒绝。
//   - OpenAI 与 Ollama 各有独立 bulkhead,某家挂了不拖垮其它(provider 域按
//     provider 名构造各自实例,此处不感知"哪家",只是同一实例内隔离)。
//   - 流式请求:整个生命周期(建立流 → Close)持有槽位,避免长流挤占后续在线请求
//     的判断在调用方配置 Concurrency 时考虑。调用方必须 Close StreamReader,
//     否则槽位泄漏;StreamReader 契约已要求必须 Close。
type bulkheadProvider struct {
	inner Provider
	sem   chan struct{}
	wait  time.Duration
}

// NewBulkheadProvider 包装一个 Provider,叠加并发舱壁。
func NewBulkheadProvider(inner Provider, cfg BulkheadCfg) Provider {
	conc := cfg.Concurrency
	if conc <= 0 {
		conc = DefaultBulkheadCfg().Concurrency
	}
	wait := cfg.WaitTimeout
	if wait <= 0 {
		wait = DefaultBulkheadCfg().WaitTimeout
	}
	return &bulkheadProvider{
		inner: inner,
		sem:   make(chan struct{}, conc),
		wait:  wait,
	}
}

func (b *bulkheadProvider) Chat(ctx context.Context, req ChatReq) (ChatResp, error) {
	release, err := b.acquire(ctx)
	if err != nil {
		return ChatResp{}, err
	}
	defer release()
	return b.inner.Chat(ctx, req)
}

func (b *bulkheadProvider) StreamChat(ctx context.Context, req ChatReq) (StreamReader, error) {
	release, err := b.acquire(ctx)
	if err != nil {
		return nil, err
	}
	reader, err := b.inner.StreamChat(ctx, req)
	if err != nil {
		release()
		return nil, err
	}
	return &bulkheadStreamReader{inner: reader, release: release}, nil
}

func (b *bulkheadProvider) Embedding(ctx context.Context, req EmbedReq) (EmbedResp, error) {
	release, err := b.acquire(ctx)
	if err != nil {
		return EmbedResp{}, err
	}
	defer release()
	return b.inner.Embedding(ctx, req)
}

func (b *bulkheadProvider) Ping(ctx context.Context) error {
	release, err := b.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	return b.inner.Ping(ctx)
}

// acquire 拿一个并发槽位。返回的 release 必须被调用一次(幂等)。
func (b *bulkheadProvider) acquire(ctx context.Context) (func(), error) {
	timer := time.NewTimer(b.wait)
	defer timer.Stop()
	select {
	case b.sem <- struct{}{}:
		// 拿到槽位
		var once sync.Once
		return func() { once.Do(func() { <-b.sem }) }, nil
	case <-timer.C:
		return nil, fmt.Errorf("%w: concurrency=%d", ErrBulkheadFull, cap(b.sem))
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// bulkheadStreamReader 在 Close 时释放槽位;release 幂等。
type bulkheadStreamReader struct {
	inner   StreamReader
	release func()
	once    sync.Once
}

func (r *bulkheadStreamReader) Recv() (StreamChunk, error) {
	return r.inner.Recv()
}

func (r *bulkheadStreamReader) Close() error {
	err := r.inner.Close()
	r.once.Do(r.release)
	return err
}

// 编译期断言:确保 errors 导入被使用(ErrBulkheadFull 已用)。
var _ = errors.Is
