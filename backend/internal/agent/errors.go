package agent

import "errors"

// 域 sentinel 错误。
var (
	ErrConfigNotFound = errors.New("agent: config not found")
	ErrAppNotAgent    = errors.New("agent: app is not agent type")
)
