// Package chat 是 Hify 的对话引擎域。
//
// 职责(见 .claude/code-organization.md 与 docs/dev/chat-module-design.md):
//   - 管理 apps(chat 域所有,§11 硬约束)、conversations、messages 三张表。
//   - 通过 ProviderModelResolver 接口(provider.Service 实现)获取已包装装饰器的
//     llm.Provider,完成多轮对话 + SSE 流式响应。
//
// 边界(.claude/architecture.md §12 import 矩阵):
//   - 可 import platform ✅、llm ✅
//   - provider ⚠️(经本域声明的 ProviderModelResolver 接口,app.go 注入)
//   - user ❌(经 UserIDGetter 接口,router.go 注入 user.CurrentUserID)
//   - agent/rag/workflow/mcp/apikey ❌(阶段0 不接入)
package chat

import (
	"time"

	"gorm.io/gorm"
)

// AppType 应用类型枚举(与迁移 000004 chk_apps_type 一一对应,改值须同步迁移)。
type AppType string

const (
	AppTypeChat     AppType = "chat"
	AppTypeAgent    AppType = "agent"
	AppTypeWorkflow AppType = "workflow"
)

// App 是 apps 表的 GORM 模型(chat 域所有,§11)。业务主表,软删除。
// 仅域内使用,绝不作为 HTTP 响应直接返回。
type App struct {
	ID              int64          `gorm:"primaryKey"`
	Name            string         `gorm:"size:128;not null"`
	Type            AppType        `gorm:"size:16;not null"`
	Description     string         `gorm:"not null;default:''"`
	ProviderModelID *int64         `gorm:"column:provider_model_id"`
	SystemPrompt    string         `gorm:"column:system_prompt;not null;default:''"`
	Config          map[string]any `gorm:"serializer:json;not null;default:'{}'"`
	Published       bool           `gorm:"not null;default:false"`
	OwnerID         int64          `gorm:"column:owner_id;not null"`
	CreatedAt       time.Time      `gorm:"not null;default:now()"`
	UpdatedAt       time.Time      `gorm:"not null;default:now()"`
	DeletedAt       gorm.DeletedAt `gorm:"index"`
}

func (App) TableName() string { return "apps" }

// AppDataset 是 app_datasets 关系表(MVP-APP-003)。归 chat 域(apps 归 chat,关联表随主表)。
// 复合主键 (app_id, dataset_id);chat 只存 dataset_id,不引用 rag.Dataset 类型(rag 不感知 app,§11)。
type AppDataset struct {
	AppID     int64     `gorm:"column:app_id;primaryKey"`
	DatasetID int64     `gorm:"column:dataset_id;primaryKey"`
	CreatedAt time.Time `gorm:"not null;default:now()"`
}

func (AppDataset) TableName() string { return "app_datasets" }

// Conversation 是 conversations 表的 GORM 模型。硬删除 + ON DELETE CASCADE messages。
// user_id 为行为发生者(§7.3);last_message_at 由消息存储事务维护。
type Conversation struct {
	ID            int64      `gorm:"primaryKey"`
	AppID         int64      `gorm:"column:app_id;not null"`
	UserID        int64      `gorm:"column:user_id;not null"`
	Title         *string    `gorm:"title"`
	LastMessageAt *time.Time `gorm:"column:last_message_at"`
	CreatedAt     time.Time  `gorm:"not null;default:now()"`
	UpdatedAt     time.Time  `gorm:"not null;default:now()"`
}

func (Conversation) TableName() string { return "conversations" }

// MessageRole 消息角色枚举(与迁移 000004 chk_messages_role 一一对应)。
type MessageRole string

const (
	RoleUser      MessageRole = "user"
	RoleAssistant MessageRole = "assistant"
	RoleSystem    MessageRole = "system"
	RoleTool      MessageRole = "tool"
)

// Message 是 messages 表的 GORM 模型。大表日志(§5.4),不软删、keyset 分页、避免宽行。
// tokens/latency/error_code 在 assistant 消息流式完成后回填。
type Message struct {
	ID               int64        `gorm:"primaryKey"`
	ConversationID   int64        `gorm:"column:conversation_id;not null"`
	AppID            int64        `gorm:"column:app_id;not null"`
	UserID           int64        `gorm:"column:user_id;not null"`
	Role             MessageRole  `gorm:"size:16;not null"`
	Content          string       `gorm:"not null;default:''"`
	PromptTokens     int          `gorm:"column:prompt_tokens;not null;default:0"`
	CompletionTokens int          `gorm:"column:completion_tokens;not null;default:0"`
	TotalTokens      int          `gorm:"column:total_tokens;not null;default:0"`
	LatencyMs        int          `gorm:"column:latency_ms;not null;default:0"`
	CostMicrousd     int64        `gorm:"column:cost_microusd;not null;default:0"`
	ErrorCode        *string      `gorm:"column:error_code"`
	CreatedAt        time.Time    `gorm:"not null;default:now()"`
}

func (Message) TableName() string { return "messages" }
