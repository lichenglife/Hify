package llm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Error 是所有 Provider 实现必须翻译成的统一错误类型。
//
// 业务层禁止 errors.As(&openai.APIError{})；只允许:
//
//	var le *llm.Error
//	if errors.As(err, &le) { ... }
//
// 重试 / 熔断 / 指标全部依赖本类型上的字段(Status / Code / Retryable / RetryAfter)。
// 适配器必须根据 .claude/llm-reliability.md §2.3 的错误分类表填充 Retryable。
type Error struct {
	Provider   string        // "openai_compat" / "anthropic" / "gemini"
	Status     int           // HTTP 状态码；网络错误填 0
	Code       string        // 厂商错误 code 或归类码，缺省时填 ""
	Msg        string        // 人类可读消息，不含敏感信息
	Retryable  bool          // 由错误分类表决定，不要依赖字符串匹配
	RetryAfter time.Duration // 来自 429 的 Retry-After header；为 0 表示未提供
	Cause      error         // 原始底层错误(可选)
}

// Error 实现 error 接口。不要把 Cause 拼到字符串里，避免日志重复。
func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	provider := e.Provider
	if provider == "" {
		provider = "llm"
	}
	if e.Status > 0 {
		return fmt.Sprintf("%s: status=%d code=%s msg=%s", provider, e.Status, e.Code, e.Msg)
	}
	return fmt.Sprintf("%s: code=%s msg=%s", provider, e.Code, e.Msg)
}

// Unwrap 暴露底层错误，便于 errors.Is / errors.As 链式查找。
func (e *Error) Unwrap() error { return e.Cause }

// ── 哨兵错误 ────────────────────────────────────────────────────
//
// 由可靠性装饰器直接返回；业务层用 errors.Is 检测。

// ErrBreakerOpen 表示熔断器处于打开状态，请求被直接拒绝(未透传)。
var ErrBreakerOpen = errors.New("llm: circuit breaker open")

// ErrBulkheadFull 表示舱壁(并发槽)已满且等待超时，请求被立即拒绝。
var ErrBulkheadFull = errors.New("llm: bulkhead full")

// ErrStreamIdleTimeout 表示流式响应在两个 chunk 之间空闲超时，连接已关闭。
//
// 注意:此错误从 StreamReader.Recv() 返回，不可重试(已经吐出部分内容)。
var ErrStreamIdleTimeout = errors.New("llm: stream idle timeout")

// ── Provider 解析哨兵(ResolveByModelID 边界错误) ────────────────
//
// provider 域在 ResolveByModelID 边界把内部 sentinel(provider.ErrModelNotFound /
// provider.ErrProviderDisabled 等)翻译为这些 *共享层* sentinel。调用方(chat/rag)
// 不 import provider 即可 errors.Is 判别解析结果,遵守架构矩阵 chat→provider ⚠️ 经接口。
//
// 放在 llm 包是因为:两个域都合法 import llm,且这些错误描述的是"获取 llm.Provider
// 失败"的语义,与 llm 抽象层相邻。
var (
	// ErrResolveModelNotFound provider_model 不存在。
	ErrResolveModelNotFound = errors.New("llm: provider model not found")
	// ErrResolveModelDisabled provider_model 存在但 enabled=false。
	ErrResolveModelDisabled = errors.New("llm: provider model disabled")
	// ErrResolveModelNotEmbedding model 存在但 capability != embedding(rag 创建 dataset 时校验)。
	ErrResolveModelNotEmbedding = errors.New("llm: provider model is not an embedding model")
	// ErrResolveProviderDisabled 所属 provider 被禁用或软删。
	ErrResolveProviderDisabled = errors.New("llm: provider disabled")
)

// ── 分类辅助 ────────────────────────────────────────────────────

// IsRetryable 判断一个错误是否值得重试。
//
// 决策依据(.claude/llm-reliability.md §2.3):
//   - *Error.Retryable 为权威信号(由适配器填充)
//   - 包外的 io.EOF / io.ErrUnexpectedEOF / 网络超时 / connection reset 一律可重试
//   - context 取消 / DeadlineExceeded 不可重试(用户已走或超时已达)
//   - 哨兵错误不可重试(breaker 已断、bulkhead 已满，重试只会立刻又失败)
//
// 字符串匹配是反模式，永远不要在这里加 strings.Contains。
func IsRetryable(err error) bool {
	if err == nil {
		return false
	}
	// context 错误优先判断
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	// 哨兵错误
	if errors.Is(err, ErrBreakerOpen) || errors.Is(err, ErrBulkheadFull) || errors.Is(err, ErrStreamIdleTimeout) {
		return false
	}
	// 适配器翻译后的 *Error
	var le *Error
	if errors.As(err, &le) {
		return le.Retryable
	}
	// 网络层错误
	if isNetworkRetryable(err) {
		return true
	}
	return false
}

// isNetworkRetryable 判断纯网络层错误是否可重试。
//
// 覆盖:i/o timeout、connection reset、connection refused、unexpected EOF。
func isNetworkRetryable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
		// 注意:Recv 流结束的 io.EOF 应由 StreamReader 直接处理，
		// 走到这里说明是 "请求阶段" 的 EOF，可重试。
		return true
	}
	if errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.ECONNREFUSED) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	return false
}

// ParseRetryAfter 解析 429 / 503 响应的 Retry-After header。
//
// 支持两种格式:
//
//	"120"                          // 秒
//	"Wed, 21 Oct 2026 07:28:00 GMT" // HTTP-date
//
// 解析失败返回 0(不强加默认值，由 Retry 装饰器的退避策略兜底)。
func ParseRetryAfter(header string) time.Duration {
	header = strings.TrimSpace(header)
	if header == "" {
		return 0
	}
	if secs, err := strconv.Atoi(header); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	if t, err := time.Parse(time.RFC1123, header); err == nil {
		d := time.Until(t)
		if d > 0 {
			return d
		}
	}
	return 0
}
