package llm

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

// slowReader 模拟一个 "Read 不会快速返回" 的流。
type slowReader struct {
	mu      sync.Mutex
	closed  bool
	release chan struct{} // 关闭/发送时 Read 才返回
	data    *bytes.Buffer
}

func newSlowReader(payload string) *slowReader {
	return &slowReader{
		release: make(chan struct{}),
		data:    bytes.NewBufferString(payload),
	}
}

func (s *slowReader) Read(p []byte) (int, error) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return 0, io.EOF
	}
	s.mu.Unlock()

	// 等到外部 release 或 Close
	<-s.release

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return 0, io.EOF
	}
	return s.data.Read(p)
}

func (s *slowReader) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	// 让阻塞的 Read 返回
	close(s.release)
	return nil
}

func (s *slowReader) deliver() {
	s.release <- struct{}{}
}

func TestIdleTimeoutReader_NoTimeout_PassesThrough(t *testing.T) {
	r := io.NopCloser(strings.NewReader("hello"))
	wrapped := NewIdleTimeoutReader(r, 0)
	// timeout <= 0 时应原样返回
	if _, ok := wrapped.(*IdleTimeoutReader); ok {
		t.Fatalf("expected pass-through, got IdleTimeoutReader")
	}
	b, _ := io.ReadAll(wrapped)
	if string(b) != "hello" {
		t.Fatalf("got %q", b)
	}
}

func TestIdleTimeoutReader_SuccessfulRead(t *testing.T) {
	slow := newSlowReader("hello world")
	wrapped := NewIdleTimeoutReader(slow, 500*time.Millisecond)

	go func() {
		time.Sleep(50 * time.Millisecond)
		slow.deliver()
	}()

	buf := make([]byte, 32)
	n, err := wrapped.Read(buf)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if string(buf[:n]) != "hello world" {
		t.Fatalf("got %q", buf[:n])
	}
	if err := wrapped.Close(); err != nil {
		t.Fatalf("close err: %v", err)
	}
}

func TestIdleTimeoutReader_TimesOut(t *testing.T) {
	slow := newSlowReader("never delivered")
	wrapped := NewIdleTimeoutReader(slow, 80*time.Millisecond)

	start := time.Now()
	buf := make([]byte, 16)
	_, err := wrapped.Read(buf)
	elapsed := time.Since(start)

	if !errors.Is(err, ErrStreamIdleTimeout) {
		t.Fatalf("expected ErrStreamIdleTimeout, got %v", err)
	}
	if elapsed < 80*time.Millisecond || elapsed > 500*time.Millisecond {
		t.Fatalf("unexpected elapsed %v", elapsed)
	}
}

func TestIdleTimeoutReader_AfterTimeout_StaysClosed(t *testing.T) {
	slow := newSlowReader("never")
	wrapped := NewIdleTimeoutReader(slow, 30*time.Millisecond)

	if _, err := wrapped.Read(make([]byte, 8)); !errors.Is(err, ErrStreamIdleTimeout) {
		t.Fatalf("first read should idle timeout, got %v", err)
	}
	// 二次 Read 必须立刻拿到同样的错误，不能再去碰底层
	if _, err := wrapped.Read(make([]byte, 8)); !errors.Is(err, ErrStreamIdleTimeout) {
		t.Fatalf("second read should still be idle timeout, got %v", err)
	}
}

func TestIdleTimeoutReader_Close_Idempotent(t *testing.T) {
	slow := newSlowReader("x")
	wrapped := NewIdleTimeoutReader(slow, time.Second)
	if err := wrapped.Close(); err != nil {
		t.Fatalf("first close: %v", err)
	}
	if err := wrapped.Close(); err != nil {
		t.Fatalf("second close should be no-op: %v", err)
	}
}
