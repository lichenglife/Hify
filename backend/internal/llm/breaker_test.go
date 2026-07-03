package llm

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// ── Breaker 装饰器 (.claude/llm-reliability.md §2.4a) ─────────────

// breakerCfg 是测试用的小窗口熔断配置,便于快速触发 trip / half-open。
func breakerCfg() BreakerCfg {
	return BreakerCfg{
		Name:            "fake/m",
		MinRequests:     4,
		FailureRatio:    0.5,
		Interval:        60 * time.Second,
		OpenTimeout:     50 * time.Millisecond, // 短:方便测 half-open 恢复
		HalfOpenMaxReqs: 3,
	}
}

// TestBreaker_TripsOnRetryableFailures 验证:连续可重试失败达阈值后熔断打开,
// 后续请求被 short-circuit 返回 ErrBreakerOpen,且不再调用内层。
func TestBreaker_TripsOnRetryableFailures(t *testing.T) {
	fake := &fakeProvider{
		ChatFn: func(ctx context.Context, req ChatReq) (ChatResp, error) {
			return ChatResp{}, retryableErr(503, "down")
		},
	}
	p := NewBreakerProvider(fake, breakerCfg(), nil)

	// MinRequests=4, FailureRatio=0.5:4 次全失败应让 ReadyToTrip 返回 true。
	for i := 0; i < 4; i++ {
		if _, err := p.Chat(context.Background(), ChatReq{Model: "m"}); err == nil {
			t.Fatalf("call %d: expected retryable error, got nil", i)
		}
	}
	if fake.ChatCalls != 4 {
		t.Fatalf("expected 4 inner calls before open, got %d", fake.ChatCalls)
	}

	// 第 5 次:熔断 Open,short-circuit,内层不应被调用。
	_, err := p.Chat(context.Background(), ChatReq{Model: "m"})
	if !errors.Is(err, ErrBreakerOpen) {
		t.Fatalf("expected ErrBreakerOpen after trip, got %v", err)
	}
	if fake.ChatCalls != 4 {
		t.Fatalf("inner must not be called when breaker open; calls=%d", fake.ChatCalls)
	}
}

// TestBreaker_DoesNotTripOnNonRetryable 验证:4xx 非可重试错误不计入失败统计
// (IsExcluded),即使用户连续传错参数也不会把 provider 熔了。
func TestBreaker_DoesNotTripOnNonRetryable(t *testing.T) {
	fake := &fakeProvider{
		ChatFn: func(ctx context.Context, req ChatReq) (ChatResp, error) {
			return ChatResp{}, nonRetryableErr(400, "bad request")
		},
	}
	p := NewBreakerProvider(fake, breakerCfg(), nil)

	for i := 0; i < 6; i++ {
		_, err := p.Chat(context.Background(), ChatReq{Model: "m"})
		// 应始终是原始 400,而非 ErrBreakerOpen(熔断未打开)。
		if errors.Is(err, ErrBreakerOpen) {
			t.Fatalf("call %d: breaker should not trip on non-retryable 4xx", i)
		}
		var le *Error
		if !errors.As(err, &le) || le.Status != 400 {
			t.Fatalf("call %d: expected 400 *Error, got %v", i, err)
		}
	}
	if fake.ChatCalls != 6 {
		t.Fatalf("breaker must not short-circuit non-retryable errors; inner calls=%d", fake.ChatCalls)
	}
}

// TestBreaker_HalfOpenRecovery 验证:熔断打开后等待 OpenTimeout,
// 进入 half-open;放行试探请求,成功后恢复 closed。
func TestBreaker_HalfOpenRecovery(t *testing.T) {
	var fail int32
	fake := &fakeProvider{
		ChatFn: func(ctx context.Context, req ChatReq) (ChatResp, error) {
			// atomic.AddInt32 返回自增后的值:1..4 时失败,第 5 次起成功。
			if atomic.AddInt32(&fail, 1) <= 4 {
				return ChatResp{}, retryableErr(503, "down")
			}
			return ChatResp{ID: "ok"}, nil
		},
	}
	p := NewBreakerProvider(fake, breakerCfg(), nil)

	// 触发熔断
	for i := 0; i < 4; i++ {
		_, _ = p.Chat(context.Background(), ChatReq{Model: "m"})
	}
	// 确认已 Open
	if _, err := p.Chat(context.Background(), ChatReq{Model: "m"}); !errors.Is(err, ErrBreakerOpen) {
		t.Fatalf("expected open, got %v", err)
	}

	// 等 OpenTimeout → half-open;试探请求应被放行并成功
	time.Sleep(80 * time.Millisecond)
	resp, err := p.Chat(context.Background(), ChatReq{Model: "m"})
	if err != nil {
		t.Fatalf("half-open probe should succeed, got %v", err)
	}
	if resp.ID != "ok" {
		t.Fatalf("unexpected resp: %+v", resp)
	}
}
