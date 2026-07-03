package provider

import "time"

// ── 请求 DTO(binding tag 强制校验,不靠 service 兜底) ───────────

// CreateProviderReq 新建供应商账号(契约 §5.3)。
// api_key 明文传入,service 层加密;响应永远不含 api_key。
type CreateProviderReq struct {
	Name    string        `json:"name" binding:"required,min=3,max=64"`
	Type    ProviderType  `json:"type" binding:"required"`
	BaseURL string        `json:"base_url" binding:"required,max=512"`
	APIKey  string        `json:"api_key" binding:"required,min=8,max=512"`
	Enabled *bool         `json:"enabled,omitempty"`
}

// UpdateProviderReq 更新供应商(契约 §5.5)。type 不可改;api_key 不传则保持。
type UpdateProviderReq struct {
	BaseURL  *string `json:"base_url,omitempty" binding:"omitempty,max=512"`
	APIKey   *string `json:"api_key,omitempty" binding:"omitempty,min=8,max=512"`
	Enabled  *bool   `json:"enabled,omitempty"`
}

// CreateModelReq 在供应商下新增 model(契约 §5.9)。
type CreateModelReq struct {
	ModelName     string      `json:"model_name" binding:"required,min=1,max=128"`
	Capability    Capability  `json:"capability" binding:"required"`
	EmbeddingDim  *int        `json:"embedding_dim,omitempty" binding:"omitempty,gt=0"`
	ContextWindow *int        `json:"context_window,omitempty" binding:"omitempty,gt=0"`
	IsDefault     *bool       `json:"is_default,omitempty"`
	Enabled       *bool       `json:"enabled,omitempty"`
}

// UpdateModelReq 更新 model(契约 §5.10)。model_name/capability/embedding_dim 不可改。
type UpdateModelReq struct {
	Enabled       *bool `json:"enabled,omitempty"`
	IsDefault     *bool `json:"is_default,omitempty"`
	ContextWindow *int  `json:"context_window,omitempty" binding:"omitempty,gt=0"`
}

// ── 响应 DTO(永远不含 api_key / api_key_ciphertext) ─────────────

// ProviderDTO 是供应商单条对外表示。
type ProviderDTO struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Type         string    `json:"type"`
	BaseURL      string    `json:"base_url"`
	APIKeyHint   string    `json:"api_key_hint"`
	Enabled      bool      `json:"enabled"`
	CreatedAt    time.Time `json:"created_at"`
}

// ProviderListItemDTO 列表项,带 model 计数。
type ProviderListItemDTO struct {
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	Type       string    `json:"type"`
	BaseURL    string    `json:"base_url"`
	APIKeyHint string    `json:"api_key_hint"`
	Enabled    bool      `json:"enabled"`
	ModelCount int       `json:"model_count"`
	CreatedAt  time.Time `json:"created_at"`
}

// ModelDTO 是 model 单条对外表示。
type ModelDTO struct {
	ID            int64  `json:"id"`
	ProviderID    int64  `json:"provider_id"`
	ModelName     string `json:"model_name"`
	Capability    string `json:"capability"`
	EmbeddingDim  *int   `json:"embedding_dim,omitempty"`
	ContextWindow *int   `json:"context_window,omitempty"`
	Enabled       bool   `json:"enabled"`
	IsDefault     bool   `json:"is_default"`
}

// ProviderDetailDTO 详情 = 供应商 + 嵌套 models(契约 §5.4)。
type ProviderDetailDTO struct {
	ProviderDTO
	Models []ModelDTO `json:"models"`
}

// ListProvidersResp 列表响应。
type ListProvidersResp struct {
	Items []ProviderListItemDTO `json:"items"`
}

// ListModelsResp model 列表响应。
type ListModelsResp struct {
	Items []ModelDTO `json:"items"`
}

// TestResultResp 连通性测试响应(契约 §5.7)。
// OK=true 时只填 ok + latency_ms;OK=false 时填 error{code,message}。
type TestResultResp struct {
	OK        bool             `json:"ok"`
	LatencyMS int64            `json:"latency_ms,omitempty"`
	Error     *TestResultError `json:"error,omitempty"`
}

// TestResultError 是测试失败时的错误体。
type TestResultError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ── 转换函数:GORM model → DTO,集中在 dto.go,handler 不散写 ────

func toProviderDTO(p *Provider) ProviderDTO {
	return ProviderDTO{
		ID:         p.ID,
		Name:       p.Name,
		Type:       string(p.Type),
		BaseURL:    p.BaseURL,
		APIKeyHint: p.APIKeyHint,
		Enabled:    p.Enabled,
		CreatedAt:  p.CreatedAt,
	}
}

func toModelDTO(m *ProviderModel) ModelDTO {
	return ModelDTO{
		ID:            m.ID,
		ProviderID:    m.ProviderID,
		ModelName:     m.ModelName,
		Capability:    string(m.Capability),
		EmbeddingDim:  m.EmbeddingDim,
		ContextWindow: m.ContextWindow,
		Enabled:       m.Enabled,
		IsDefault:     m.IsDefault,
	}
}

func toModelDTOs(ms []ProviderModel) []ModelDTO {
	out := make([]ModelDTO, 0, len(ms))
	for i := range ms {
		out = append(out, toModelDTO(&ms[i]))
	}
	return out
}
