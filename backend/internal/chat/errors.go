package chat

import "errors"

// 域 sentinel 错误(handler/平台层通过 errors.Is 映射到稳定错误码与 HTTP 状态)。
// 命名遵循 .claude/code-organization.md §2.6:消息含 "chat:" 前缀。
//
// 注意:provider 解析失败(not found / disabled)经 llm 共享 sentinel 表达
// (llm.ErrResolveModelNotFound 等),不在此处重复定义。
var (
	ErrAppNotFound          = errors.New("chat: app not found")
	ErrConversationNotFound = errors.New("chat: conversation not found")
	ErrNoModel              = errors.New("chat: app has no provider model")
	ErrForbidden            = errors.New("chat: forbidden")
	ErrInvalidAppType       = errors.New("chat: invalid app type")
)
