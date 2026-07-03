package llm

import (
	"io"
	"sync"
	"time"
)

// IdleTimeoutReader 包装一个 io.ReadCloser，对每次 Read 应用 "空闲超时"。
//
// 用途:LLM 流式响应在 ResponseHeader 收到之后，server 可能因下游慢而长时间
// 不再吐出 chunk。普通 http.Client.Timeout 会无差别掐整条流(连首字节前的
// 慢响应也算)；本 reader 只关心 "两个 chunk 之间" 的空闲间隔。
//
// 行为:
//   - 每次 Read 启动后，最多等待 timeout；超时则关闭底层 reader，返回 ErrStreamIdleTimeout。
//   - 一旦发生超时，后续 Read 永远返回 ErrStreamIdleTimeout，不再读取底层。
//   - Close 是幂等的，可被超时路径与调用方各调一次。
//
// 注意:Read 内部会启动一个 goroutine 调用底层 reader。当超时触发时，
// 关闭底层 reader 会让该 goroutine 内的 Read 立刻返回 EOF/closed 错误，
// 因此 goroutine 在最坏情况下也只多活一次系统调用的时间，不会泄漏。
type IdleTimeoutReader struct {
	inner   io.ReadCloser
	timeout time.Duration

	mu     sync.Mutex
	closed bool
	failed bool
}

// NewIdleTimeoutReader 构造一个 idle reader；timeout <= 0 时不启用超时治理(原样透传)。
func NewIdleTimeoutReader(r io.ReadCloser, timeout time.Duration) io.ReadCloser {
	if timeout <= 0 {
		return r
	}
	return &IdleTimeoutReader{inner: r, timeout: timeout}
}

// Read 实现 io.Reader。
func (ir *IdleTimeoutReader) Read(p []byte) (int, error) {
	ir.mu.Lock()
	if ir.failed {
		ir.mu.Unlock()
		return 0, ErrStreamIdleTimeout
	}
	if ir.closed {
		ir.mu.Unlock()
		return 0, io.ErrClosedPipe
	}
	ir.mu.Unlock()

	type result struct {
		n   int
		err error
	}
	ch := make(chan result, 1)
	go func() {
		n, err := ir.inner.Read(p)
		// 用 buffered channel + select default 避免 goroutine 在超时已触发后悬挂:
		// 主流程已经走超时分支并关闭 reader 后，本 goroutine 的 Read 会立刻返回；
		// 此时 ch 仍能接收一次发送(buffer=1)，不会阻塞，goroutine 自然结束。
		ch <- result{n: n, err: err}
	}()

	timer := time.NewTimer(ir.timeout)
	defer timer.Stop()

	select {
	case res := <-ch:
		return res.n, res.err
	case <-timer.C:
		ir.markFailed()
		_ = ir.inner.Close() // 让上面 goroutine 立刻返回
		return 0, ErrStreamIdleTimeout
	}
}

// Close 关闭底层 reader；幂等。
func (ir *IdleTimeoutReader) Close() error {
	ir.mu.Lock()
	if ir.closed {
		ir.mu.Unlock()
		return nil
	}
	ir.closed = true
	ir.mu.Unlock()
	return ir.inner.Close()
}

func (ir *IdleTimeoutReader) markFailed() {
	ir.mu.Lock()
	ir.failed = true
	ir.closed = true
	ir.mu.Unlock()
}
