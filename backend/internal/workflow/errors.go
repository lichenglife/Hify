package workflow

import "errors"

// 域 sentinel 错误(handler/平台层通过 errors.Is 映射到稳定错误码与 HTTP 状态)。
// 命名遵循 .claude/code-organization.md §2.6:消息含 "workflow:" 前缀。
var (
	ErrWorkflowNotFound = errors.New("workflow: not found")
	ErrVersionNotFound  = errors.New("workflow: version not found")
	ErrRunNotFound      = errors.New("workflow: run not found")
	ErrForbidden        = errors.New("workflow: forbidden")
	ErrInvalidDSL       = errors.New("workflow: invalid dsl")
	ErrNoActiveVersion  = errors.New("workflow: no active version")
)
