package llm

import (
	"net/http"
	"testing"
	"time"
)

func TestDefaultHTTPClientCfg_HasReasonableDefaults(t *testing.T) {
	cfg := DefaultHTTPClientCfg()
	if cfg.DialTimeout <= 0 || cfg.DialTimeout > 30*time.Second {
		t.Fatalf("dial timeout out of range: %v", cfg.DialTimeout)
	}
	if cfg.ResponseHeaderTimeout <= 0 || cfg.ResponseHeaderTimeout > 5*time.Minute {
		t.Fatalf("response header timeout out of range: %v", cfg.ResponseHeaderTimeout)
	}
	if cfg.MaxIdleConnsPerHost <= 0 {
		t.Fatalf("max idle conns should be > 0")
	}
}

func TestNewLLMHTTPClient_NoClientTimeout(t *testing.T) {
	client := NewLLMHTTPClient(DefaultHTTPClientCfg())
	if client.Timeout != 0 {
		t.Fatalf("client.Timeout must remain 0 to avoid killing SSE; got %v", client.Timeout)
	}
	tr, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport should be *http.Transport, got %T", client.Transport)
	}
	if tr.ResponseHeaderTimeout == 0 {
		t.Fatalf("ResponseHeaderTimeout should be set")
	}
	if tr.TLSHandshakeTimeout == 0 {
		t.Fatalf("TLSHandshakeTimeout should be set")
	}
}

func TestNewLLMHTTPClient_ZeroFieldsBackfilled(t *testing.T) {
	// 只设其中一个字段,验证其它字段被默认值填充。
	client := NewLLMHTTPClient(HTTPClientCfg{
		ResponseHeaderTimeout: 10 * time.Second,
	})
	tr := client.Transport.(*http.Transport)
	def := DefaultHTTPClientCfg()
	if tr.ResponseHeaderTimeout != 10*time.Second {
		t.Fatalf("override lost: %v", tr.ResponseHeaderTimeout)
	}
	if tr.TLSHandshakeTimeout != def.TLSHandshakeTimeout {
		t.Fatalf("TLSHandshakeTimeout should default-fill to %v, got %v",
			def.TLSHandshakeTimeout, tr.TLSHandshakeTimeout)
	}
	if tr.IdleConnTimeout != def.IdleConnTimeout {
		t.Fatalf("IdleConnTimeout default-fill mismatch")
	}
}
