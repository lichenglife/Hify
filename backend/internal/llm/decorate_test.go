package llm

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"
)

// ── 装饰器叠加顺序验收 (.claude/llm-reliability.md §一) ───────────
//
// 验收标准 P0-LLM-002:调用顺序符合
//
//	Metrics → Timeout → Breaker → Bulkhead → Retry → RawProvider
//
// 下面用 *行为* 证明该顺序的关键不变量,而非断言类型嵌套(类型断言脆弱)。
// 每个不变量对应 spec §一「为什么是这个顺序」的一条理由:
// 若顺序写反,对应测试会失败。

// stackCfg 构造一个易于观察行为的完整可靠性配置:
//   - Retry 短退避(1ms),MaxAttempts=3
//   - Breaker 低阈值(MinRequests=4, FailureRatio=0.5),便于快速 trip
//   - Bulkhead 高并发(100),不干扰 retry/breaker 交互
//   - Timeout 长(30s),不干扰 retry/breaker 交互
//   - Metrics 用传入 logger(可观测)
func stackCfg(logger *slog.Logger) ReliabilityCfg {
	return ReliabilityCfg{
		Retry: RetryCfg{
			MaxAttempts: 3,
			BaseDelay:   time.Millisecond,
			MaxDelay:    2 * time.Millisecond,
		},
		Breaker: BreakerCfg{
			Name:            "fake/m",
			MinRequests:     4,
			FailureRatio:    0.5,
			Interval:        60 * time.Second,
			OpenTimeout:     50 * time.Millisecond,
			HalfOpenMaxReqs: 3,
		},
		Bulkhead: BulkheadCfg{Concurrency: 100, WaitTimeout: 5 * time.Second},
		Timeout:  TimeoutCfg{Sync: 30 * time.Second, Async: 30 * time.Second},
		Metrics:  MetricsCfg{Name: "fake/m", Logger: logger},
	}
}

// TestStack_HappyPath 验证完整栈在成功路径上原样返回结果、只调用一次内层。
func TestStack_HappyPath(t *testing.T) {
	fake := &fakeProvider{
		ChatFn: func(ctx context.Context, req ChatReq) (ChatResp, error) {
			return ChatResp{ID: "ok"}, nil
		},
	}
	p := WrapWithReliability(fake, stackCfg(nil))

	resp, err := p.Chat(context.Background(), ChatReq{Model: "m"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ID != "ok" {
		t.Errorf("resp = %+v", resp)
	}
	if fake.ChatCalls != 1 {
		t.Errorf("happy path should call inner exactly once, got %d", fake.ChatCalls)
	}
}

// TestStack_RetryInsideBreaker 证明「重试在熔断内层」(spec §一 理由 1)。
//
//   - 正确顺序(Breaker 在 Retry 外层):一次 Chat 调用 = 1 次 breaker.Execute,
//     内部由 Retry 重试 MaxAttempts=3 次。breaker 只计 1 次失败。
//     => 4 次失败调用才 trip,期间 raw 共被调 4×3 = 12 次;第 5 次返回 ErrBreakerOpen。
//   - 错误顺序(Retry 在 Breaker 外层):每次 Chat 会触发多次 breaker.Execute,
//     breaker 会提前 trip,raw 被调次数远小于 12。
//
// 断言 raw 调用次数 == 12,即可区分两种顺序。
func TestStack_RetryInsideBreaker(t *testing.T) {
	fake := &fakeProvider{
		ChatFn: func(ctx context.Context, req ChatReq) (ChatResp, error) {
			return ChatResp{}, retryableErr(503, "down")
		},
	}
	p := WrapWithReliability(fake, stackCfg(nil))

	openedAt := -1
	for call := 1; call <= 6; call++ {
		_, err := p.Chat(context.Background(), ChatReq{Model: "m"})
		if errors.Is(err, ErrBreakerOpen) {
			openedAt = call
			break
		}
	}
	if openedAt != 5 {
		t.Fatalf("breaker should open on call 5 (after 4 post-retry failures), opened at call %d", openedAt)
	}
	// 4 次调用 × 每次 3 次重试 = 12 次 raw 调用;第 5 次 short-circuit 不调用 raw。
	if fake.ChatCalls != 12 {
		t.Errorf("retry-inside-breaker: expected 12 raw calls (4×3), got %d; "+
			"order may be wrong (retry outside breaker)", fake.ChatCalls)
	}
}

// TestStack_BreakerShortCircuitsRaw 证明「熔断打开时 short-circuit,不调用内层」
// (spec §一 理由 3)。breaker 打开后,后续调用 raw 计数不再增长。
func TestStack_BreakerShortCircuitsRaw(t *testing.T) {
	fake := &fakeProvider{
		ChatFn: func(ctx context.Context, req ChatReq) (ChatResp, error) {
			return ChatResp{}, retryableErr(503, "down")
		},
	}
	p := WrapWithReliability(fake, stackCfg(nil))

	// 跑到熔断打开
	for {
		_, err := p.Chat(context.Background(), ChatReq{Model: "m"})
		if errors.Is(err, ErrBreakerOpen) {
			break
		}
	}
	callsAtOpen := fake.ChatCalls

	// 再打几次:raw 不应被调用
	for i := 0; i < 3; i++ {
		_, err := p.Chat(context.Background(), ChatReq{Model: "m"})
		if !errors.Is(err, ErrBreakerOpen) {
			t.Fatalf("call %d: expected ErrBreakerOpen, got %v", i, err)
		}
	}
	if fake.ChatCalls != callsAtOpen {
		t.Errorf("raw should not be called when breaker open: before=%d after=%d",
			callsAtOpen, fake.ChatCalls)
	}
}

// TestStack_TimeoutOutermost 证明「超时最外层」(spec §一 理由 4):
// 阻塞型 raw 被总超时 ctx 杀死,返回 DeadlineExceeded。
// 若 Timeout 装饰器缺失或位置错误,调用会永久阻塞 → 测试超时失败。
func TestStack_TimeoutOutermost(t *testing.T) {
	fake := &fakeProvider{
		ChatFn: blockForever,
	}
	cfg := stackCfg(nil)
	cfg.Timeout = TimeoutCfg{Sync: 50 * time.Millisecond, Async: 50 * time.Millisecond}
	p := WrapWithReliability(fake, cfg)

	done := make(chan error, 1)
	go func() {
		_, err := p.Chat(context.Background(), ChatReq{Model: "m"})
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("expected DeadlineExceeded from outermost timeout, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("call hung: timeout decorator not applied as outermost layer")
	}
}

// TestStack_MetricsSeesBreakerOpen 证明「Metrics 最外层」(spec §一 理由 5):
// 熔断打开返回 ErrBreakerOpen 时,Metrics 仍能记录该事件。
// 若 Metrics 在 Breaker 内层,breaker 打开时 short-circuit 不会触达 Metrics,无日志。
func TestStack_MetricsSeesBreakerOpen(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	fake := &fakeProvider{
		ChatFn: func(ctx context.Context, req ChatReq) (ChatResp, error) {
			return ChatResp{}, retryableErr(503, "down")
		},
	}
	p := WrapWithReliability(fake, stackCfg(logger))

	// 跑到熔断打开,再多打一次让 Metrics 记录 breaker_open
	for {
		_, err := p.Chat(context.Background(), ChatReq{Model: "m"})
		if errors.Is(err, ErrBreakerOpen) {
			break
		}
	}
	_, _ = p.Chat(context.Background(), ChatReq{Model: "m"})

	if !strings.Contains(buf.String(), "llm call failed") {
		t.Errorf("metrics must observe breaker-open event; log=%q", buf.String())
	}
	if !strings.Contains(buf.String(), "breaker_open") {
		t.Errorf("metrics must classify breaker-open as breaker_open; log=%q", buf.String())
	}
}

// TestStack_BulkheadBelowBreaker 证明「Bulkhead 在 Breaker 内层」(spec §一 理由 3):
// breaker 打开时,即使 bulkhead 并发=1,多个并发调用也应立即得到 ErrBreakerOpen
// 而非排队等 bulkhead 槽(因为 breaker 在外层先 short-circuit)。
func TestStack_BulkheadBelowBreaker(t *testing.T) {
	fake := &fakeProvider{
		ChatFn: func(ctx context.Context, req ChatReq) (ChatResp, error) {
			return ChatResp{}, retryableErr(503, "down")
		},
	}
	cfg := stackCfg(nil)
	cfg.Bulkhead = BulkheadCfg{Concurrency: 1, WaitTimeout: 5 * time.Second}
	p := WrapWithReliability(fake, cfg)

	// 先把 breaker 打开
	for {
		_, err := p.Chat(context.Background(), ChatReq{Model: "m"})
		if errors.Is(err, ErrBreakerOpen) {
			break
		}
	}
	callsAtOpen := fake.ChatCalls

	// 并发 5 个调用:breaker 打开应在外层 short-circuit,全部立即返回 ErrBreakerOpen,
	// 无人排队等 bulkhead 唯一槽位,raw 计数不增长。
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := p.Chat(context.Background(), ChatReq{Model: "m"})
			if !errors.Is(err, ErrBreakerOpen) {
				t.Errorf("expected ErrBreakerOpen, got %v", err)
			}
		}()
	}
	wg.Wait()

	if fake.ChatCalls != callsAtOpen {
		t.Errorf("raw should not be called when breaker open: before=%d after=%d",
			callsAtOpen, fake.ChatCalls)
	}
}
