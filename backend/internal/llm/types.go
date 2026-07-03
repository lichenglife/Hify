package llm

// 本文件定义 LLM 调用层的统一中间表示。
//
// 选取原则:以 OpenAI 协议形态为基础(messages + tools + tool_calls 平铺)，
// 各厂商 adapter 负责把本表示映射到自家协议:
//   - Anthropic adapter:拆出 system → 顶层字段；role:"tool" → role:"user" + tool_result content。
//   - Gemini adapter   :role:"assistant" → "model"；messages → contents；text → parts。
//
// 字段命名与 OpenAI 一致便于阅读；JSON tag 仅在确实需要序列化到 DB 或日志时再加。

// Role 是对话消息的发起者。
//
// 取值 RoleSystem / RoleUser / RoleAssistant / RoleTool。
// 各 adapter 内部自行映射到厂商专属取值。
type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

// Message 是单条对话消息。
//
//   - Content 与 ToolCalls 至少有一个非空。assistant 通常是 Content 或 ToolCalls 二选一。
//   - ToolCallID 仅在 Role=tool 时使用，指向 assistant 之前发出的 ToolCall.ID。
//   - Name 是可选的发送者标识(OpenAI 用于工具结果时附带工具名)。
type Message struct {
	Role       Role       `json:"role"`
	Content    string     `json:"content,omitempty"`
	Name       string     `json:"name,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
}

// Tool 是模型可用的工具定义。MVP 仅支持 function 类型。
type Tool struct {
	Type     string       `json:"type"` // 目前仅 "function"
	Function ToolFunction `json:"function"`
}

// ToolFunction 描述一个可调用的函数及其参数 schema(JSON Schema)。
type ToolFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"` // JSON Schema 原样透传
}

// ToolCall 是 assistant 发出的工具调用请求。
type ToolCall struct {
	ID       string           `json:"id"`
	Type     string           `json:"type"` // 目前仅 "function"
	Function ToolCallFunction `json:"function"`
}

// ToolCallFunction 承载工具调用的具体名字与参数(JSON 字符串原样保留)。
type ToolCallFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"` // JSON-encoded string，由模型生成
}

// ChatReq 是一次对话请求。
//
//   - Model 必填，由 provider.Service 根据 provider_models 表选定。
//   - Stream 由 Provider 实现忽略；流式走 StreamChat 方法。
//   - Tools 可空；ToolChoice 缺省 "auto"。
//   - Temperature / TopP 用指针以便区分「未设置」与「显式 0」。
type ChatReq struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Tools       []Tool    `json:"tools,omitempty"`
	ToolChoice  string    `json:"tool_choice,omitempty"`
	Temperature *float32  `json:"temperature,omitempty"`
	TopP        *float32  `json:"top_p,omitempty"`
	MaxTokens   int       `json:"max_tokens,omitempty"`
	Stop        []string  `json:"stop,omitempty"`
}

// FinishReason 是 LLM 输出结束的原因。
//
// 各厂商映射:
//   - OpenAI: stop / length / tool_calls / content_filter
//   - Anthropic: end_turn → stop；max_tokens → length；tool_use → tool_calls
//   - Gemini: STOP → stop；MAX_TOKENS → length；SAFETY → content_filter
type FinishReason string

const (
	FinishStop          FinishReason = "stop"
	FinishLength        FinishReason = "length"
	FinishToolCalls     FinishReason = "tool_calls"
	FinishContentFilter FinishReason = "content_filter"
	FinishOther         FinishReason = "other"
)

// Usage 是单次调用的 token 统计。各厂商不一定都返回 Total，必要时由调用方相加。
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// Choice 是一次对话响应中的一个候选输出。
//
// MVP 阶段 Provider 实现应只返回 Choices[0]，多候选属于二期。
type Choice struct {
	Index        int          `json:"index"`
	Message      Message      `json:"message"`
	FinishReason FinishReason `json:"finish_reason"`
}

// ChatResp 是同步对话的完整响应。
type ChatResp struct {
	ID      string   `json:"id"`
	Model   string   `json:"model"`
	Choices []Choice `json:"choices"`
	Usage   Usage    `json:"usage"`
}

// StreamChunk 是流式对话的一个增量片段。
//
//   - Delta 是本片段新增的文本(在 OpenAI 中对应 choices[0].delta.content)。
//   - ToolCallsDelta 是本片段新增的 tool call 字段；arguments 通常按字符切片到达，
//     调用方负责拼接。
//   - FinishReason 仅在最后一个 chunk 非空。
//   - Usage 大多数厂商不在流中返回，仅 OpenAI 在 stream_options.include_usage 开启时给。
type StreamChunk struct {
	Delta          string         `json:"delta,omitempty"`
	ToolCallsDelta []ToolCallDiff `json:"tool_calls_delta,omitempty"`
	FinishReason   FinishReason   `json:"finish_reason,omitempty"`
	Usage          *Usage         `json:"usage,omitempty"`
}

// ToolCallDiff 是 ToolCall 在流式响应中的增量。
//
// OpenAI 流式协议中 tool_calls 是按 index 切片到达的:
//
//	chunk1: {index:0, id:"call_x", function:{name:"foo"}}
//	chunk2: {index:0, function:{arguments:"{\"a\":"}}
//	chunk3: {index:0, function:{arguments:"1}"}}
//
// 调用方按 Index 聚合后才能得到完整的 ToolCall。
type ToolCallDiff struct {
	Index     int    `json:"index"`
	ID        string `json:"id,omitempty"`
	Type      string `json:"type,omitempty"`
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments,omitempty"`
}

// EmbedReq 是批量向量化请求。
type EmbedReq struct {
	Model  string   `json:"model"`
	Inputs []string `json:"inputs"`
}

// EmbedItem 是单条向量化结果，Index 与 EmbedReq.Inputs 顺序对齐。
type EmbedItem struct {
	Index     int       `json:"index"`
	Embedding []float32 `json:"embedding"`
}

// EmbedResp 是批量向量化响应。
type EmbedResp struct {
	Model string      `json:"model"`
	Data  []EmbedItem `json:"data"`
	Usage Usage       `json:"usage"`
}
