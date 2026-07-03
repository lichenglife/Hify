package rag

import "errors"

// 域 sentinel 错误(handler/平台层通过 errors.Is 映射到稳定错误码与 HTTP 状态)。
// 命名遵循 .claude/code-organization.md §2.6:消息含 "rag:" 前缀。
//
// 注意:embedding model 解析失败(not found / disabled / 非 embedding 能力)经 llm 共享 sentinel
// 表达(llm.ErrResolveModelNotFound 等),不在此处重复定义。
var (
	ErrDatasetNotFound        = errors.New("rag: dataset not found")
	ErrDocumentNotFound       = errors.New("rag: document not found")
	ErrForbidden              = errors.New("rag: forbidden")
	ErrUnsupportedFileType    = errors.New("rag: unsupported file type")
	ErrFileTooLarge           = errors.New("rag: file too large")
	ErrEmptyDatasetIDs        = errors.New("rag: dataset_ids required")
)
