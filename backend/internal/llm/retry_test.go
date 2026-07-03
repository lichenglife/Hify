package llm

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// ── Retry 装饰器 ──────────────────────────────────────────────────

func TestRetry_NoRetry_OnNonRetryable(t *testing.T) {
	fake := &fakeProvider{
		ChatFn: func(ctx context.Context, req ChatReq) (ChatResp, error) {
			return ChatResp{}, nonRetryableErr(400, "bad request")
		},
	}
	p := NewRetryProvider(fake, shortRetryCfg(3))

	_, err := p.Chat(context.Background(), ChatReq{Model: "m"})
	// 非可重试错误应原样返回(仍是 *Error,Status=400,Retryable=false)。
	var le *Error
	if !errors.As(err, &le) || le.Status != 400 || le.Retryable {
		t.Errorf("expected original 400 non-retryable error, got %v", err)
	}
	if fake.ChatCalls != 1 {
		t.Errorf("expected 1 call (no retry on non-retryable), got %d", fake.ChatCalls)
	}
}

func TestRetry_RetriesThenSucceeds(t *testing.T) {
	// 前 2 次失败,第 3 次成功
	chatFn := errAfter(2, retryableErr(503, "down"))
	fake := &fakeProvider{
		ChatFn: func(ctx context.Context, req ChatReq) (ChatResp, error) {
			if err := chatFn(); err != nil {
				return ChatResp{}, err
			}
			return ChatResp{ID: "ok"}, nil
		},
	}
	p := NewRetryProvider(fake, shortRetryCfg(3))

	resp, err := p.Chat(context.Background(), ChatReq{Model: "m"})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if resp.ID != "ok" {
		t.Errorf("resp = %+v", resp)
	}
	if fake.ChatCalls != 3 {
		t.Errorf("expected 3 calls, got %d", fake.ChatCalls)
	}
}

func TestRetry_ExhaustsAndReturnsLastError(t *testing.T) {
	fake := &fakeProvider{
		ChatFn: func(ctx context.Context, req ChatReq) (ChatResp, error) {
			return ChatResp{}, retryableErr(503, "down")
		},
	}
	p := NewRetryProvider(fake, shortRetryCfg(3))

	_, err := p.Chat(context.Background(), ChatReq{Model: "m"})
	if err == nil {
		t.Fatal("expected error")
	}
	if fake.ChatCalls != 3 {
		t.Errorf("expected 3 attempts, got %d", fake.ChatCalls)
	}
	// 最终错误应 wrap 了原始 503
	var le *Error
	if !errors.As(err, &le) || le.Status != 503 {
		t.Errorf("expected wrapped 503, got %v", err)
	}
}

func TestRetry_RespectsContextCancel(t *testing.T) {
	// 用真实退避(非 short)验证 ctx 取消立即打断
	fake := &fakeProvider{
		ChatFn: func(ctx context.Context, req ChatReq) (ChatResp, error) {
			return ChatResp{}, retryableErr(503, "down")
		},
	}
	p := NewRetryProvider(fake, RetryCfg{
		MaxAttempts: 100,
		BaseDelay:   500 * time.Millisecond,
		MaxDelay:    5 * time.Second,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := p.Chat(ctx, ChatReq{Model: "m"})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("expected DeadlineExceeded, got %v", err)
	}
	// 应该在第一次退避等待中被取消,而不是跑满 100 次
	if fake.ChatCalls > 5 {
		t.Errorf("expected few calls before cancel, got %d", fake.ChatCalls)
	}
}

func TestRetry_StreamRetryOnlyBeforeFirstByte(t *testing.T) {
	calls := 0
	fake := &fakeProvider{
		StreamFn: func(ctx context.Context, req ChatReq) (StreamReader, error) {
			calls++
			if calls < 2 {
				// 建立流失败 → 可重试
				return nil, retryableErr(503, "down")
			}
			// 第 2 次建立成功
			return newFakeStreamReader([]StreamChunk{{Delta: "hi"}}), nil
		},
	}
	p := NewRetryProvider(fake, shortRetryCfg(3))

	reader, err := p.StreamChat(context.Background(), ChatReq{Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()

	chunk, err := reader.Recv()
	if err != nil {
		t.Fatalf("recv: %v", err)
	}
	if chunk.Delta != "hi" {
		t.Errorf("delta = %q", chunk.Delta)
	}
	if calls != 2 {
		t.Errorf("expected 2 stream attempts, got %d", calls)
	}
}

func TestRetry_PrefersRetryAfterFrom429(t *testing.T) {
	// 用独立计数器判断"第几次调用":fakeProvider.Chat 会在调用 ChatFn 之前
	// 先自增 ChatCalls,因此不能用 fake.ChatCalls==0 判定首次。
	var attempts int32
	var delays []time.Duration
	start := time.Now()
	fake := &fakeProvider{
		ChatFn: func(ctx context.Context, req ChatReq) (ChatResp, error) {
			n := atomic.AddInt32(&attempts, 1)
			if n == 1 {
				// 首次:429 带 RetryAfter=20ms
				return ChatResp{}, &Error{
					Provider: "fake", Status: 429, Retryable: true,
					RetryAfter: 20 * time.Millisecond,
				}
			}
			delays = append(delays, time.Since(start))
			return ChatResp{ID: "ok"}, nil
		},
	}
	p := NewRetryProvider(fake, RetryCfg{
		MaxAttempts: 2,
		BaseDelay:   5 * time.Second, // 故意很大,验证 RetryAfter 优先
		MaxDelay:    30 * time.Second,
	})

	resp, err := p.Chat(context.Background(), ChatReq{Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.ID != "ok" {
		t.Errorf("resp = %+v", resp)
	}
	// 第 2 次调用应发生在 ~20ms 后,而不是 5s 后
	if len(delays) != 1 || delays[0] > 500*time.Millisecond {
		t.Errorf("RetryAfter not honored; delays=%v", delays)
	}
}

func TestRetry_PingRetries(t *testing.T) {
	pingFn := errAfter(1, retryableErr(503, "down"))
	fake := &fakeProvider{
		PingFn: func(ctx context.Context) error {
			return pingFn()
		},
	}
	p := NewRetryProvider(fake, shortRetryCfg(3))
	if err := p.Ping(context.Background()); err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if fake.PingCalls != 2 {
		t.Errorf("expected 2 ping calls, got %d", fake.PingCalls)
	}
}

// ── Timeout 装饰器 ───────────────────────────────────────────────

func TestTimeout_KillsLongChat(t *testing.T) {
	fake := &fakeProvider{
		ChatFn: blockForever,
	}
	p := NewTimeoutProvider(fake, TimeoutCfg{
		Sync:  50 * time.Millisecond,
		Async: 50 * time.Millisecond,
	})

	_, err := p.Chat(context.Background(), ChatReq{Model: "m"})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("expected DeadlineExceeded, got %v", err)
	}
}

func TestTimeout_PassesWhenFast(t *testing.T) {
	fake := &fakeProvider{
		ChatFn: func(ctx context.Context, req ChatReq) (ChatResp, error) {
			return ChatResp{ID: "ok"}, nil
		},
	}
	p := NewTimeoutProvider(fake, TimeoutCfg{
		Sync:  5 * time.Second,
		Async: 5 * time.Second,
	})
	resp, err := p.Chat(context.Background(), ChatReq{Model: "m"})
	if err != nil || resp.ID != "ok" {
		t.Fatalf("unexpected: %v / %+v", err, resp)
	}
}

func TestTimeout_EmbeddingUsesAsync(t *testing.T) {
	calledWithLongDeadline := false
	fake := &fakeProvider{
		EmbedFn: func(ctx context.Context, req EmbedReq) (EmbedResp, error) {
			_, ok := ctx.Deadline()
			if ok {
				// Async 应该比 Sync 长
				dl, _ := ctx.Deadline()
				if time.Until(dl) > 100*time.Millisecond {
					calledWithLongDeadline = true
				}
			}
			return EmbedResp{}, nil
		},
	}
	p := NewTimeoutProvider(fake, TimeoutCfg{
		Sync:  100 * time.Millisecond,
		Async: 5 * time.Second,
	})
	_, err := p.Embedding(context.Background(), EmbedReq{Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	if !calledWithLongDeadline {
		t.Error("embedding should use Async (long) timeout")
	}
}

func TestTimeout_StreamCloseCancelsContext(t *testing.T) {
	cancelCalled := make(chan struct{}, 1)
	fake := &fakeProvider{
		StreamFn: func(ctx context.Context, req ChatReq) (StreamReader, error) {
			return newFakeStreamReader([]StreamChunk{{Delta: "x"}}), nil
		},
	}
	p := NewTimeoutProvider(fake, TimeoutCfg{
		Sync: 5 * time.Second,
	})
	reader, err := p.StreamChat(context.Background(), ChatReq{Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	// 接住底层 reader,替换 cancel 探测
	tsr, ok := reader.(*timeoutStreamReader)
	if !ok {
		t.Fatalf("expected *timeoutStreamReader, got %T", reader)
	}
	orig := tsr.cancel
	tsr.cancel = func() {
		orig()
		select {
		case cancelCalled <- struct{}{}:
		default:
		}
	}

	_, _ = reader.Recv()
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-cancelCalled:
	case <-time.After(time.Second):
		t.Fatal("Close should cancel the timeout ctx")
	}
}

// ── Bulkhead 装饰器 ──────────────────────────────────────────────

func TestBulkhead_LimitsConcurrency(t *testing.T) {
	inflight := int32(0)
	maxInflight := int32(0)
	fake := &fakeProvider{
		ChatFn: func(ctx context.Context, req ChatReq) (ChatResp, error) {
			n := addAndMax(&inflight, &maxInflight, 1)
			time.Sleep(30 * time.Millisecond)
			atomic.AddInt32(&inflight, -1) // 必须原子,与 addAndMax 的原子自增配对
			_ = n
			return ChatResp{ID: "ok"}, nil
		},
	}
	p := NewBulkheadProvider(fake, BulkheadCfg{Concurrency: 2, WaitTimeout: 5 * time.Second})

	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = p.Chat(context.Background(), ChatReq{Model: "m"})
		}()
	}
	wg.Wait()

	if maxInflight > 2 {
		t.Errorf("concurrency exceeded limit: max=%d", maxInflight)
	}
}

func TestBulkhead_RejectsWhenFull(t *testing.T) {
	block := make(chan struct{})
	fake := &fakeProvider{
		ChatFn: func(ctx context.Context, req ChatReq) (ChatResp, error) {
			<-block
			return ChatResp{ID: "ok"}, nil
		},
	}
	p := NewBulkheadProvider(fake, BulkheadCfg{Concurrency: 1, WaitTimeout: 50 * time.Millisecond})

	// 第 1 个请求占住唯一槽位
	go func() { _, _ = p.Chat(context.Background(), ChatReq{Model: "m"}) }()
	time.Sleep(20 * time.Millisecond) // 等它拿到槽

	_, err := p.Chat(context.Background(), ChatReq{Model: "m"})
	if !errors.Is(err, ErrBulkheadFull) {
		t.Errorf("expected ErrBulkheadFull, got %v", err)
	}
	close(block)
}

func TestBulkhead_StreamReleasesSlotOnClose(t *testing.T) {
	fake := &fakeProvider{
		StreamFn: func(ctx context.Context, req ChatReq) (StreamReader, error) {
			return newFakeStreamReader([]StreamChunk{{Delta: "x"}}), nil
		},
	}
	p := NewBulkheadProvider(fake, BulkheadCfg{Concurrency: 1, WaitTimeout: 100 * time.Millisecond})

	reader, err := p.StreamChat(context.Background(), ChatReq{Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	// 槽位被流占用 → 第二个请求应被拒
	_, err = p.Chat(context.Background(), ChatReq{Model: "m"})
	if !errors.Is(err, ErrBulkheadFull) {
		t.Errorf("expected bulkhead full while stream open, got %v", err)
	}
	// Close 后槽位释放
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	// 现在应该能拿到槽
	_, err = p.Chat(context.Background(), ChatReq{Model: "m"})
	if err != nil {
		t.Errorf("expected slot freed after Close, got %v", err)
	}
}

// addAndMax 原子自增并追踪最大值,返回新值。
func addAndMax(cur, max *int32, delta int32) int32 {
	// 简化实现:测试场景下 5 个 goroutine,竞争可接受
	v := atomic.AddInt32(cur, delta)
	for {
		m := atomic.LoadInt32(max)
		if v <= m || atomic.CompareAndSwapInt32(max, m, v) {
			break
		}
	}
	return v
}
