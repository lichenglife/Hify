package llm

import (
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"time"
)

// ── 测试用 fake Provider ──────────────────────────────────────────

// fakeProvider 是可控的 Provider 实现,用于装饰器测试。
//
// 通过 ChatFn / EmbedFn / PingFn / StreamFn 注入每次调用的行为。
// ChatCalls 等计数器记录调用次数,供断言重试/熔断行为。
type fakeProvider struct {
	mu sync.Mutex

	ChatCalls    int
	EmbedCalls   int
	PingCalls    int
	StreamCalls  int

	ChatFn   func(ctx context.Context, req ChatReq) (ChatResp, error)
	EmbedFn  func(ctx context.Context, req EmbedReq) (EmbedResp, error)
	PingFn   func(ctx context.Context) error
	StreamFn func(ctx context.Context, req ChatReq) (StreamReader, error)
}

func (f *fakeProvider) Chat(ctx context.Context, req ChatReq) (ChatResp, error) {
	f.mu.Lock()
	f.ChatCalls++
	fn := f.ChatFn
	f.mu.Unlock()
	if fn == nil {
		return ChatResp{}, nil
	}
	return fn(ctx, req)
}

func (f *fakeProvider) StreamChat(ctx context.Context, req ChatReq) (StreamReader, error) {
	f.mu.Lock()
	f.StreamCalls++
	fn := f.StreamFn
	f.mu.Unlock()
	if fn == nil {
		return &fakeStreamReader{chunks: []StreamChunk{}, closed: make(chan struct{})}, nil
	}
	return fn(ctx, req)
}

func (f *fakeProvider) Embedding(ctx context.Context, req EmbedReq) (EmbedResp, error) {
	f.mu.Lock()
	f.EmbedCalls++
	fn := f.EmbedFn
	f.mu.Unlock()
	if fn == nil {
		return EmbedResp{}, nil
	}
	return fn(ctx, req)
}

func (f *fakeProvider) Ping(ctx context.Context) error {
	f.mu.Lock()
	f.PingCalls++
	fn := f.PingFn
	f.mu.Unlock()
	if fn == nil {
		return nil
	}
	return fn(ctx)
}

// fakeStreamReader 是可控的流式 reader。
type fakeStreamReader struct {
	chunks []StreamChunk
	idx    int
	closed chan struct{}
	once   sync.Once
	recvFn func() (StreamChunk, error)
}

func newFakeStreamReader(chunks []StreamChunk) *fakeStreamReader {
	return &fakeStreamReader{chunks: chunks, closed: make(chan struct{})}
}

func (r *fakeStreamReader) Recv() (StreamChunk, error) {
	if r.recvFn != nil {
		return r.recvFn()
	}
	if r.idx >= len(r.chunks) {
		return StreamChunk{}, io.EOF
	}
	c := r.chunks[r.idx]
	r.idx++
	return c, nil
}

func (r *fakeStreamReader) Close() error {
	r.once.Do(func() { close(r.closed) })
	return nil
}

// errAfter 返回一个函数:前 n 次返回 err,之后返回 nil。
// 用于测试重试行为:连续失败 N 次后第 N+1 次成功。
func errAfter(n int, err error) func() error {
	var calls int32
	return func() error {
		if atomic.AddInt32(&calls, 1) <= int32(n) {
			return err
		}
		return nil
	}
}

// retryableErr 返回一个标记为可重试的 *Error。
func retryableErr(status int, msg string) *Error {
	return &Error{
		Provider:  "fake",
		Status:    status,
		Msg:       msg,
		Retryable: true,
	}
}

// nonRetryableErr 返回一个不可重试的 *Error(模拟 400/401)。
func nonRetryableErr(status int, msg string) *Error {
	return &Error{
		Provider:  "fake",
		Status:    status,
		Msg:       msg,
		Retryable: false,
	}
}

// shortRetryCfg 返回不阻塞测试的重试配置(极短退避)。
func shortRetryCfg(maxAttempts int) RetryCfg {
	return RetryCfg{
		MaxAttempts: maxAttempts,
		BaseDelay:   time.Millisecond,
		MaxDelay:    2 * time.Millisecond,
	}
}

// blockForever 模拟"阻塞直到 ctx 取消"的 provider,用于测试超时。
// 签名必须匹配 ChatFn (func(ctx, ChatReq) (ChatResp, error))。
func blockForever(ctx context.Context, _ ChatReq) (ChatResp, error) {
	<-ctx.Done()
	return ChatResp{}, ctx.Err()
}

var _ = errors.New
