package mcp

import "errors"

// 域 sentinel 错误。
var (
	ErrServerNotFound = errors.New("mcp: server not found")
	ErrToolNotFound   = errors.New("mcp: tool not found")
	ErrForbidden      = errors.New("mcp: forbidden")
	ErrServerUnreachable = errors.New("mcp: server unreachable")
)
