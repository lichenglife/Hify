package provider

import "errors"

// 域 sentinel 错误:handler/平台层通过 errors.Is 映射到稳定错误码与 HTTP 状态。
// 命名遵循 .claude/code-organization.md §2.6:消息含 "provider:" 前缀。
var (
	ErrProviderNotFound       = errors.New("provider: not found")
	ErrModelNotFound          = errors.New("provider: model not found")
	ErrProviderNameConflict   = errors.New("provider: name already exists")
	ErrModelConflict          = errors.New("provider: model already exists under this provider")
	ErrProviderInUse          = errors.New("provider: still referenced by apps or datasets")
	ErrModelInUse             = errors.New("provider: model still referenced by apps or datasets")
	ErrInvalidProviderType    = errors.New("provider: invalid type")
	ErrInvalidCapability      = errors.New("provider: invalid capability")
	ErrEmbeddingDimRequired   = errors.New("provider: embedding_dim is required for embedding capability")
	ErrEncryptionUnavailable  = errors.New("provider: api key encryption unavailable")
	ErrDefaultToggleFailed    = errors.New("provider: failed to toggle default model")
	ErrProviderDisabled       = errors.New("provider: disabled")
	ErrUnsupportedProviderType = errors.New("provider: type not yet supported by Get")
)
