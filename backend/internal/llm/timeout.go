package llm

import (
	"context"
	"time"
)

// TimeoutCfg 控制整体调用超时(.claude/llm-reliability.md §2.2)。
//
// 不在 http.Client.Timeout 上设值(SSE 会被无差别掐),而是在 ctx 上注入。
//
// 同步在线路径(Chat/StreamChat/Ping)用 Sync;异步批量(Embedding)用 Async。
// Embedding 一批可能上千条,默认 10m 只是上限,跑完即返回,不会强行等满。
type TimeoutCfg struct {
	Sync  time.Duration // 在线对话/流式/Ping,默认 60s
	Async time.Duration // 批量 embedding,默认 10m
}

// DefaultTimeoutCfg 默认超时配置。
func DefaultTimeoutCfg() TimeoutCfg {
	return TimeoutCfg{
		Sync:  60 * time.Second,
		Async: 10 * time.Minute,
	}
}

// timeoutProvider 是装饰器栈最外层(Metrics 之内),为整个调用注入总超时。
//
//   - Chat/StreamChat/Ping 用 Sync;Embedding 用 Async。
//   - 流式:把 cancel 存入 StreamReader,Close 时调用;避免在 StreamChat 返回前
//     cancel 把流掐断。调用方必须 Close。
//   - 若父 ctx 已有更短 deadline,WithTimeout 会自动取较短者,不延长。
type timeoutProvider struct {
	inner Provider
	cfg   TimeoutCfg
}

// NewTimeoutProvider 包装一个 Provider,叠加总超时。
func NewTimeoutProvider(inner Provider, cfg TimeoutCfg) Provider {
	return &timeoutProvider{inner: inner, cfg: cfg}
}

func (t *timeoutProvider) Chat(ctx context.Context, req ChatReq) (ChatResp, error) {
	tctx, cancel := t.withSync(ctx)
	defer cancel()
	return t.inner.Chat(tctx, req)
}

func (t *timeoutProvider) StreamChat(ctx context.Context, req ChatReq) (StreamReader, error) {
	tctx, cancel := t.withSync(ctx)
	reader, err := t.inner.StreamChat(tctx, req)
	if err != nil {
		cancel()
		return nil, err
	}
	return &timeoutStreamReader{inner: reader, cancel: cancel}, nil
}

func (t *timeoutProvider) Embedding(ctx context.Context, req EmbedReq) (EmbedResp, error) {
	tctx, cancel := t.withAsync(ctx)
	defer cancel()
	return t.inner.Embedding(tctx, req)
}

func (t *timeoutProvider) Ping(ctx context.Context) error {
	tctx, cancel := t.withSync(ctx)
	defer cancel()
	return t.inner.Ping(tctx)
}

func (t *timeoutProvider) withSync(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, t.cfg.Sync)
}

func (t *timeoutProvider) withAsync(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, t.cfg.Async)
}

// timeoutStreamReader 在 Close 时取消超时 ctx。
//
// 注意:超时 ctx 到期时,正在进行的 inner.Recv 会收到 ctx 错误并返回,
// StreamReader 因此结束 —— 这是 "整体超时兜底" 的预期行为。
type timeoutStreamReader struct {
	inner  StreamReader
	cancel context.CancelFunc
}

func (r *timeoutStreamReader) Recv() (StreamChunk, error) {
	return r.inner.Recv()
}

func (r *timeoutStreamReader) Close() error {
	err := r.inner.Close()
	r.cancel()
	return err
}
