// Package middleware 提供阶段 0 必需的 Gin HTTP middleware。
//
// 链路最外层：Recover → RequestID → CORS → 业务路由
// 中间件本身不得 import 任何业务域。
package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/lichenglife/Hify/backend/internal/platform/httpx"
)

// RequestID 注入 X-Request-ID。若客户端已提供则透传，否则生成 16 字节 hex。
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader("X-Request-ID")
		if id == "" {
			id = newRequestID()
		}
		c.Header("X-Request-ID", id)
		ctx := httpx.WithRequestID(c.Request.Context(), id)
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

// Recover 捕获 handler 中的 panic，输出统一 internal_error 响应。
// 堆栈仅写日志，不返回给客户端。
func Recover(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if rv := recover(); rv != nil {
				if logger != nil {
					logger.ErrorContext(c.Request.Context(), "panic recovered",
						"panic", rv,
						"stack", string(debug.Stack()),
						"path", c.Request.URL.Path,
						"method", c.Request.Method,
						"request_id", httpx.RequestIDFromContext(c.Request.Context()),
					)
				}
				httpx.WriteError(c, http.StatusInternalServerError, "internal_error", "internal error")
			}
		}()
		c.Next()
	}
}

// CORS 允许指定 Origin。阶段 0 仅在浏览器开发期间使用，
// 生产场景应由 Caddy 负责；后端依然保留兜底。
func CORS(allowed []string) gin.HandlerFunc {
	allowAll := contains(allowed, "*")
	allowedSet := make(map[string]struct{}, len(allowed))
	for _, o := range allowed {
		allowedSet[strings.TrimSpace(o)] = struct{}{}
	}
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" {
			if allowAll {
				c.Header("Access-Control-Allow-Origin", "*")
			} else if _, ok := allowedSet[origin]; ok {
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Vary", "Origin")
			}
			c.Header("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
			c.Header("Access-Control-Allow-Headers", "Content-Type,Authorization,X-Request-ID")
		}
		if c.Request.Method == http.MethodOptions {
			httpx.AbortWithoutBody(c, http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func contains(list []string, target string) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

func newRequestID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}