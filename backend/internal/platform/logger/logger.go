// Package logger 提供基于标准库 log/slog 的统一日志初始化。
//
// 全后端日志只使用 slog；禁止引入 zap/logrus/zerolog。
// 字段命名与边界规则见 .claude/logging-standard.md。
package logger

import (
	"io"
	"log/slog"
	"os"
	"strings"
)

// Options 控制 logger 行为。Level 接受 debug/info/warn/error 任意大小写；
// JSON 为 true 时输出结构化 JSON，便于容器内 stdout 收集。
type Options struct {
	Level  string
	JSON   bool
	Writer io.Writer
}

// New 返回配置好的 *slog.Logger，并将其设为 slog 默认 logger，
// 业务代码可继续通过 slog.InfoContext 等顶层函数使用。
func New(opts Options) *slog.Logger {
	w := opts.Writer
	if w == nil {
		w = os.Stdout
	}

	handlerOpts := &slog.HandlerOptions{Level: parseLevel(opts.Level)}

	var handler slog.Handler
	if opts.JSON {
		handler = slog.NewJSONHandler(w, handlerOpts)
	} else {
		handler = slog.NewTextHandler(w, handlerOpts)
	}

	logger := slog.New(handler)
	slog.SetDefault(logger)
	return logger
}

func parseLevel(s string) slog.Leveler {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
