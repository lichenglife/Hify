// OpenAI 兼容 Provider 适配器。
//
// 覆盖范围(共享同一份代码，仅 BaseURL 不同):
//
//	OpenAI、DeepSeek、通义千问(DashScope OpenAI-compat 端点)、智谱 GLM、
//	Moonshot Kimi、Ollama 本地、vLLM 自部署
//
// 强约束(.claude/llm-reliability.md §5):
//
//   - 通过 NewLLMHTTPClient 注入 *http.Client；不在 Client.Timeout 上设值。
//   - SDK 自带 retry/timeout *必须* 不开启；本 SDK(go-openai)默认不自动重试，
//     不需要显式关闭，但任何升级 SDK 时都要复核此点。
//   - SDK 抛出的错误必须翻译为 *llm.Error，业务层不允许 errors.As(&openai.APIError{})。
package llm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	openai "github.com/sashabaranov/go-openai"
)

// ProviderTypeOpenAICompat 是 OpenAI 兼容适配器的统一标签。
//
// 用于 *llm.Error.Provider 字段和指标维度；多家国产/本地厂商共用此标签，
// "具体哪家"靠业务层的 model_providers.name / model_providers.base_url 区分。
const ProviderTypeOpenAICompat = "openai_compat"

// OpenAICompatibleCfg 构造 OpenAI 兼容裸 Provider 的入参。
//
//   - BaseURL  示例:
//     OpenAI            https://api.openai.com/v1
//     DeepSeek          https://api.deepseek.com/v1
//     DashScope         https://dashscope.aliyuncs.com/compatible-mode/v1
//     Ollama 本地         http://localhost:11434/v1
//   - APIKey   纯文本 key；Ollama 等不校验也必须传非空(SDK 校验)。
//   - HTTPClient 通常由调用方传入由 NewLLMHTTPClient 构造的 client；为 nil 时
//     适配器自行构造默认 client。
type OpenAICompatibleCfg struct {
	BaseURL    string
	APIKey     string
	HTTPClient *http.Client
}

// NewOpenAICompatible 构造一个 OpenAI 兼容裸 Provider。
//
// 返回的 Provider 是 *未包装可靠性中间件* 的形态；业务域不得直接调用本函数，
// 必须经过 provider.Service.Get(ctx, name)，由后者套上 WrapWithReliability。
func NewOpenAICompatible(cfg OpenAICompatibleCfg) Provider {
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = NewLLMHTTPClient(DefaultHTTPClientCfg())
	}

	sdkCfg := openai.DefaultConfig(cfg.APIKey)
	if cfg.BaseURL != "" {
		sdkCfg.BaseURL = cfg.BaseURL
	}
	sdkCfg.HTTPClient = httpClient
	// 注:go-openai v1.x 默认不会自动重试。一旦升级到带重试的版本，
	// 必须在此显式关闭以避免与 RetryProvider 装饰器叠加(双重退避)。

	return &openaiProvider{
		client: openai.NewClientWithConfig(sdkCfg),
	}
}

type openaiProvider struct {
	client *openai.Client
}

// ── Chat ─────────────────────────────────────────────────────────

func (p *openaiProvider) Chat(ctx context.Context, req ChatReq) (ChatResp, error) {
	sdkResp, err := p.client.CreateChatCompletion(ctx, p.buildSDKReq(req, false))
	if err != nil {
		return ChatResp{}, p.translateError(err)
	}
	return fromSDKChatResp(sdkResp), nil
}

// ── StreamChat ────────────────────────────────────────────────────

func (p *openaiProvider) StreamChat(ctx context.Context, req ChatReq) (StreamReader, error) {
	stream, err := p.client.CreateChatCompletionStream(ctx, p.buildSDKReq(req, true))
	if err != nil {
		return nil, p.translateError(err)
	}
	return &openaiStreamReader{stream: stream, provider: p}, nil
}

// openaiStreamReader 把 SDK 的 *ChatCompletionStream 适配为我们的 StreamReader。
type openaiStreamReader struct {
	stream   *openai.ChatCompletionStream
	provider *openaiProvider
}

func (r *openaiStreamReader) Recv() (StreamChunk, error) {
	sdkChunk, err := r.stream.Recv()
	if err != nil {
		// io.EOF 是流自然结束的信号，原样向上传递。
		if errors.Is(err, io.EOF) {
			return StreamChunk{}, io.EOF
		}
		return StreamChunk{}, r.provider.translateError(err)
	}
	return fromSDKStreamChunk(sdkChunk), nil
}

func (r *openaiStreamReader) Close() error {
	if r == nil || r.stream == nil {
		return nil
	}
	r.stream.Close()
	return nil
}

// ── Embedding ────────────────────────────────────────────────────

func (p *openaiProvider) Embedding(ctx context.Context, req EmbedReq) (EmbedResp, error) {
	sdkReq := openai.EmbeddingRequestStrings{
		Input: req.Inputs,
		Model: openai.EmbeddingModel(req.Model),
	}
	sdkResp, err := p.client.CreateEmbeddings(ctx, sdkReq)
	if err != nil {
		return EmbedResp{}, p.translateError(err)
	}
	out := EmbedResp{
		Model: req.Model, // SDK 在 EmbeddingResponse 中不一定回写 model 名
		Usage: Usage{
			PromptTokens: sdkResp.Usage.PromptTokens,
			TotalTokens:  sdkResp.Usage.TotalTokens,
		},
	}
	out.Data = make([]EmbedItem, 0, len(sdkResp.Data))
	for _, d := range sdkResp.Data {
		out.Data = append(out.Data, EmbedItem{
			Index:     d.Index,
			Embedding: d.Embedding,
		})
	}
	return out, nil
}

// ── Ping ─────────────────────────────────────────────────────────
//
// 走 GET /v1/models。OpenAI / DeepSeek / Ollama / vLLM / 通义 DashScope 均支持；
// 极少数极简实现可能不支持，此时返回的 404 会被翻译为 Retryable=false 的 *Error。

func (p *openaiProvider) Ping(ctx context.Context) error {
	if _, err := p.client.ListModels(ctx); err != nil {
		return p.translateError(err)
	}
	return nil
}

// ── 请求构造 ──────────────────────────────────────────────────────

func (p *openaiProvider) buildSDKReq(req ChatReq, stream bool) openai.ChatCompletionRequest {
	sdkReq := openai.ChatCompletionRequest{
		Model:     req.Model,
		Messages:  toSDKMessages(req.Messages),
		Tools:     toSDKTools(req.Tools),
		Stop:      req.Stop,
		MaxTokens: req.MaxTokens,
		Stream:    stream,
	}
	// 注:SDK 的 Temperature / TopP 是 float32 + omitempty，0 值无法显式发送，
	// 0 会被当作 "未设置"。这是 OpenAI 协议层的一个长期已知约束，业务侧若需要
	// 严格的 greedy decoding，应传 0.0001 或在更高层显式处理。
	if req.Temperature != nil {
		sdkReq.Temperature = *req.Temperature
	}
	if req.TopP != nil {
		sdkReq.TopP = *req.TopP
	}
	if req.ToolChoice != "" {
		sdkReq.ToolChoice = req.ToolChoice
	}
	return sdkReq
}

// ── 类型映射:llm → SDK ───────────────────────────────────────────

func toSDKMessages(msgs []Message) []openai.ChatCompletionMessage {
	if len(msgs) == 0 {
		return nil
	}
	out := make([]openai.ChatCompletionMessage, 0, len(msgs))
	for _, m := range msgs {
		sdkMsg := openai.ChatCompletionMessage{
			Role:       string(m.Role),
			Content:    m.Content,
			Name:       m.Name,
			ToolCallID: m.ToolCallID,
		}
		if len(m.ToolCalls) > 0 {
			sdkMsg.ToolCalls = make([]openai.ToolCall, 0, len(m.ToolCalls))
			for _, tc := range m.ToolCalls {
				sdkMsg.ToolCalls = append(sdkMsg.ToolCalls, openai.ToolCall{
					ID:   tc.ID,
					Type: openai.ToolType(tc.Type),
					Function: openai.FunctionCall{
						Name:      tc.Function.Name,
						Arguments: tc.Function.Arguments,
					},
				})
			}
		}
		out = append(out, sdkMsg)
	}
	return out
}

func toSDKTools(tools []Tool) []openai.Tool {
	if len(tools) == 0 {
		return nil
	}
	out := make([]openai.Tool, 0, len(tools))
	for _, t := range tools {
		toolType := t.Type
		if toolType == "" {
			toolType = "function"
		}
		out = append(out, openai.Tool{
			Type: openai.ToolType(toolType),
			Function: &openai.FunctionDefinition{
				Name:        t.Function.Name,
				Description: t.Function.Description,
				Parameters:  t.Function.Parameters,
			},
		})
	}
	return out
}

// ── 类型映射:SDK → llm ───────────────────────────────────────────

func fromSDKChatResp(r openai.ChatCompletionResponse) ChatResp {
	out := ChatResp{
		ID:    r.ID,
		Model: r.Model,
		Usage: Usage{
			PromptTokens:     r.Usage.PromptTokens,
			CompletionTokens: r.Usage.CompletionTokens,
			TotalTokens:      r.Usage.TotalTokens,
		},
	}
	out.Choices = make([]Choice, 0, len(r.Choices))
	for _, c := range r.Choices {
		msg := Message{
			Role:       Role(c.Message.Role),
			Content:    c.Message.Content,
			Name:       c.Message.Name,
			ToolCallID: c.Message.ToolCallID,
		}
		if len(c.Message.ToolCalls) > 0 {
			msg.ToolCalls = make([]ToolCall, 0, len(c.Message.ToolCalls))
			for _, tc := range c.Message.ToolCalls {
				msg.ToolCalls = append(msg.ToolCalls, ToolCall{
					ID:   tc.ID,
					Type: string(tc.Type),
					Function: ToolCallFunction{
						Name:      tc.Function.Name,
						Arguments: tc.Function.Arguments,
					},
				})
			}
		}
		out.Choices = append(out.Choices, Choice{
			Index:        c.Index,
			Message:      msg,
			FinishReason: mapFinishReason(string(c.FinishReason)),
		})
	}
	return out
}

func fromSDKStreamChunk(r openai.ChatCompletionStreamResponse) StreamChunk {
	chunk := StreamChunk{}
	// Usage-only 末尾 chunk(stream_options.include_usage 启用时)。
	if r.Usage != nil {
		chunk.Usage = &Usage{
			PromptTokens:     r.Usage.PromptTokens,
			CompletionTokens: r.Usage.CompletionTokens,
			TotalTokens:      r.Usage.TotalTokens,
		}
	}
	if len(r.Choices) == 0 {
		return chunk
	}
	first := r.Choices[0]
	chunk.Delta = first.Delta.Content
	chunk.FinishReason = mapFinishReason(string(first.FinishReason))
	if len(first.Delta.ToolCalls) > 0 {
		chunk.ToolCallsDelta = make([]ToolCallDiff, 0, len(first.Delta.ToolCalls))
		for _, tc := range first.Delta.ToolCalls {
			idx := 0
			if tc.Index != nil {
				idx = *tc.Index
			}
			chunk.ToolCallsDelta = append(chunk.ToolCallsDelta, ToolCallDiff{
				Index:     idx,
				ID:        tc.ID,
				Type:      string(tc.Type),
				Name:      tc.Function.Name,
				Arguments: tc.Function.Arguments,
			})
		}
	}
	return chunk
}

// mapFinishReason 把 OpenAI 协议的 finish_reason 映射为统一枚举。
func mapFinishReason(s string) FinishReason {
	switch s {
	case "":
		return ""
	case "stop":
		return FinishStop
	case "length":
		return FinishLength
	case "tool_calls", "function_call":
		return FinishToolCalls
	case "content_filter":
		return FinishContentFilter
	default:
		return FinishOther
	}
}

// ── 错误翻译 ──────────────────────────────────────────────────────

func (p *openaiProvider) translateError(err error) *Error {
	if err == nil {
		return nil
	}

	// SDK 返回结构化 API Error:有 HTTP 状态码 + JSON error 体。
	var apiErr *openai.APIError
	if errors.As(err, &apiErr) {
		return &Error{
			Provider:  ProviderTypeOpenAICompat,
			Status:    apiErr.HTTPStatusCode,
			Code:      apiErrorCodeString(apiErr),
			Msg:       apiErr.Message,
			Retryable: isHTTPStatusRetryable(apiErr.HTTPStatusCode),
			Cause:     err,
		}
	}

	// SDK 在请求层失败(连接拒绝 / 非 JSON 错误体 / ...)。
	var reqErr *openai.RequestError
	if errors.As(err, &reqErr) {
		// HTTPStatusCode 在网络错误场景下为 0；此时回退到网络层判断。
		retryable := isHTTPStatusRetryable(reqErr.HTTPStatusCode) ||
			(reqErr.HTTPStatusCode == 0 && isNetworkRetryable(reqErr.Err))
		return &Error{
			Provider:  ProviderTypeOpenAICompat,
			Status:    reqErr.HTTPStatusCode,
			Code:      "request_error",
			Msg:       reqErr.Error(),
			Retryable: retryable,
			Cause:     err,
		}
	}

	// 兜底:既不是 APIError 也不是 RequestError，多半是直接的网络错误
	// (ctx 取消、DNS 失败、TLS 失败等)。
	return &Error{
		Provider:  ProviderTypeOpenAICompat,
		Status:    0,
		Code:      "network_error",
		Msg:       err.Error(),
		Retryable: isNetworkRetryable(err),
		Cause:     err,
	}
}

// apiErrorCodeString 把 *openai.APIError.Code 的 any 类型规整为字符串。
//
// 注:OpenAI 文档里 code 可能是字符串(典型)或整数(部分 Azure 代理)。
// 缺失时回落到 Type 字段，仍为空则返回空字符串。
func apiErrorCodeString(apiErr *openai.APIError) string {
	if apiErr == nil {
		return ""
	}
	switch v := apiErr.Code.(type) {
	case string:
		if v != "" {
			return v
		}
	case int:
		if v != 0 {
			return fmt.Sprintf("%d", v)
		}
	case float64: // JSON number 反序列化通常给 float64
		if v != 0 {
			return fmt.Sprintf("%.0f", v)
		}
	}
	return apiErr.Type
}

// isHTTPStatusRetryable 按 .claude/llm-reliability.md §2.3 的错误分类决策表决定是否重试。
//
//   - 408 Request Timeout / 425 Too Early / 429 Rate Limit: 可重试
//   - 5xx Server Error: 可重试
//   - 401/403/400/413 等其它 4xx: 不可重试
//   - 0 (未拿到响应): 由上层网络判断决定，本函数返回 false 让调用方自己再走网络分类
func isHTTPStatusRetryable(status int) bool {
	switch {
	case status == 408, status == 425, status == 429:
		return true
	case status >= 500 && status <= 599:
		return true
	default:
		return false
	}
}
