package llm

import (
	"context"
	"errors"
	"io"
	"net"
	"syscall"
	"testing"
	"time"
)

// flakeyError 实现 net.Error，方便构造 timeout / temporary 网络错误。
type flakeyError struct {
	timeout bool
}

func (e *flakeyError) Error() string   { return "flakey" }
func (e *flakeyError) Timeout() bool   { return e.timeout }
func (e *flakeyError) Temporary() bool { return false }

func TestError_ErrorString(t *testing.T) {
	cases := []struct {
		name string
		err  *Error
		want string
	}{
		{
			name: "with status",
			err:  &Error{Provider: "openai_compat", Status: 401, Code: "unauthorized", Msg: "bad key"},
			want: "openai_compat: status=401 code=unauthorized msg=bad key",
		},
		{
			name: "no status (network)",
			err:  &Error{Provider: "openai_compat", Code: "network_error", Msg: "i/o timeout"},
			want: "openai_compat: code=network_error msg=i/o timeout",
		},
		{
			name: "empty provider",
			err:  &Error{Status: 500, Msg: "boom"},
			want: "llm: status=500 code= msg=boom",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.err.Error(); got != c.want {
				t.Fatalf("got %q want %q", got, c.want)
			}
		})
	}
}

func TestError_UnwrapAndAs(t *testing.T) {
	root := errors.New("root cause")
	le := &Error{Provider: "openai_compat", Status: 502, Cause: root, Retryable: true}

	// errors.Is 应能穿透 Cause
	if !errors.Is(le, root) {
		t.Fatalf("errors.Is should find root via Unwrap")
	}
	// errors.As 应能抽出 *Error
	var got *Error
	if !errors.As(le, &got) || got.Status != 502 {
		t.Fatalf("errors.As failed, got=%v", got)
	}
}

func TestIsRetryable_Sentinel(t *testing.T) {
	cases := map[string]error{
		"breaker open":    ErrBreakerOpen,
		"bulkhead full":   ErrBulkheadFull,
		"stream idle":     ErrStreamIdleTimeout,
		"context canceled": context.Canceled,
		"deadline":         context.DeadlineExceeded,
	}
	for name, err := range cases {
		t.Run(name, func(t *testing.T) {
			if IsRetryable(err) {
				t.Fatalf("expected not retryable: %v", err)
			}
		})
	}
}

func TestIsRetryable_LLMError(t *testing.T) {
	retry := &Error{Provider: "openai_compat", Status: 503, Retryable: true}
	noRetry := &Error{Provider: "openai_compat", Status: 400, Retryable: false}
	if !IsRetryable(retry) {
		t.Fatalf("503 should be retryable")
	}
	if IsRetryable(noRetry) {
		t.Fatalf("400 should not be retryable")
	}
}

func TestIsRetryable_Network(t *testing.T) {
	if !IsRetryable(io.ErrUnexpectedEOF) {
		t.Fatalf("unexpected EOF should be retryable")
	}
	if !IsRetryable(syscall.ECONNRESET) {
		t.Fatalf("ECONNRESET should be retryable")
	}
	if !IsRetryable(syscall.ECONNREFUSED) {
		t.Fatalf("ECONNREFUSED should be retryable")
	}
	if !IsRetryable(&flakeyError{timeout: true}) {
		t.Fatalf("net.Error.Timeout() should be retryable")
	}
	if IsRetryable(&flakeyError{timeout: false}) {
		t.Fatalf("non-timeout net.Error should not be retryable by default")
	}
}

func TestIsRetryable_Nil(t *testing.T) {
	if IsRetryable(nil) {
		t.Fatalf("nil error should not be retryable")
	}
}

func TestParseRetryAfter(t *testing.T) {
	cases := []struct {
		in   string
		want time.Duration
	}{
		{"", 0},
		{"   ", 0},
		{"3", 3 * time.Second},
		{"120", 120 * time.Second},
		{"-1", 0},
		{"abc", 0},
	}
	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			got := ParseRetryAfter(c.in)
			if got != c.want {
				t.Fatalf("ParseRetryAfter(%q) = %v want %v", c.in, got, c.want)
			}
		})
	}
}

func TestParseRetryAfter_HTTPDate(t *testing.T) {
	future := time.Now().Add(2 * time.Hour).UTC().Format(time.RFC1123)
	d := ParseRetryAfter(future)
	if d <= time.Hour || d > 2*time.Hour+time.Minute {
		t.Fatalf("expected ~2h, got %v", d)
	}
	past := time.Now().Add(-time.Hour).UTC().Format(time.RFC1123)
	if d := ParseRetryAfter(past); d != 0 {
		t.Fatalf("past time should yield 0, got %v", d)
	}
}

// 确保 *Error 与 stdlib net.Error 接口共存时 errors.As 还能正常工作。
func TestIsRetryable_NestedNetError(t *testing.T) {
	wrapped := &Error{
		Provider:  "openai_compat",
		Status:    0,
		Retryable: false, // 适配器没识别成 retryable
		Cause:     &flakeyError{timeout: true},
	}
	// llm.Error 显式 Retryable=false 应该胜过底层网络层判断。
	// 这是设计选择:适配器若认为某错误不可重试，外层必须尊重。
	if IsRetryable(wrapped) {
		t.Fatalf("when *Error.Retryable=false, IsRetryable must respect that")
	}
}

// 验证 errors.As 在长链路 wrap 下也能找到 *Error。
func TestIsRetryable_DeepWrap(t *testing.T) {
	deep := &wrappedErr{inner: &wrappedErr{inner: &Error{Status: 503, Retryable: true}}}
	if !IsRetryable(deep) {
		t.Fatalf("deeply wrapped retryable error should still be retryable")
	}
}

type wrappedErr struct{ inner error }

func (w *wrappedErr) Error() string { return "wrapped: " + w.inner.Error() }
func (w *wrappedErr) Unwrap() error { return w.inner }

// 保留 net 包导入(让编译器知道我们确实用到了 net 模块,虽然只是间接通过 net.Error)。
var _ net.Error = (*flakeyError)(nil)
