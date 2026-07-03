package llm

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// metricsProvider 是装饰器栈最外层,记录每次调用的成败/延迟/重试/熔断/舱壁指标。
//
// 阶段 0 先用 slog 结构化日志(.claude/llm-reliability.md §4);二期再接 Prometheus。
//
// 记录维度:provider name(由 cfg.Name 传入)、model(从 req 取)、method、outcome、latency_ms。
// outcome 取值:
//
//	ok              调用成功
//	client_error    不可重试错误(4xx 非 429 / ctx 取消) —— Warn
//	retryable_err   可重试错误但最终失败(重试耗尽) —— Error
//	breaker_open    熔断打开 —— Warn
//	bulkhead_full   舱壁满 —— Warn
//	timeout         总超时 —— Warn
//	stream_idle     流式空闲超时 —— Warn
type metricsProvider struct {
	inner  Provider
	logger *slog.Logger
	name   string
}

// MetricsCfg 控制 metrics 装饰器。
type MetricsCfg struct {
	Name   string
	Logger *slog.Logger
}

// NewMetricsProvider 包装一个 Provider,叠加指标埋点。
func NewMetricsProvider(inner Provider, cfg MetricsCfg) Provider {
	logger := cfg.Logger
	if logger == nil {
		// 未注入 logger 时用丢弃 logger,避免 nil 解引用;生产由 provider.Service 注入。
		logger = slog.New(slog.NewTextHandler(&discardWriter{}, &slog.HandlerOptions{Level: slog.LevelError + 1}))
	}
	return &metricsProvider{inner: inner, logger: logger, name: cfg.Name}
}

func (m *metricsProvider) Chat(ctx context.Context, req ChatReq) (ChatResp, error) {
	start := time.Now()
	resp, err := m.inner.Chat(ctx, req)
	m.record(ctx, "chat", req.Model, start, err)
	return resp, err
}

func (m *metricsProvider) StreamChat(ctx context.Context, req ChatReq) (StreamReader, error) {
	start := time.Now()
	reader, err := m.inner.StreamChat(ctx, req)
	// 只记录"建立流"阶段的成败;流的 Recv 阶段不在此埋点。
	m.record(ctx, "stream_chat", req.Model, start, err)
	return reader, err
}

func (m *metricsProvider) Embedding(ctx context.Context, req EmbedReq) (EmbedResp, error) {
	start := time.Now()
	resp, err := m.inner.Embedding(ctx, req)
	m.record(ctx, "embedding", req.Model, start, err)
	return resp, err
}

func (m *metricsProvider) Ping(ctx context.Context) error {
	start := time.Now()
	err := m.inner.Ping(ctx)
	m.record(ctx, "ping", "", start, err)
	return err
}

// record 统一落日志。outcome 由哨兵错误与 IsRetryable 决定,不依赖字符串匹配。
func (m *metricsProvider) record(ctx context.Context, method, model string, start time.Time, err error) {
	latency := time.Since(start)
	attrs := []any{
		"provider", m.name,
		"method", method,
		"model", model,
		"latency_ms", latency.Milliseconds(),
	}
	if err == nil {
		m.logger.InfoContext(ctx, "llm call ok", attrs...)
		return
	}
	outcome, level := classifyForMetrics(err)
	attrs = append(attrs, "outcome", outcome, "error", err.Error())
	switch level {
	case slog.LevelError:
		m.logger.ErrorContext(ctx, "llm call failed", attrs...)
	default:
		m.logger.WarnContext(ctx, "llm call failed", attrs...)
	}
}

// discardWriter 丢弃所有日志输出,用于未注入 logger 的兜底。
type discardWriter struct{}

func (*discardWriter) Write(p []byte) (int, error) { return len(p), nil }

// classifyForMetrics 把错误映射为 outcome 与日志级别。
func classifyForMetrics(err error) (string, slog.Level) {
	switch {
	case errors.Is(err, ErrBreakerOpen):
		return "breaker_open", slog.LevelWarn
	case errors.Is(err, ErrBulkheadFull):
		return "bulkhead_full", slog.LevelWarn
	case errors.Is(err, ErrStreamIdleTimeout):
		return "stream_idle", slog.LevelWarn
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout", slog.LevelWarn
	case errors.Is(err, context.Canceled):
		return "canceled", slog.LevelInfo
	}
	if IsRetryable(err) {
		// 重试耗尽后仍是可重试错误 = 上游持续故障,值得告警。
		return "retryable_err", slog.LevelError
	}
	// 不可重试错误:客户端参数/鉴权问题,业务侧问题,不告警。
	return "client_error", slog.LevelWarn
}
