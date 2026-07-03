// Package httpx 提供 Gin 框架下的统一错误响应与 request_id 上下文 helper。
//
// 错误响应严格遵循 .claude/error-code-standard.md 的 envelope 格式。
// handler 不允许直接写自定义 error JSON，必须经此包。
package httpx

import (
	"context"

	"github.com/gin-gonic/gin"
)

// ErrorBody 是错误响应内部对象，对应 envelope 的 "error" 字段。
type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	// RequestID 由 middleware 注入 context 后在此填充。
	RequestID string `json:"request_id,omitempty"`
}

// ErrorResponse 是顶层错误响应。
type ErrorResponse struct {
	Error ErrorBody `json:"error"`
}

type ctxKey int

const requestIDKey ctxKey = 0

// WithRequestID 把 request_id 放入 ctx，由 middleware 调用。
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey, id)
}

// RequestIDFromContext 取出当前请求的 request_id；若不存在返回空串。
func RequestIDFromContext(ctx context.Context) string {
	v, _ := ctx.Value(requestIDKey).(string)
	return v
}

// WriteError 输出统一错误响应。
func WriteError(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, ErrorResponse{
		Error: ErrorBody{
			Code:      code,
			Message:   message,
			RequestID: RequestIDFromContext(c.Request.Context()),
		},
	})
}

// AbortWithoutBody 终止请求，不写响应体（如 204、OPTIONS 预检）。
func AbortWithoutBody(c *gin.Context, status int) {
	c.AbortWithStatus(status)
}