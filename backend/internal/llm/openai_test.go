package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// ── 测试辅助 ──────────────────────────────────────────────────────

// newProvider 构造一个指向 mock server 的 OpenAI 兼容 Provider。
// 用一个较小的 ResponseHeaderTimeout 让 "上游慢" 的负面用例能快速失败。
func newProvider(srvURL, apiKey string) Provider {
	httpCfg := DefaultHTTPClientCfg()
	httpCfg.ResponseHeaderTimeout = 2 * time.Second
	return NewOpenAICompatible(OpenAICompatibleCfg{
		BaseURL:    srvURL,
		APIKey:     apiKey,
		HTTPClient: NewLLMHTTPClient(httpCfg),
	})
}

// writeJSON 是 mock handler 写 JSON 响应的简化封装。
func writeJSON(t *testing.T, w http.ResponseWriter, status int, body any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		t.Fatalf("encode: %v", err)
	}
}

// extractErr 取出错误链中的 *Error；不存在则失败。
func extractErr(t *testing.T, err error) *Error {
	t.Helper()
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	var le *Error
	if !errors.As(err, &le) {
		t.Fatalf("expected *llm.Error, got %T: %v", err, err)
	}
	return le
}

// ── Chat 成功路径 ────────────────────────────────────────────────

func TestOpenAICompat_Chat_Success(t *testing.T) {
	var capturedAuth string
	mux := http.NewServeMux()
	mux.HandleFunc("/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		capturedAuth = r.Header.Get("Authorization")
		writeJSON(t, w, 200, map[string]any{
			"id":      "chatcmpl-test",
			"object":  "chat.completion",
			"created": 1,
			"model":   "gpt-test",
			"choices": []map[string]any{
				{
					"index":         0,
					"message":       map[string]any{"role": "assistant", "content": "hello"},
					"finish_reason": "stop",
				},
			},
			"usage": map[string]any{
				"prompt_tokens":     5,
				"completion_tokens": 3,
				"total_tokens":      8,
			},
		})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	p := newProvider(srv.URL, "sk-test")
	resp, err := p.Chat(context.Background(), ChatReq{
		Model:    "gpt-test",
		Messages: []Message{{Role: RoleUser, Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}

	if capturedAuth != "Bearer sk-test" {
		t.Errorf("auth header = %q", capturedAuth)
	}
	if resp.ID != "chatcmpl-test" || resp.Model != "gpt-test" {
		t.Errorf("envelope mismatch: %+v", resp)
	}
	if len(resp.Choices) != 1 || resp.Choices[0].Message.Content != "hello" {
		t.Errorf("choices mismatch: %+v", resp.Choices)
	}
	if resp.Choices[0].FinishReason != FinishStop {
		t.Errorf("finish_reason = %v", resp.Choices[0].FinishReason)
	}
	if resp.Usage.TotalTokens != 8 || resp.Usage.PromptTokens != 5 {
		t.Errorf("usage mismatch: %+v", resp.Usage)
	}
}

// ── Chat 工具调用响应 ────────────────────────────────────────────

func TestOpenAICompat_Chat_ToolCallsResponse(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, 200, map[string]any{
			"id":      "x",
			"object":  "chat.completion",
			"created": 1,
			"model":   "gpt-test",
			"choices": []map[string]any{
				{
					"index": 0,
					"message": map[string]any{
						"role":    "assistant",
						"content": "",
						"tool_calls": []map[string]any{
							{
								"id":   "call_1",
								"type": "function",
								"function": map[string]any{
									"name":      "get_weather",
									"arguments": `{"city":"Beijing"}`,
								},
							},
						},
					},
					"finish_reason": "tool_calls",
				},
			},
		})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	p := newProvider(srv.URL, "x")
	resp, err := p.Chat(context.Background(), ChatReq{
		Model:    "gpt-test",
		Messages: []Message{{Role: RoleUser, Content: "weather?"}},
		Tools: []Tool{{
			Type: "function",
			Function: ToolFunction{
				Name:        "get_weather",
				Description: "Get weather",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"city": map[string]any{"type": "string"},
					},
				},
			},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Choices[0].FinishReason != FinishToolCalls {
		t.Errorf("finish_reason = %v", resp.Choices[0].FinishReason)
	}
	if len(resp.Choices[0].Message.ToolCalls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(resp.Choices[0].Message.ToolCalls))
	}
	tc := resp.Choices[0].Message.ToolCalls[0]
	if tc.ID != "call_1" || tc.Function.Name != "get_weather" {
		t.Errorf("tool call mismatch: %+v", tc)
	}
	if tc.Function.Arguments != `{"city":"Beijing"}` {
		t.Errorf("arguments mismatch: %q", tc.Function.Arguments)
	}
}

// ── StreamChat ───────────────────────────────────────────────────

func TestOpenAICompat_StreamChat_SSE(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		flusher, _ := w.(http.Flusher)
		chunks := []string{
			`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"gpt-test","choices":[{"index":0,"delta":{"role":"assistant","content":"hello"}}]}`,
			`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"gpt-test","choices":[{"index":0,"delta":{"content":" world"}}]}`,
			`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"gpt-test","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
		}
		for _, c := range chunks {
			fmt.Fprintf(w, "data: %s\n\n", c)
			if flusher != nil {
				flusher.Flush()
			}
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	p := newProvider(srv.URL, "x")
	reader, err := p.StreamChat(context.Background(), ChatReq{
		Model:    "gpt-test",
		Messages: []Message{{Role: RoleUser, Content: "hi"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()

	var collected strings.Builder
	var finalReason FinishReason
	chunks := 0
	for {
		chunk, err := reader.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("recv: %v", err)
		}
		chunks++
		collected.WriteString(chunk.Delta)
		if chunk.FinishReason != "" {
			finalReason = chunk.FinishReason
		}
	}
	if collected.String() != "hello world" {
		t.Errorf("collected = %q", collected.String())
	}
	if finalReason != FinishStop {
		t.Errorf("finish_reason = %v", finalReason)
	}
	if chunks != 3 {
		t.Errorf("expected 3 chunks, got %d", chunks)
	}
}

// 验证流式 tool_calls 增量按 index 切片到达。
func TestOpenAICompat_StreamChat_ToolCallDeltas(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		flusher, _ := w.(http.Flusher)
		chunks := []string{
			`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"gpt-test","choices":[{"index":0,"delta":{"role":"assistant","tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"f"}}]}}]}`,
			`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"gpt-test","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"a\":"}}]}}]}`,
			`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"gpt-test","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"1}"}}]}}]}`,
			`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"gpt-test","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`,
		}
		for _, c := range chunks {
			fmt.Fprintf(w, "data: %s\n\n", c)
			if flusher != nil {
				flusher.Flush()
			}
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	p := newProvider(srv.URL, "x")
	reader, err := p.StreamChat(context.Background(), ChatReq{
		Model:    "gpt-test",
		Messages: []Message{{Role: RoleUser, Content: "go"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()

	var args strings.Builder
	var name, id string
	var reason FinishReason
	for {
		chunk, err := reader.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range chunk.ToolCallsDelta {
			if d.Name != "" {
				name = d.Name
			}
			if d.ID != "" {
				id = d.ID
			}
			args.WriteString(d.Arguments)
		}
		if chunk.FinishReason != "" {
			reason = chunk.FinishReason
		}
	}
	if id != "call_1" || name != "f" {
		t.Errorf("expected call_1/f, got %q/%q", id, name)
	}
	if args.String() != `{"a":1}` {
		t.Errorf("args = %q", args.String())
	}
	if reason != FinishToolCalls {
		t.Errorf("reason = %v", reason)
	}
}

// ── Embedding ────────────────────────────────────────────────────

func TestOpenAICompat_Embedding_Success(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/embeddings", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, 200, map[string]any{
			"object": "list",
			"model":  "text-embed-test",
			"data": []map[string]any{
				{"object": "embedding", "index": 0, "embedding": []float32{0.1, 0.2, 0.3}},
				{"object": "embedding", "index": 1, "embedding": []float32{0.4, 0.5, 0.6}},
			},
			"usage": map[string]any{"prompt_tokens": 4, "total_tokens": 4},
		})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	p := newProvider(srv.URL, "x")
	resp, err := p.Embedding(context.Background(), EmbedReq{
		Model:  "text-embed-test",
		Inputs: []string{"hello", "world"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Data) != 2 {
		t.Fatalf("expected 2 items, got %d", len(resp.Data))
	}
	if resp.Data[0].Embedding[0] != 0.1 || resp.Data[1].Embedding[2] != 0.6 {
		t.Errorf("vector content mismatch: %+v", resp.Data)
	}
	if resp.Usage.PromptTokens != 4 || resp.Usage.TotalTokens != 4 {
		t.Errorf("usage mismatch: %+v", resp.Usage)
	}
}

// ── Ping ─────────────────────────────────────────────────────────

func TestOpenAICompat_Ping_Success(t *testing.T) {
	hit := false
	mux := http.NewServeMux()
	mux.HandleFunc("/models", func(w http.ResponseWriter, r *http.Request) {
		hit = true
		writeJSON(t, w, 200, map[string]any{
			"object": "list",
			"data": []map[string]any{
				{"id": "gpt-test", "object": "model", "created": 1, "owned_by": "test"},
			},
		})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	p := newProvider(srv.URL, "x")
	if err := p.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !hit {
		t.Fatal("ping should hit /models")
	}
}

// ── 错误翻译:401 不可重试 ───────────────────────────────────────

func TestOpenAICompat_Error_Unauthorized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, 401, map[string]any{
			"error": map[string]any{
				"message": "Invalid API key",
				"type":    "invalid_request_error",
				"code":    "invalid_api_key",
			},
		})
	}))
	defer srv.Close()

	p := newProvider(srv.URL, "bad")
	_, err := p.Chat(context.Background(), ChatReq{
		Model:    "x",
		Messages: []Message{{Role: RoleUser, Content: "hi"}},
	})
	le := extractErr(t, err)
	if le.Status != 401 {
		t.Errorf("status = %d", le.Status)
	}
	if le.Retryable {
		t.Error("401 must not be retryable")
	}
	if le.Code != "invalid_api_key" {
		t.Errorf("code = %q", le.Code)
	}
	if le.Provider != ProviderTypeOpenAICompat {
		t.Errorf("provider = %q", le.Provider)
	}
}

// ── 错误翻译:429 可重试 ───────────────────────────────────────

func TestOpenAICompat_Error_RateLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "5")
		writeJSON(t, w, 429, map[string]any{
			"error": map[string]any{
				"message": "rate limit",
				"type":    "rate_limit_exceeded",
				"code":    "rate_limit_exceeded",
			},
		})
	}))
	defer srv.Close()

	p := newProvider(srv.URL, "x")
	_, err := p.Chat(context.Background(), ChatReq{
		Model:    "x",
		Messages: []Message{{Role: RoleUser, Content: "hi"}},
	})
	le := extractErr(t, err)
	if le.Status != 429 {
		t.Errorf("status = %d", le.Status)
	}
	if !le.Retryable {
		t.Error("429 must be retryable")
	}
	// 已知限制(P0-LLM-001a backlog):go-openai v1.41.2 的 handleErrorResp
	// 在构造 *APIError 时丢弃了响应 header(APIError 无 header 字段),
	// 因此适配器无法从 SDK 错误里拿到 Retry-After,le.RetryAfter 目前恒为 0。
	// retry 装饰器(P0-LLM-002)在 RetryAfter>0 时会优先采用(已单测覆盖),
	// 此处仅缺"适配器填充"这一步。修复方式:在 NewOpenAICompatible 注入的
	// *http.Client.Transport 上包一层 RoundTripper,429 时解析 Retry-After
	// 并经 ctx 传入 translateError。属于 P0-LLM-001a 范围,不在 P0-LLM-002 内。
	if le.RetryAfter != 0 {
		t.Logf("RetryAfter detected: %v (SDK now exposes header?)", le.RetryAfter)
	}
}

// ── 错误翻译:5xx 可重试 ───────────────────────────────────────

func TestOpenAICompat_Error_ServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, 503, map[string]any{
			"error": map[string]any{
				"message": "upstream overloaded",
				"type":    "server_error",
			},
		})
	}))
	defer srv.Close()

	p := newProvider(srv.URL, "x")
	_, err := p.Chat(context.Background(), ChatReq{
		Model:    "x",
		Messages: []Message{{Role: RoleUser, Content: "hi"}},
	})
	le := extractErr(t, err)
	if le.Status != 503 {
		t.Errorf("status = %d", le.Status)
	}
	if !le.Retryable {
		t.Error("5xx must be retryable")
	}
}

// ── 错误翻译:400 不可重试 ───────────────────────────────────────

func TestOpenAICompat_Error_BadRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, 400, map[string]any{
			"error": map[string]any{
				"message": "context too long",
				"type":    "invalid_request_error",
				"code":    "context_length_exceeded",
			},
		})
	}))
	defer srv.Close()

	p := newProvider(srv.URL, "x")
	_, err := p.Chat(context.Background(), ChatReq{
		Model:    "x",
		Messages: []Message{{Role: RoleUser, Content: "hi"}},
	})
	le := extractErr(t, err)
	if le.Status != 400 {
		t.Errorf("status = %d", le.Status)
	}
	if le.Retryable {
		t.Error("400 must not be retryable")
	}
}

// ── 错误翻译:网络错误 ───────────────────────────────────────────

func TestOpenAICompat_Error_NetworkUnreachable(t *testing.T) {
	// 选择 RFC 5737 文档保留地址 + 不存在端口，路由后立即拒绝/超时。
	p := newProvider("http://127.0.0.1:1", "x")

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := p.Chat(ctx, ChatReq{
		Model:    "x",
		Messages: []Message{{Role: RoleUser, Content: "hi"}},
	})
	le := extractErr(t, err)
	if le.Status != 0 {
		t.Errorf("expected status=0 for network error, got %d", le.Status)
	}
	if !le.Retryable {
		t.Errorf("network error should be retryable; le=%+v", le)
	}
}

// ── isHTTPStatusRetryable 决策表 ────────────────────────────────

func TestIsHTTPStatusRetryable_DecisionTable(t *testing.T) {
	cases := []struct {
		status int
		want   bool
	}{
		{200, false},
		{400, false},
		{401, false},
		{403, false},
		{404, false},
		{408, true},  // request timeout
		{413, false}, // payload too large
		{425, true},  // too early
		{429, true},  // rate limit
		{500, true},
		{502, true},
		{503, true},
		{504, true},
		{0, false}, // 让调用方走网络层判断
	}
	for _, c := range cases {
		if got := isHTTPStatusRetryable(c.status); got != c.want {
			t.Errorf("isHTTPStatusRetryable(%d) = %v want %v", c.status, got, c.want)
		}
	}
}

// ── mapFinishReason ──────────────────────────────────────────────

func TestMapFinishReason(t *testing.T) {
	cases := map[string]FinishReason{
		"":               "",
		"stop":           FinishStop,
		"length":         FinishLength,
		"tool_calls":     FinishToolCalls,
		"function_call":  FinishToolCalls,
		"content_filter": FinishContentFilter,
		"unknown_new":    FinishOther,
	}
	for in, want := range cases {
		if got := mapFinishReason(in); got != want {
			t.Errorf("mapFinishReason(%q) = %v want %v", in, got, want)
		}
	}
}

// ── 验证 SDK 注入的 HTTP Client 被使用(不是 SDK 内部默认 client)──

func TestOpenAICompat_UsesInjectedHTTPClient(t *testing.T) {
	// 给个会卡 ResponseHeaderTimeout 的 server,确认我们的 Client 配置生效。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 故意不写任何 header,睡眠超过我们配置的 ResponseHeaderTimeout。
		time.Sleep(500 * time.Millisecond)
		writeJSON(t, w, 200, map[string]any{
			"id": "x", "object": "chat.completion", "model": "x",
			"choices": []map[string]any{},
			"usage":   map[string]any{},
		})
	}))
	defer srv.Close()

	httpCfg := DefaultHTTPClientCfg()
	httpCfg.ResponseHeaderTimeout = 100 * time.Millisecond // 比 server sleep 短
	p := NewOpenAICompatible(OpenAICompatibleCfg{
		BaseURL:    srv.URL,
		APIKey:     "x",
		HTTPClient: NewLLMHTTPClient(httpCfg),
	})

	_, err := p.Chat(context.Background(), ChatReq{
		Model:    "x",
		Messages: []Message{{Role: RoleUser, Content: "hi"}},
	})
	le := extractErr(t, err)
	// 网络超时:Status=0, Retryable=true。
	if le.Status != 0 || !le.Retryable {
		t.Errorf("expected network-retryable error, got %+v", le)
	}
}
