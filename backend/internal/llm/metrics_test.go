package llm

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

// ── Metrics 装饰器 (.claude/llm-reliability.md §4) ─────────────────

// TestClassifyForMetrics 直接验证错误→outcome/level 的纯函数映射,
// 这是指标埋点正确性的核心,不依赖日志格式。
func TestClassifyForMetrics(t *testing.T) {
	cases := []struct {
		name        string
		err         error
		wantOutcome string
		wantLevel   slog.Level
	}{
		{"breaker open", ErrBreakerOpen, "breaker_open", slog.LevelWarn},
		{"bulkhead full", ErrBulkheadFull, "bulkhead_full", slog.LevelWarn},
		{"stream idle", ErrStreamIdleTimeout, "stream_idle", slog.LevelWarn},
		{"timeout", context.DeadlineExceeded, "timeout", slog.LevelWarn},
		{"canceled", context.Canceled, "canceled", slog.LevelInfo},
		{"retryable exhausted", retryableErr(503, "down"), "retryable_err", slog.LevelError},
		{"client error", nonRetryableErr(400, "bad"), "client_error", slog.LevelWarn},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			outcome, level := classifyForMetrics(c.err)
			if outcome != c.wantOutcome {
				t.Errorf("outcome=%q want %q", outcome, c.wantOutcome)
			}
			if level != c.wantLevel {
				t.Errorf("level=%v want %v", level, c.wantLevel)
			}
		})
	}
}

// TestMetrics_RecordsOkOnSuccess 验证成功路径记录 ok 日志并带 provider 维度。
func TestMetrics_RecordsOkOnSuccess(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	fake := &fakeProvider{
		ChatFn: func(ctx context.Context, req ChatReq) (ChatResp, error) {
			return ChatResp{ID: "ok"}, nil
		},
	}
	p := NewMetricsProvider(fake, MetricsCfg{Name: "fake/m", Logger: logger})

	resp, err := p.Chat(context.Background(), ChatReq{Model: "m"})
	if err != nil || resp.ID != "ok" {
		t.Fatalf("unexpected: %v / %+v", err, resp)
	}
	if !strings.Contains(buf.String(), "llm call ok") {
		t.Errorf("expected ok log, got %q", buf.String())
	}
	if !strings.Contains(buf.String(), "provider=fake/m") {
		t.Errorf("expected provider dimension, got %q", buf.String())
	}
}

// TestMetrics_RetryableErrLoggedAtErrorLevel 验证可重试错误耗尽按 Error 级别记录
// (值得告警)。
func TestMetrics_RetryableErrLoggedAtErrorLevel(t *testing.T) {
	buf := &bytes.Buffer{}
	// 只放行 Error 及以上:Warn/Info 会被丢弃。
	logger := slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelError}))
	fake := &fakeProvider{
		ChatFn: func(ctx context.Context, req ChatReq) (ChatResp, error) {
			return ChatResp{}, retryableErr(503, "down")
		},
	}
	p := NewMetricsProvider(fake, MetricsCfg{Name: "fake/m", Logger: logger})

	_, err := p.Chat(context.Background(), ChatReq{Model: "m"})
	// 错误应原样穿透,不被 metrics 吞掉。
	var le *Error
	if !errors.As(err, &le) || le.Status != 503 {
		t.Fatalf("error must pass through unchanged, got %v", err)
	}
	if !strings.Contains(buf.String(), "llm call failed") {
		t.Errorf("retryable_err should be logged at Error level; got %q", buf.String())
	}
}

// TestMetrics_ClientErrorBelowErrorLevel 验证客户端错误(4xx)按 Warn 记录,
// 在 Error 级别过滤下不应出现(业务侧问题,不告警)。
func TestMetrics_ClientErrorBelowErrorLevel(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelError}))
	fake := &fakeProvider{
		ChatFn: func(ctx context.Context, req ChatReq) (ChatResp, error) {
			return ChatResp{}, nonRetryableErr(400, "bad")
		},
	}
	p := NewMetricsProvider(fake, MetricsCfg{Name: "fake/m", Logger: logger})

	_, _ = p.Chat(context.Background(), ChatReq{Model: "m"})
	if buf.Len() > 0 {
		t.Errorf("client_error is Warn, should be filtered at Error level; got %q", buf.String())
	}
}

// TestMetrics_NilLoggerDoesNotPanic 验证未注入 logger 时使用 discard 兜底,不 panic,
// 且错误仍原样穿透给上层。
func TestMetrics_NilLoggerDoesNotPanic(t *testing.T) {
	fake := &fakeProvider{
		ChatFn: func(ctx context.Context, req ChatReq) (ChatResp, error) {
			return ChatResp{}, ErrBreakerOpen
		},
	}
	p := NewMetricsProvider(fake, MetricsCfg{Name: "fake/m"}) // Logger=nil

	_, err := p.Chat(context.Background(), ChatReq{Model: "m"})
	if !errors.Is(err, ErrBreakerOpen) {
		t.Fatalf("error must pass through unchanged, got %v", err)
	}
}
