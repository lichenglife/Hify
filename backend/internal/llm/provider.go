// Package llm 定义所有外部 LLM 调用的统一抽象与可靠性中间件。
//
// 设计原则(见 .claude/llm-reliability.md):
//
//   - 业务域(chat / rag / agent / workflow)只能拿到 *已包装可靠性中间件*
//     的 Provider，禁止直接 new 厂商客户端绕过装饰器栈。
//   - 厂商差异下沉到本包内的 adapter 实现(openai.go / anthropic.go / gemini.go)。
//   - 装饰器叠加顺序固定为:
//     Metrics → Timeout → Breaker → Bulkhead → Retry → RawProvider
//     由 WrapWithReliability 统一负责，业务层不感知。
//
// 本包对外稳定的内容是:
//   - Provider 接口
//   - 统一数据结构(Message / ChatReq / ChatResp / StreamChunk / EmbedReq / EmbedResp)
//   - 错误类型 llm.Error + IsRetryable
//   - HTTP Client 工厂 NewLLMHTTPClient
package llm

import (
	"context"
	"io"
)

// Provider 是 LLM 调用的统一接口。
//
// 各厂商 adapter 必须实现这 4 个方法。可靠性装饰器也包装本接口，
// 因此装饰器与裸 adapter 在调用方眼里是同一类型。
type Provider interface {
	// Chat 同步对话。请求 / 响应都已映射到统一中间表示。
	// 调用方应在 ctx 上注入 WithTimeout(同步默认 60s)。
	Chat(ctx context.Context, req ChatReq) (ChatResp, error)

	// StreamChat 流式对话。返回 StreamReader，调用方负责 Close。
	// 重试只发生在 *首字节之前*；StreamReader.Recv() 报错不可重试。
	StreamChat(ctx context.Context, req ChatReq) (StreamReader, error)

	// Embedding 批量向量化。返回顺序与输入顺序一一对应。
	Embedding(ctx context.Context, req EmbedReq) (EmbedResp, error)

	// Ping 连通性测试(供 admin UI 的「测试连接」按钮)。
	// 成功返回 nil；失败返回 *Error，调用方据此映射 HTTP 错误码。
	Ping(ctx context.Context) error
}

// StreamReader 是流式响应的迭代器。
//
//   - Recv 在流结束时返回 (StreamChunk{}, io.EOF)。
//   - Recv 在 ctx 取消时返回 ctx.Err()。
//   - Recv 在空闲超时(默认 30s 没新 chunk)时返回 ErrStreamIdleTimeout。
//   - Close 必须可重复调用且幂等。
//
// 实现要求:
//   - 内部任何 goroutine 都必须监听 ctx.Done()。
//   - Recv 在返回非 nil 错误后，下一次 Recv 必须仍返回相同错误(或 io.EOF)，
//     不能 panic。
type StreamReader interface {
	Recv() (StreamChunk, error)
	io.Closer
}
