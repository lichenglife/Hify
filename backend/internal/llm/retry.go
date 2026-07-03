package llm

import (
	"context"
	"errors"
	"fmt"
	"time"

	"math/rand/v2"
)

// RetryCfg 控制重试装饰器行为(.claude/llm-reliability.md §2.3)。
//
// 同步在线路径与异步批量路径共享同一份装饰器代码,通过 cfg 区分默认值:
//
//	sync: MaxAttempts=3, BaseDelay=500ms, MaxDelay=5s
//	async: MaxAttempts=6, BaseDelay=500ms, MaxDelay=60s
type RetryCfg struct {
	MaxAttempts int           // 含首次调用;MaxAttempts=1 表示不重试
	BaseDelay  time.Duration // 退避基准
	MaxDelay   time.Duration // 退避上限
}

// DefaultSyncRetryCfg 在线对话/流式/Ping 默认重试配置。
func DefaultSyncRetryCfg() RetryCfg {
	return RetryCfg{
		MaxAttempts: 3,
		BaseDelay:   500 * time.Millisecond,
		MaxDelay:    5 * time.Second,
	}
}

// DefaultAsyncRetryCfg 批量 embedding / 异步任务默认重试配置。
func DefaultAsyncRetryCfg() RetryCfg {
	return RetryCfg{
		MaxAttempts: 6,
		BaseDelay:   500 * time.Millisecond,
		MaxDelay:    60 * time.Second,
	}
}

// retryProvider 是装饰器栈最内层(紧贴 RawProvider)。
//
// 设计要点(.claude/llm-reliability.md §2.3):
//   - 只在 IsRetryable(err) 为 true 时重试;4xx 非 429 立即返回。
//   - 429 若带 RetryAfter(>0)优先使用服务端指示,否则走指数退避 + jitter。
//   - 流式只在"建立流"阶段重试;一旦拿到 StreamReader,后续 Recv 不重试。
//   - 每次 sleep 都监听 ctx.Done(),用户取消立即返回。
//   - 不重新计算 ctx 剩余时间交给上层(TimeoutProvider 用总超时兜底)。
type retryProvider struct {
	inner     Provider
	cfg       RetryCfg
	nextDelay func(attempt int, prev time.Duration) time.Duration
}

// NewRetryProvider 包装一个 Provider,叠加重试逻辑。
func NewRetryProvider(inner Provider, cfg RetryCfg) Provider {
	rp := &retryProvider{inner: inner, cfg: cfg}
	rp.nextDelay = rp.decorrelatedJitter
	return rp
}

func (rp *retryProvider) Chat(ctx context.Context, req ChatReq) (ChatResp, error) {
	var lastErr error
	prev := rp.cfg.BaseDelay
	for attempt := 0; attempt < rp.cfg.MaxAttempts; attempt++ {
		resp, err := rp.inner.Chat(ctx, req)
		if err == nil {
			return resp, nil
		}
		if !IsRetryable(err) {
			return resp, err
		}
		lastErr = err

		if attempt == rp.cfg.MaxAttempts-1 {
			break // 最后一次,不再 sleep
		}
		wait := rp.waitDuration(err, attempt, prev)
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return ChatResp{}, ctx.Err()
		}
		prev = wait
	}
	return ChatResp{}, fmt.Errorf("llm: retry exhausted after %d attempts: %w", rp.cfg.MaxAttempts, lastErr)
}

func (rp *retryProvider) StreamChat(ctx context.Context, req ChatReq) (StreamReader, error) {
	var lastErr error
	prev := rp.cfg.BaseDelay
	for attempt := 0; attempt < rp.cfg.MaxAttempts; attempt++ {
		reader, err := rp.inner.StreamChat(ctx, req)
		if err == nil {
			// 流建立成功:后续 Recv 报错不再重试(部分内容可能已吐出)。
			return reader, nil
		}
		if !IsRetryable(err) {
			return nil, err
		}
		lastErr = err

		if attempt == rp.cfg.MaxAttempts-1 {
			break
		}
		wait := rp.waitDuration(err, attempt, prev)
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		prev = wait
	}
	return nil, fmt.Errorf("llm: stream retry exhausted after %d attempts: %w", rp.cfg.MaxAttempts, lastErr)
}

func (rp *retryProvider) Embedding(ctx context.Context, req EmbedReq) (EmbedResp, error) {
	var lastErr error
	prev := rp.cfg.BaseDelay
	for attempt := 0; attempt < rp.cfg.MaxAttempts; attempt++ {
		resp, err := rp.inner.Embedding(ctx, req)
		if err == nil {
			return resp, nil
		}
		if !IsRetryable(err) {
			return resp, err
		}
		lastErr = err

		if attempt == rp.cfg.MaxAttempts-1 {
			break
		}
		wait := rp.waitDuration(err, attempt, prev)
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return EmbedResp{}, ctx.Err()
		}
		prev = wait
	}
	return EmbedResp{}, fmt.Errorf("llm: embedding retry exhausted after %d attempts: %w", rp.cfg.MaxAttempts, lastErr)
}

func (rp *retryProvider) Ping(ctx context.Context) error {
	var lastErr error
	prev := rp.cfg.BaseDelay
	for attempt := 0; attempt < rp.cfg.MaxAttempts; attempt++ {
		err := rp.inner.Ping(ctx)
		if err == nil {
			return nil
		}
		if !IsRetryable(err) {
			return err
		}
		lastErr = err

		if attempt == rp.cfg.MaxAttempts-1 {
			break
		}
		wait := rp.waitDuration(err, attempt, prev)
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return ctx.Err()
		}
		prev = wait
	}
	return fmt.Errorf("llm: ping retry exhausted after %d attempts: %w", rp.cfg.MaxAttempts, lastErr)
}

// waitDuration 决定本次重试前的等待时间。
//
//   - 若 err 是带 RetryAfter(>0) 的 *Error(如 429),优先采用服务端指示。
//   - 否则走 Decorrelated Jitter:下次延迟在 [BaseDelay, min(MaxDelay, prev*3)] 内随机。
func (rp *retryProvider) waitDuration(err error, attempt int, prev time.Duration) time.Duration {
	var le *Error
	if errors.As(err, &le) && le.RetryAfter > 0 {
		return le.RetryAfter
	}
	return rp.nextDelay(attempt, prev)
}

// decorrelatedJitter 实现 AWS 推荐的去相关抖动。
//
// 公式:next = uniform([BaseDelay, min(MaxDelay, prev*3)])
func (rp *retryProvider) decorrelatedJitter(_ int, prev time.Duration) time.Duration {
	upper := prev * 3
	if upper > rp.cfg.MaxDelay {
		upper = rp.cfg.MaxDelay
	}
	if upper < rp.cfg.BaseDelay {
		upper = rp.cfg.BaseDelay
	}
	span := int64(upper - rp.cfg.BaseDelay)
	if span <= 0 {
		return rp.cfg.BaseDelay
	}
	return rp.cfg.BaseDelay + time.Duration(rand.Int64N(span+1))
}
