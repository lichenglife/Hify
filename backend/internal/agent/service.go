package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/lichenglife/Hify/backend/internal/llm"
	"github.com/lichenglife/Hify/backend/internal/rag"
	"gorm.io/gorm"
)

// ProviderResolver 把 app.provider_model_id 解析为「已装饰 llm.Provider + model name」。
// agent 声明,provider.Service 实现,app.go 注入(同 chat/workflow)。
type ProviderResolver interface {
	ResolveByModelID(ctx context.Context, modelID int64) (llm.Provider, string, error)
}

// Retriever 是 RAG 检索能力(agent 声明,rag 实现,app.go 注入)。
type Retriever interface {
	Retrieve(ctx context.Context, datasetIDs []int64, query string, k int) ([]rag.Chunk, error)
}

// MCPTool 是 MCP 工具的 agent 域视图(不 import mcp 包,经 ToolProvider 接口拿)。
// 字段对齐 mcp.MCPTool(agent 只用 id/name/description/input_schema)。
type MCPTool struct {
	ID          int64
	Name        string
	Description string
	InputSchema map[string]any
}

// ToolProvider 是 MCP 工具能力(agent 声明,mcp.Service 实现,app.go 注入)。
type ToolProvider interface {
	ListTools(ctx context.Context) ([]MCPTool, error)
	CallTool(ctx context.Context, toolID int64, args map[string]any) (result string, isError bool, err error)
}

// AppResolver 取 app 配置(provider_model_id + system_prompt + type)。
// agent 不 import chat(§12),经此接口拿 app 信息。chat.Service 实现。
type AppResolver interface {
	GetAppForAgent(ctx context.Context, appID int64) (AppForAgent, error)
}

// AppForAgent 是 agent 运行所需的 app 字段视图。
type AppForAgent struct {
	ID              int64
	Type            string // 应为 "agent"
	ProviderModelID *int64
	SystemPrompt    string
}

// configRepo 是 agent 配置仓储接口(便于测试注入 mock;生产用 *repo 实现)。
type configRepo interface {
	GetByAppID(ctx context.Context, appID int64) (*AgentConfig, error)
	Upsert(ctx context.Context, c *AgentConfig) error
}

// Service 是 agent 域核心:配置 CRUD + FC runner。
type Service struct {
	repo      configRepo
	resolver  ProviderResolver
	retriever Retriever
	tools     ToolProvider
	apps      AppResolver
	logger    *slog.Logger
}

// Option 是 NewService 的可选项。
type Option func(*Service)

func WithLogger(l *slog.Logger) Option { return func(s *Service) { s.logger = l } }
func WithResolver(r ProviderResolver) Option { return func(s *Service) { s.resolver = r } }
func WithRetriever(r Retriever) Option { return func(s *Service) { s.retriever = r } }
func WithTools(t ToolProvider) Option { return func(s *Service) { s.tools = t } }
func WithApps(a AppResolver) Option { return func(s *Service) { s.apps = a } }

func NewService(db *gorm.DB, opts ...Option) *Service {
	s := &Service{repo: newRepo(db)}
	for _, o := range opts {
		o(s)
	}
	if s.logger == nil {
		s.logger = slog.Default()
	}
	return s
}

// SetTools 运行时注入 ToolProvider(解装配循环:mcpSvc 在 agentSvc 后建)。
func (s *Service) SetTools(t ToolProvider) { s.tools = t }

// ── 配置 CRUD ────────────────────────────────────────────────────

// GetConfig 取 agent 配置。不存在返回默认配置(max_iterations=6,空工具)。
func (s *Service) GetConfig(ctx context.Context, appID int64) (ConfigResp, error) {
	c, err := s.repo.GetByAppID(ctx, appID)
	if err != nil {
		if errors.Is(err, ErrConfigNotFound) {
			// 返回默认配置(未配置时)。
			return ConfigResp{AppID: appID, MaxIterations: 6, ToolIDs: []int64{}, DatasetIDs: []int64{}}, nil
		}
		return ConfigResp{}, err
	}
	return toConfigResp(c), nil
}

// UpsertConfig 创建/更新 agent 配置。
func (s *Service) UpsertConfig(ctx context.Context, appID int64, req UpsertConfigReq) (*AgentConfig, error) {
	c, err := s.repo.GetByAppID(ctx, appID)
	if err != nil && !errors.Is(err, ErrConfigNotFound) {
		return nil, err
	}
	if errors.Is(err, ErrConfigNotFound) {
		// 新建,默认值。
		c = &AgentConfig{AppID: appID, MaxIterations: 6, ToolIDs: []int64{}, DatasetIDs: []int64{}}
	}
	if req.MaxIterations != nil {
		c.MaxIterations = *req.MaxIterations
	}
	if req.ToolIDs != nil {
		c.ToolIDs = req.ToolIDs
	}
	if req.DatasetIDs != nil {
		c.DatasetIDs = req.DatasetIDs
	}
	if req.Temperature != nil {
		c.Temperature = req.Temperature
	}
	if req.TopP != nil {
		c.TopP = req.TopP
	}
	if err := s.repo.Upsert(ctx, c); err != nil {
		return nil, err
	}
	return s.repo.GetByAppID(ctx, appID)
}

// ── FC runner(AGENT-002/003)──────────────────────────────────────

// Run 是 FC runner 入口(chat 调 agent 经 AgentRunner 接口)。
// 流式产出最终回答(StreamChunk);工具调用阶段非流式(需完整 tool_calls)。
//
// 返回 channel:agent 把最终回答(可能多 chunk)推给 channel;chat 转发 SSE。
// 若发生错误,推一个含 error 的 chunk 后关闭。
func (s *Service) Run(ctx context.Context, appID int64, msgs []llm.Message) (<-chan llm.StreamChunk, error) {
	ch := make(chan llm.StreamChunk, 16)
	go func() {
		defer close(ch)
		if err := s.runFC(ctx, appID, msgs, ch); err != nil {
			// StreamChunk 无 Error 字段,用 Delta 传错误文本(前端展示)。
			ch <- llm.StreamChunk{Delta: "(agent 错误: " + err.Error() + ")"}
		}
	}()
	return ch, nil
}

// runFC 执行 FC loop(核心,自研 ~120 行)。
func (s *Service) runFC(ctx context.Context, appID int64, msgs []llm.Message, ch chan<- llm.StreamChunk) error {
	// 1. 加载 app + agent_config。
	app, err := s.apps.GetAppForAgent(ctx, appID)
	if err != nil {
		return err
	}
	if app.Type != "agent" {
		return ErrAppNotAgent
	}
	if app.ProviderModelID == nil {
		return fmt.Errorf("agent: app has no provider model")
	}
	cfg, err := s.repo.GetByAppID(ctx, appID)
	if err != nil && !errors.Is(err, ErrConfigNotFound) {
		return err
	}
	if cfg == nil {
		cfg = &AgentConfig{MaxIterations: 6}
	}

	// 2. 解析 provider。
	if s.resolver == nil {
		return fmt.Errorf("agent: provider resolver not configured")
	}
	prov, modelName, err := s.resolver.ResolveByModelID(ctx, *app.ProviderModelID)
	if err != nil {
		return err
	}

	// 3. (可选)RAG:首条 user 消息检索拼 system prompt。
	if s.retriever != nil && len(cfg.DatasetIDs) > 0 {
		userQuery := firstUserQuery(msgs)
		if userQuery != "" {
			chunks, err := s.retriever.Retrieve(ctx, cfg.DatasetIDs, userQuery, 5)
			if err != nil {
				s.logger.Warn("agent rag failed, continue", "err", err)
			} else if len(chunks) > 0 {
				ragCtx := formatChunks(chunks)
				msgs = prependSystem(msgs, app.SystemPrompt+"\n\n"+ragCtx)
			}
		}
	} else if app.SystemPrompt != "" {
		msgs = prependSystem(msgs, app.SystemPrompt)
	}

	// 4. 准备 tools(从 mcp.ListTools 按 cfg.ToolIDs 过滤)。
	tools, err := s.buildTools(ctx, cfg.ToolIDs)
	if err != nil {
		return err
	}

	// 5. FC loop。
	for iter := 0; iter < cfg.MaxIterations; iter++ {
		req := llm.ChatReq{Model: modelName, Messages: msgs, Tools: tools, ToolChoice: "auto"}
		if cfg.Temperature != nil {
			req.Temperature = cfg.Temperature
		}
		if cfg.TopP != nil {
			req.TopP = cfg.TopP
		}
		resp, err := prov.Chat(ctx, req)
		if err != nil {
			return err
		}
		if len(resp.Choices) == 0 {
			return fmt.Errorf("agent: empty choices")
		}
		choice := resp.Choices[0]

		// 若 LLM 要调工具 -> 执行 tool_calls -> 结果回喂 -> 继续 loop。
		if choice.FinishReason == llm.FinishToolCalls && len(choice.Message.ToolCalls) > 0 {
			// assistant 消息(含 ToolCalls)加入对话。
			msgs = append(msgs, choice.Message)
			// 执行每个 tool_call。
			for _, tc := range choice.Message.ToolCalls {
				result, isErr, callErr := s.execToolCall(ctx, tc)
				if callErr != nil {
					result = "tool call error: " + callErr.Error()
					isErr = true
				}
				if isErr {
					result = "(工具返回错误) " + result
				}
				msgs = append(msgs, llm.Message{Role: llm.RoleTool, ToolCallID: tc.ID, Content: result})
			}
			continue
		}

		// 正常结束:choice.Message.Content 是最终回答 -> 推给 channel。
		if choice.Message.Content != "" {
			ch <- llm.StreamChunk{Delta: choice.Message.Content}
		}
		if resp.Usage != (llm.Usage{}) {
			ch <- llm.StreamChunk{Usage: &llm.Usage{PromptTokens: resp.Usage.PromptTokens, CompletionTokens: resp.Usage.CompletionTokens}}
		}
		return nil
	}

	// 达 max_iterations 仍未结束。
	ch <- llm.StreamChunk{Delta: "(已达最大迭代轮数,停止工具调用。)"}
	return nil
}

// buildTools 从 mcp.ListTools 按 toolIDs 过滤,转 llm.Tool。
func (s *Service) buildTools(ctx context.Context, toolIDs []int64) ([]llm.Tool, error) {
	if s.tools == nil || len(toolIDs) == 0 {
		return nil, nil
	}
	all, err := s.tools.ListTools(ctx)
	if err != nil {
		return nil, fmt.Errorf("agent: list mcp tools: %w", err)
	}
	idSet := map[int64]bool{}
	for _, id := range toolIDs {
		idSet[id] = true
	}
	out := make([]llm.Tool, 0, len(toolIDs))
	for _, t := range all {
		if !idSet[t.ID] {
			continue
		}
		// input_schema -> llm.ToolFunction.Parameters(JSON schema 原样)。
		var params map[string]any
		if t.InputSchema != nil {
			params = t.InputSchema
		} else {
			params = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		out = append(out, llm.Tool{
			Type: "function",
			Function: llm.ToolFunction{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  params,
			},
		})
	}
	return out, nil
}

// execToolCall 执行单个 tool_call:解析 args -> mcp.CallTool。
func (s *Service) execToolCall(ctx context.Context, tc llm.ToolCall) (string, bool, error) {
	if s.tools == nil {
		return "", true, fmt.Errorf("tool provider not configured")
	}
	// tool_call.Function.Name 是工具名,但 mcp.CallTool 需 toolID。
	// mcp.ListTools 返回的 MCPTool 有 Name,需按名查 ID。此处简化:遍历 ListTools 找 ID。
	// (FC 频率不高,可接受;优化:缓存 name->id map)
	all, err := s.tools.ListTools(ctx)
	if err != nil {
		return "", true, err
	}
	var toolID int64
	for _, t := range all {
		if t.Name == tc.Function.Name {
			toolID = t.ID
			break
		}
	}
	if toolID == 0 {
		return "", true, fmt.Errorf("tool %s not found", tc.Function.Name)
	}
	// args 是 JSON 字符串,解析为 map。
	args := map[string]any{}
	if tc.Function.Arguments != "" {
		if err := json.Unmarshal([]byte(tc.Function.Arguments), &args); err != nil {
			return "", true, fmt.Errorf("parse tool args: %w", err)
		}
	}
	return s.tools.CallTool(ctx, toolID, args)
}

// ── 辅助 ─────────────────────────────────────────────────────────

func firstUserQuery(msgs []llm.Message) string {
	for _, m := range msgs {
		if m.Role == llm.RoleUser {
			return m.Content
		}
	}
	return ""
}

// prependSystem 在 msgs 前插入 system 消息(若已有 system 则合并)。
func prependSystem(msgs []llm.Message, sys string) []llm.Message {
	if sys == "" {
		return msgs
	}
	out := make([]llm.Message, 0, len(msgs)+1)
	out = append(out, llm.Message{Role: llm.RoleSystem, Content: sys})
	out = append(out, msgs...)
	return out
}

// formatChunks 把 RAG chunk 拼成文本(同 chat.formatChunks 逻辑,agent 独立实现避免 import chat)。
func formatChunks(chunks []rag.Chunk) string {
	if len(chunks) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("请依据以下资料回答用户问题,资料不足时请说明:\n\n")
	for i, ch := range chunks {
		fmt.Fprintf(&sb, "---\n[%d] %s\n%s\n", i+1, ch.Filename, ch.Content)
	}
	sb.WriteString("---")
	return sb.String()
}
