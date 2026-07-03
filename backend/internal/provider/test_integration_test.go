//go:build integration

// P0-PROVIDER-004 连通性测试集成测试。
// 验收(契约 §5.7):POST /api/model-providers/:id/test 统一返回 200,
// body 为 {ok, latency_ms} 或 {ok:false, error:{code,message}}。
// 错误分类:401/403→provider_unauthorized、5xx/网络→provider_unavailable、超时→llm_timeout。
package provider

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lichenglife/Hify/backend/internal/llm"
)

// TestService_TestProvider_Success 验收:Ping 成功 → ok=true + latency_ms>0。
func TestService_TestProvider_Success(t *testing.T) {
	srv, _ := mockOpenAIServer(t, 200) // mockOpenAIServer 已在 get_integration_test.go 定义
	svc, pid, _ := setupServiceWithMock(t, srv.URL, "p1", true, nil)

	res, err := svc.TestProvider(context.Background(), pid)
	if err != nil {
		t.Fatalf("TestProvider: %v", err)
	}
	if !res.OK {
		t.Errorf("expected ok=true, got false: %+v", res)
	}
	// 本地 mock 往返可能 <1ms,Milliseconds() 截断为 0;只要非负即可。
	if res.LatencyMS < 0 {
		t.Errorf("expected latency_ms>=0, got %d", res.LatencyMS)
	}
}

// TestService_TestProvider_Unauthorized 验收:上游 401 → provider_unauthorized。
func TestService_TestProvider_Unauthorized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(401)
		w.Write([]byte(`{"error":{"message":"Invalid API key","type":"invalid_request_error","code":"invalid_api_key"}}`))
	}))
	t.Cleanup(srv.Close)
	svc, pid, _ := setupServiceWithMock(t, srv.URL, "p1", true, nil)

	res, _ := svc.TestProvider(context.Background(), pid)
	if res.OK {
		t.Fatal("expected ok=false on 401")
	}
	if res.ErrorCode != "provider_unauthorized" {
		t.Errorf("error code = %q, want provider_unauthorized", res.ErrorCode)
	}
}

// TestService_TestProvider_Unavailable 验收:上游 503 → provider_unavailable。
func TestService_TestProvider_Unavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(503)
		w.Write([]byte(`{"error":{"message":"overloaded","type":"server_error"}}`))
	}))
	t.Cleanup(srv.Close)
	svc, pid, _ := setupServiceWithMock(t, srv.URL, "p1", true, nil)

	res, _ := svc.TestProvider(context.Background(), pid)
	if res.OK {
		t.Fatal("expected ok=false on 503")
	}
	// 503 是可重试错误,重试耗尽后归类为 provider_unavailable
	if res.ErrorCode != "provider_unavailable" {
		t.Errorf("error code = %q, want provider_unavailable", res.ErrorCode)
	}
}

// TestService_TestProvider_Timeout 验收:超过 ping 阈值 → llm_timeout。
func TestService_TestProvider_Timeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(500 * time.Millisecond)
		w.WriteHeader(200)
	}))
	t.Cleanup(srv.Close)
	// 配置 50ms 超时
	cfg := map[string]any{"timeout": map[string]any{"sync_total_ms": 50}}
	svc, pid, _ := setupServiceWithMock(t, srv.URL, "p1", true, cfg)

	res, _ := svc.TestProvider(context.Background(), pid)
	if res.OK {
		t.Fatal("expected ok=false on timeout")
	}
	if res.ErrorCode != "llm_timeout" {
		t.Errorf("error code = %q, want llm_timeout", res.ErrorCode)
	}
}

// TestService_TestProvider_NotFound 验收:provider 不存在 → ErrProviderNotFound。
func TestService_TestProvider_NotFound(t *testing.T) {
	srv, _ := mockOpenAIServer(t, 200)
	svc, _, _ := setupServiceWithMock(t, srv.URL, "p1", true, nil)

	_, err := svc.TestProvider(context.Background(), 999999)
	if !errors.Is(err, ErrProviderNotFound) {
		t.Fatalf("expected ErrProviderNotFound, got %v", err)
	}
}

// TestService_TestProvider_Disabled 验收:disabled provider → ErrProviderDisabled。
func TestService_TestProvider_Disabled(t *testing.T) {
	srv, _ := mockOpenAIServer(t, 200)
	svc, pid, _ := setupServiceWithMock(t, srv.URL, "p1", false, nil)

	_, err := svc.TestProvider(context.Background(), pid)
	if !errors.Is(err, ErrProviderDisabled) {
		t.Fatalf("expected ErrProviderDisabled, got %v", err)
	}
}

// 确保包级符号被引用(llm 用于 service 实现)。
var _ = llm.ErrBreakerOpen
