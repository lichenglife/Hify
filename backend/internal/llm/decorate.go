package llm

import (
	"log/slog"
)

// ReliabilityCfg 汇总五层装饰器的配置,供 provider.Service 从 DB 读取后注入。
//
// 字段缺失项由各 Default* 函数兜底;UI 默认不开放编辑(阶段 0),DB 存默认 JSON 即可。
type ReliabilityCfg struct {
	Timeout    TimeoutCfg
	Retry      RetryCfg
	Breaker    BreakerCfg
	Bulkhead   BulkheadCfg
	Metrics    MetricsCfg
}

// DefaultReliabilityCfg 返回一组合理的默认配置,以 provider name 标识。
//
// 不同 provider 可在此基础上差异化:
//   - Ollama(本地):缩短超时、加大并发(无限速)。
//   - OpenAI 海外:重试给宽一些(海外抖动多)。
func DefaultReliabilityCfg(name string, logger *slog.Logger) ReliabilityCfg {
	return ReliabilityCfg{
		Timeout:  DefaultTimeoutCfg(),
		Retry:    DefaultSyncRetryCfg(),
		Breaker:  DefaultBreakerCfg(name),
		Bulkhead: DefaultBulkheadCfg(),
		Metrics:  MetricsCfg{Name: name, Logger: logger},
	}
}

// WrapWithReliability 按固定顺序叠加五层装饰器。
//
// 叠加顺序(从外到内,**强制**,见 .claude/llm-reliability.md §一):
//
//	caller
//	  └─ Metrics       最外层:把拒绝/降级/延迟都计入指标
//	      └─ Timeout   总超时(请求级 ctx)
//	          └─ Breaker    熔断(连续失败直接拒绝,不消耗 Bulkhead 槽)
//	              └─ Bulkhead  资源隔离(并发上限)
//	                  └─ Retry   重试(指数退避 + jitter)
//	                      └─ Raw   openai/anthropic/gemini 客户端
//
// 实现上从内向外逐层包装:先 Retry(raw),再 Bulkhead(retry),依此类推。
// 最终返回的 Provider,调用方看到的最外层是 Metrics。
func WrapWithReliability(raw Provider, cfg ReliabilityCfg) Provider {
	// 1. Retry 最内层
	p := NewRetryProvider(raw, orDefaultRetry(cfg.Retry))
	// 2. Bulkhead
	p = NewBulkheadProvider(p, cfg.Bulkhead)
	// 3. Breaker
	p = NewBreakerProvider(p, orDefaultBreaker(cfg.Breaker, cfg.Metrics.Name), cfg.Metrics.Logger)
	// 4. Timeout
	p = NewTimeoutProvider(p, cfg.Timeout)
	// 5. Metrics 最外层
	p = NewMetricsProvider(p, cfg.Metrics)
	return p
}

// orDefaultRetry:RetryCfg.MaxAttempts<=0 视为未设置,回退同步默认。
func orDefaultRetry(cfg RetryCfg) RetryCfg {
	if cfg.MaxAttempts <= 0 {
		return DefaultSyncRetryCfg()
	}
	if cfg.BaseDelay <= 0 {
		cfg.BaseDelay = DefaultSyncRetryCfg().BaseDelay
	}
	if cfg.MaxDelay <= 0 {
		cfg.MaxDelay = DefaultSyncRetryCfg().MaxDelay
	}
	return cfg
}

// orDefaultBreaker:BreakerCfg.Name 为空视为未设置,回退默认。
func orDefaultBreaker(cfg BreakerCfg, name string) BreakerCfg {
	if cfg.Name == "" {
		return DefaultBreakerCfg(name)
	}
	if cfg.MinRequests == 0 {
		cfg.MinRequests = DefaultBreakerCfg(name).MinRequests
	}
	if cfg.FailureRatio == 0 {
		cfg.FailureRatio = DefaultBreakerCfg(name).FailureRatio
	}
	if cfg.OpenTimeout <= 0 {
		cfg.OpenTimeout = DefaultBreakerCfg(name).OpenTimeout
	}
	if cfg.HalfOpenMaxReqs == 0 {
		cfg.HalfOpenMaxReqs = DefaultBreakerCfg(name).HalfOpenMaxReqs
	}
	if cfg.Interval <= 0 {
		cfg.Interval = DefaultBreakerCfg(name).Interval
	}
	return cfg
}
