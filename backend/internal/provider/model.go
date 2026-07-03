// Package provider 是 Hify 的模型供应商域。
//
// 职责(见 .claude/code-organization.md):
//   - 管理 model_providers(账号 + 加密 API Key + 可靠性配置)与
//     provider_models(账号下挂载的具体 model)的 CRUD。
//   - 通过 Service.Get(ctx, name) 向 chat / rag / agent / workflow 暴露
//     *已包装可靠性装饰器* 的 llm.Provider(P0-PROVIDER-002,本任务未实现)。
//
// 边界(.claude/architecture.md §12 import 矩阵):
//   - 可 import platform ✅、llm ✅
//   - 禁止 import user / apikey / mcp / rag / agent / chat / workflow ❌
package provider

import (
	"time"

	"gorm.io/gorm"
)

// ProviderType 是供应商协议类型枚举。
// 与迁移 000003 的 CHECK 约束一一对应,改值须同步迁移。
type ProviderType string

const (
	ProviderTypeOpenAICompat ProviderType = "openai_compat" // OpenAI/DeepSeek/通义/智谱/Kimi/Ollama/vLLM
	ProviderTypeAnthropic    ProviderType = "anthropic"
	ProviderTypeGemini       ProviderType = "gemini"
)

// Capability 是模型能力枚举。
type Capability string

const (
	CapabilityLLM       Capability = "llm"
	CapabilityEmbedding Capability = "embedding"
)

// Provider 是 model_providers 的 GORM 模型,仅在域内使用,绝不作为 HTTP 响应直接返回。
// APIKeyCiphertext 永远是 AES-GCM 密文,明文 key 不落库、不出域。
type Provider struct {
	ID                int64          `gorm:"primaryKey"`
	Name              string         `gorm:"size:64;not null"`
	Type              ProviderType   `gorm:"size:32;not null"`
	BaseURL           string         `gorm:"column:base_url;size:512;not null"`
	APIKeyCiphertext  string         `gorm:"column:api_key_ciphertext;not null"`
	APIKeyHint        string         `gorm:"column:api_key_hint;size:32;not null"`
	Enabled           bool           `gorm:"not null"`
	Config            map[string]any `gorm:"serializer:json;not null;default:'{}'"`
	OwnerID           int64          `gorm:"column:owner_id;not null"`
	CreatedAt         time.Time      `gorm:"not null;default:now()"`
	UpdatedAt         time.Time      `gorm:"not null;default:now()"`
	DeletedAt         gorm.DeletedAt `gorm:"index"`
}

func (Provider) TableName() string { return "model_providers" }

// ProviderModel 是 provider_models 的 GORM 模型。
// 配置引用数据,硬删除(无 DeletedAt):变更 model_name/capability/embedding_dim = 删建。
type ProviderModel struct {
	ID            int64          `gorm:"primaryKey"`
	ProviderID    int64          `gorm:"column:provider_id;not null"`
	ModelName     string         `gorm:"column:model_name;size:128;not null"`
	Capability    Capability     `gorm:"size:16;not null"`
	EmbeddingDim  *int           `gorm:"column:embedding_dim"`
	ContextWindow *int           `gorm:"column:context_window"`
	Enabled       bool           `gorm:"not null;default:true"`
	IsDefault     bool           `gorm:"column:is_default;not null;default:false"`
	Config        map[string]any `gorm:"serializer:json;not null;default:'{}'"`
	CreatedAt     time.Time      `gorm:"not null;default:now()"`
	UpdatedAt     time.Time      `gorm:"not null;default:now()"`
}

func (ProviderModel) TableName() string { return "provider_models" }
