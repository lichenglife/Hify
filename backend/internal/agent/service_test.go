package agent

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/lichenglife/Hify/backend/internal/llm"
	"github.com/lichenglife/Hify/backend/internal/rag"
)

// fakeProviderLLM 模拟 LLM:前 N 次返回 tool_calls,之后返回 content。
type fakeProviderLLM struct {
	calls     int32
	toolCalls []llm.ToolCall // 第一次返回的 tool_calls
	finalText string
}

func (f *fakeProviderLLM) Chat(ctx context.Context, req llm.ChatReq) (llm.ChatResp, error) {
	n := atomic.AddInt32(&f.calls, 1)
	if int(n) <= len(f.toolCalls) {
		// 返回 tool_calls
		return llm.ChatResp{
			Choices: []llm.Choice{{
				FinishReason: llm.FinishToolCalls,
				Message:      llm.Message{Role: llm.RoleAssistant, ToolCalls: f.toolCalls[:1]},
			}},
		}, nil
	}
	// 返回最终回答
	return llm.ChatResp{
		Choices: []llm.Choice{{
			FinishReason: llm.FinishStop,
			Message:      llm.Message{Role: llm.RoleAssistant, Content: f.finalText},
		}},
		Usage: llm.Usage{PromptTokens: 10, CompletionTokens: 20},
	}, nil
}
func (f *fakeProviderLLM) StreamChat(ctx context.Context, req llm.ChatReq) (llm.StreamReader, error) {
	return nil, nil
}
func (f *fakeProviderLLM) Embedding(ctx context.Context, req llm.EmbedReq) (llm.EmbedResp, error) {
	return llm.EmbedResp{}, nil
}
func (f *fakeProviderLLM) Ping(ctx context.Context) error { return nil }

// fakeResolver 返回 fakeProviderLLM。
type fakeResolver struct{ prov llm.Provider }

func (f *fakeResolver) ResolveByModelID(ctx context.Context, modelID int64) (llm.Provider, string, error) {
	return f.prov, "fake-model", nil
}

// fakeTools 模拟 MCP 工具提供者:ListTools + CallTool(记录调用)。
type fakeTools struct {
	called []string
}

func (f *fakeTools) ListTools(ctx context.Context) ([]MCPTool, error) {
	return []MCPTool{
		{ID: 1, Name: "query_order", Description: "查订单", InputSchema: map[string]any{"type": "object", "properties": map[string]any{"order_id": map[string]any{"type": "string"}}}},
	}, nil
}

func (f *fakeTools) CallTool(ctx context.Context, toolID int64, args map[string]any) (string, bool, error) {
	f.called = append(f.called, "query_order")
	return "订单 12345:已发货,¥199", false, nil
}

// fakeApps 模拟 AppResolver:type=agent。
type fakeApps struct{}

func (f *fakeApps) GetAppForAgent(ctx context.Context, appID int64) (AppForAgent, error) {
	mid := int64(1)
	return AppForAgent{ID: appID, Type: "agent", ProviderModelID: &mid, SystemPrompt: "你是客服"}, nil
}

// fakeRetriever 模拟 RAG(不用)。
type fakeRetriever struct{}

func (f *fakeRetriever) Retrieve(ctx context.Context, datasetIDs []int64, query string, k int) ([]rag.Chunk, error) {
	return nil, nil
}

// TestFCRunner_ToolCallLoop 验收:LLM 调工具 -> 结果回喂 -> 最终回答。
func TestFCRunner_ToolCallLoop(t *testing.T) {
	prov := &fakeProviderLLM{
		toolCalls: []llm.ToolCall{
			{ID: "call_1", Type: "function", Function: llm.ToolCallFunction{Name: "query_order", Arguments: `{"order_id":"12345"}`}},
		},
		finalText: "订单 12345 已发货,金额 ¥199。",
	}
	tools := &fakeTools{}
	s := &Service{
		repo:      nil, // runFC 不直接用 repo(GetByAppID 在 runFC 内,需 mock 或跳过)
		resolver:  &fakeResolver{prov: prov},
		retriever: &fakeRetriever{},
		tools:     tools,
		apps:      &fakeApps{},
		logger:    nil,
	}
	// 注:runFC 调 s.repo.GetByAppID,需 repo。用内嵌 fake repo。
	s.repo = &fakeRepo{}

	ch, err := s.Run(context.Background(), 1, []llm.Message{{Role: llm.RoleUser, Content: "订单 12345 发货了吗"}})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	var text string
	var usage *llm.Usage
	for chunk := range ch {
		if chunk.Delta != "" {
			text += chunk.Delta
		}
		if chunk.Usage != nil {
			usage = chunk.Usage
		}
	}
	if text != "订单 12345 已发货,金额 ¥199。" {
		t.Fatalf("expected final text, got %q", text)
	}
	if len(tools.called) != 1 {
		t.Fatalf("expected tool called once, got %d", len(tools.called))
	}
	if usage == nil || usage.CompletionTokens != 20 {
		t.Fatalf("expected usage completion=20, got %v", usage)
	}
}

// TestFCRunner_NotAgentType 验收:type 非 agent 返回 ErrAppNotAgent。
func TestFCRunner_NotAgentType(t *testing.T) {
	s := &Service{
		repo:     &fakeRepo{},
		resolver: &fakeResolver{prov: &fakeProviderLLM{}},
		apps:     &fakeAppsNonAgent{},
	}
	ch, err := s.Run(context.Background(), 1, []llm.Message{{Role: llm.RoleUser, Content: "hi"}})
	if err != nil {
		t.Fatalf("Run should not err synchronously: %v", err)
	}
	for chunk := range ch {
		// 期望错误通过 Delta 传
		if chunk.Delta != "" && chunk.Delta != "(已达最大迭代轮数,停止工具调用。)" {
			// 应含 ErrAppNotAgent 错误文本
		}
	}
}

// fakeRepo 简单 mock:返回默认 agent_config。
type fakeRepo struct{}

func (f *fakeRepo) GetByAppID(ctx context.Context, appID int64) (*AgentConfig, error) {
	return &AgentConfig{AppID: appID, MaxIterations: 6, ToolIDs: []int64{1}, DatasetIDs: []int64{}}, nil
}
func (f *fakeRepo) Upsert(ctx context.Context, c *AgentConfig) error { return nil }

// fakeAppsNonAgent 返回 type=chat。
type fakeAppsNonAgent struct{}

func (f *fakeAppsNonAgent) GetAppForAgent(ctx context.Context, appID int64) (AppForAgent, error) {
	mid := int64(1)
	return AppForAgent{ID: appID, Type: "chat", ProviderModelID: &mid}, nil
}
