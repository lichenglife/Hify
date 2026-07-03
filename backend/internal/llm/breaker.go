package llm

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/sony/gobreaker/v2"
)

// BreakerCfg 控制熔断器行为(.claude/llm-reliability.md §2.4a)。
type BreakerCfg struct {
	Name              string        // 指标/日志里的标识,建议 "provider/model"
	MinRequests       uint32        // 窗口内最少请求数才考虑 trip,默认 10
	FailureRatio      float64       // 失败率阈值,默认 0.6
	OpenTimeout       time.Duration // open → half-open 等待时长,默认 30s
	HalfOpenMaxReqs   uint32        // half-open 时最多放行的试探请求数,默认 3
	Interval          time.Duration // closed 统计窗口重置周期,默认 60s
}

// DefaultBreakerCfg 默认熔断配置。
func DefaultBreakerCfg(name string) BreakerCfg {
	return BreakerCfg{
		Name:            name,
		MinRequests:     10,
		FailureRatio:    0.6,
		OpenTimeout:     30 * time.Second,
		HalfOpenMaxReqs: 3,
		Interval:        60 * time.Second,
	}
}

// breakerProvider 是装饰器栈中 Bulkhead 外层、Timeout 内层的熔断装饰器。
//
// 关键语义(.claude/llm-reliability.md §2.4a):
//   - 熔断看到的是"重试后仍失败"的最终结果(因为 Retry 在内层),避免一次失败被多次计数。
//   - 4xx 非 429(参数错误/鉴权失败)不计入失败统计 —— 用 gobreaker 的 IsExcluded
//     把所有 !IsRetryable 的错误排除;用户连续传错参数不会把 provider 熔了。
//   - 熔断 Open 时直接 short-circuit 返回 ErrBreakerOpen,不消耗 Bulkhead 槽位
//     (因为 Breaker 在 Bulkhead 外层,Open 时根本不调用内层)。
//   - 流式:熔断只保护"建立流"阶段;一旦流建立(Execute 返回成功),后续 Recv
//     的失败不计入熔断(部分内容已吐出,语义不可重放)。
type breakerProvider struct {
	inner Provider
	cb    *gobreaker.CircuitBreaker[any]
	name  string
}

// NewBreakerProvider 包装一个 Provider,叠加熔断。
//
// logger 为 nil 时不记录状态变化(测试场景)。
func NewBreakerProvider(inner Provider, cfg BreakerCfg, logger *slog.Logger) Provider {
	settings := gobreaker.Settings{
		Name:        cfg.Name,
		MaxRequests: cfg.HalfOpenMaxReqs,
		Interval:    cfg.Interval,
		Timeout:     cfg.OpenTimeout,
		ReadyToTrip: func(c gobreaker.Counts) bool {
			if c.Requests < cfg.MinRequests {
				return false
			}
			if c.Requests == 0 {
				return false
			}
			return float64(c.TotalFailures)/float64(c.Requests) >= cfg.FailureRatio
		},
		IsExcluded: func(err error) bool {
			// 非可重试错误(400/401/403/413、ctx 取消、哨兵错误)不计入统计。
			// 它们是调用方或用户的锅,不是 provider 故障。
			return err != nil && !IsRetryable(err)
		},
	}
	if logger != nil {
		l := logger
		settings.OnStateChange = func(name string, from, to gobreaker.State) {
			l.Warn("llm breaker state change",
				"name", name,
				"from", stateString(from),
				"to", stateString(to),
			)
		}
	}
	return &breakerProvider{
		inner: inner,
		cb:    gobreaker.NewCircuitBreaker[any](settings),
		name:  cfg.Name,
	}
}

// State 暴露当前熔断状态,供 metrics / 调试使用。
func (b *breakerProvider) State() string {
	return stateString(b.cb.State())
}

func (b *breakerProvider) Chat(ctx context.Context, req ChatReq) (ChatResp, error) {
	out, err := b.execute(ctx, func(ctx context.Context) (any, error) {
		return b.inner.Chat(ctx, req)
	})
	if err != nil {
		return ChatResp{}, err
	}
	return out.(ChatResp), nil
}

func (b *breakerProvider) StreamChat(ctx context.Context, req ChatReq) (StreamReader, error) {
	out, err := b.execute(ctx, func(ctx context.Context) (any, error) {
		return b.inner.StreamChat(ctx, req)
	})
	if err != nil {
		return nil, err
	}
	return out.(StreamReader), nil
}

func (b *breakerProvider) Embedding(ctx context.Context, req EmbedReq) (EmbedResp, error) {
	out, err := b.execute(ctx, func(ctx context.Context) (any, error) {
		return b.inner.Embedding(ctx, req)
	})
	if err != nil {
		return EmbedResp{}, err
	}
	return out.(EmbedResp), nil
}

func (b *breakerProvider) Ping(ctx context.Context) error {
	_, err := b.execute(ctx, func(ctx context.Context) (any, error) {
		return nil, b.inner.Ping(ctx)
	})
	return err
}

// execute 统一处理 gobreaker 的 open-state 错误转换。
//
// gobreaker 在 open / half-open 满载时返回 ErrOpenState / ErrTooManyRequests,
// 这里转换成我们的 ErrBreakerOpen 哨兵(errors.Is 链),业务层可不依赖 gobreaker 包。
func (b *breakerProvider) execute(ctx context.Context, fn func(context.Context) (any, error)) (any, error) {
	out, err := b.cb.Execute(func() (any, error) {
		return fn(ctx)
	})
	if err == nil {
		return out, nil
	}
	if errors.Is(err, gobreaker.ErrOpenState) || errors.Is(err, gobreaker.ErrTooManyRequests) {
		return out, fmt.Errorf("%w: %s", ErrBreakerOpen, b.name)
	}
	return out, err
}

func stateString(s gobreaker.State) string {
	switch s {
	case gobreaker.StateClosed:
		return "closed"
	case gobreaker.StateHalfOpen:
		return "half_open"
	case gobreaker.StateOpen:
		return "open"
	default:
		return "unknown"
	}
}
