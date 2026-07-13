package chat

import "time"

// ── 请求 DTO(binding tag 强制校验,不靠 service 兜底) ───────────

// CreateAppReq 新建 chat app(契约 §6)。阶段0 type 强制 chat、provider_model_id 必填。
type CreateAppReq struct {
	Name            string  `json:"name" binding:"required,min=3,max=64"`
	Type            AppType `json:"type" binding:"required,oneof=chat agent workflow"`
	ProviderModelID *int64  `json:"provider_model_id" binding:"required"`
	SystemPrompt    string  `json:"system_prompt"`
	Description     string  `json:"description"`
}

// UpdateAppReq 更新 app(契约 §6)。type 不可改(强制 chat + 业务约束);
// provider_model_id 传则更新;published 可改。所有字段可选(PATCH 语义)。
type UpdateAppReq struct {
	Name            *string `json:"name,omitempty" binding:"omitempty,min=3,max=64"`
	Description     *string `json:"description,omitempty"`
	ProviderModelID *int64  `json:"provider_model_id,omitempty"`
	SystemPrompt    *string `json:"system_prompt,omitempty"`
	Config          map[string]any `json:"config,omitempty"`
	Published       *bool   `json:"published,omitempty"`
}

// CreateConversationReq 建会话。title 可空(阶段0 不自动生成)。
type CreateConversationReq struct {
	Title *string `json:"title,omitempty"`
}

// ChatStreamReq 发送消息(SSE,契约 §6)。dataset_ids 阶段0 接收但忽略。
type ChatStreamReq struct {
	Content    string  `json:"content" binding:"required"`
	DatasetIDs []int64 `json:"dataset_ids"`
}

// PreviewReq 应用调试(MVP-APP-002)。单轮,不入库。
// messages 取最后一条 user message(决策3);system_prompt_override 非空则覆盖 app.system_prompt;
// dataset_ids 非空时 RAG 检索(决策2)。
type PreviewReq struct {
	Messages             []PreviewMessage `json:"messages" binding:"required,min=1"`
	SystemPromptOverride string           `json:"system_prompt_override,omitempty"`
	DatasetIDs           []int64          `json:"dataset_ids,omitempty"`
}

// PreviewMessage 调试消息(单轮,只取最后一条 user)。
type PreviewMessage struct {
	Role    string `json:"role" binding:"required,oneof=user assistant system"`
	Content string `json:"content" binding:"required"`
}

// SetAppDatasetsReq 绑定知识库(MVP-APP-003)。PUT 语义:替换全部绑定。
type SetAppDatasetsReq struct {
	DatasetIDs []int64 `json:"dataset_ids" binding:"required"`
}

// AppDatasetsResp app 绑定的 dataset_id 列表。
type AppDatasetsResp struct {
	DatasetIDs []int64 `json:"dataset_ids"`
}

// ── 响应 DTO ─────────────────────────────────────────────────────

// AppResp 应用对外表示。永远不含敏感字段。
type AppResp struct {
	ID              int64          `json:"id"`
	Name            string         `json:"name"`
	Type            string         `json:"type"`
	Description     string         `json:"description"`
	ProviderModelID *int64         `json:"provider_model_id"`
	SystemPrompt    string         `json:"system_prompt"`
	Config          map[string]any `json:"config"`
	Published       bool           `json:"published"`
	OwnerID         int64          `json:"owner_id"`
	CreatedAt       time.Time      `json:"created_at"`
}

// ConversationResp 会话对外表示。
type ConversationResp struct {
	ID            int64      `json:"id"`
	AppID         int64      `json:"app_id"`
	UserID        int64      `json:"user_id"`
	Title         *string    `json:"title"`
	LastMessageAt *time.Time `json:"last_message_at"`
	CreatedAt     time.Time  `json:"created_at"`
}

// Tokens 是消息的 token 统计(done 事件 + Message 响应共用)。
type Tokens struct {
	Prompt     int `json:"prompt"`
	Completion int `json:"completion"`
}

// MessageResp 消息对外表示(契约 §6)。id 为 int64(阶段4 前端 Message.id 改 number)。
type MessageResp struct {
	ID        int64     `json:"id"`
	Role      string    `json:"role"`
	Content   string    `json:"content"`
	Tokens    *Tokens   `json:"tokens,omitempty"`
	ErrorCode *string   `json:"error_code,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// ── 列表响应 ─────────────────────────────────────────────────────

// AppListResp 应用列表(阶段0 不分页,小表)。
type AppListResp struct {
	Items []AppResp `json:"items"`
}

// ConversationListResp 会话列表(keyset 倒序)。
type ConversationListResp struct {
	Items      []ConversationResp `json:"items"`
	NextCursor *string            `json:"next_cursor"`
	HasMore    bool               `json:"has_more"`
}

// MessageListResp 消息列表(keyset 正序)。
type MessageListResp struct {
	Items      []MessageResp `json:"items"`
	NextCursor *string       `json:"next_cursor"`
	HasMore    bool          `json:"has_more"`
}

// LogResp 日志条目(MVP-LOG-001,含 token/耗时/错误,供日志页展示)。
type LogResp struct {
	ID           int64     `json:"id"`
	ConversationID int64   `json:"conversation_id"`
	AppID        int64     `json:"app_id"`
	UserID       int64     `json:"user_id"`
	Role         string    `json:"role"`
	Content      string    `json:"content"`
	Tokens       *Tokens   `json:"tokens,omitempty"`
	LatencyMs    int       `json:"latency_ms"`
	ErrorCode    *string   `json:"error_code,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

// LogListResp 日志列表(keyset 倒序)。
type LogListResp struct {
	Items      []LogResp `json:"items"`
	NextCursor *string   `json:"next_cursor"`
	HasMore    bool      `json:"has_more"`
}

func toLogResp(m *Message) LogResp {
	var tokens *Tokens
	if m.PromptTokens > 0 || m.CompletionTokens > 0 {
		tokens = &Tokens{Prompt: m.PromptTokens, Completion: m.CompletionTokens}
	}
	return LogResp{
		ID:             m.ID,
		ConversationID: m.ConversationID,
		AppID:          m.AppID,
		UserID:         m.UserID,
		Role:           string(m.Role),
		Content:        m.Content,
		Tokens:         tokens,
		LatencyMs:      m.LatencyMs,
		ErrorCode:      m.ErrorCode,
		CreatedAt:      m.CreatedAt,
	}
}

// ── SSE 事件载荷(handler 写 event:<Type>\ndata:<json> ──────────

// StreamEvent 是 Service.StreamChat 产出的流内事件。Type 决定 SSE event 名。
type StreamEvent struct {
	Type string // "message" | "done" | "error"
	Data any
}

// MessageDelta 是 event:message 的载荷(增量 chunk)。
type MessageDelta struct {
	Delta     string `json:"delta"`
	MessageID int64  `json:"message_id"`
}

// StreamDone 是 event:done 的载荷。
type StreamDone struct {
	MessageID int64  `json:"message_id"`
	Tokens    Tokens `json:"tokens"`
}

// StreamError 是 event:error 的载荷(流内 LLM 错误)。
type StreamError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ── 转换:GORM model → DTO,集中在 dto.go ────────────────────────

func toAppResp(a *App) AppResp {
	return AppResp{
		ID:              a.ID,
		Name:            a.Name,
		Type:            string(a.Type),
		Description:     a.Description,
		ProviderModelID: a.ProviderModelID,
		SystemPrompt:    a.SystemPrompt,
		Config:          a.Config,
		Published:       a.Published,
		OwnerID:         a.OwnerID,
		CreatedAt:       a.CreatedAt,
	}
}

func toConversationResp(c *Conversation) ConversationResp {
	return ConversationResp{
		ID:            c.ID,
		AppID:         c.AppID,
		UserID:        c.UserID,
		Title:         c.Title,
		LastMessageAt: c.LastMessageAt,
		CreatedAt:     c.CreatedAt,
	}
}

func toMessageResp(m *Message) MessageResp {
	var tokens *Tokens
	if m.PromptTokens > 0 || m.CompletionTokens > 0 {
		tokens = &Tokens{Prompt: m.PromptTokens, Completion: m.CompletionTokens}
	}
	return MessageResp{
		ID:        m.ID,
		Role:      string(m.Role),
		Content:   m.Content,
		Tokens:    tokens,
		ErrorCode: m.ErrorCode,
		CreatedAt: m.CreatedAt,
	}
}
