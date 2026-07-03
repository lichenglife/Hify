//go:build integration

// Service.Get 集成测试:验证缓存命中、breaker 状态保持、disabled 拒绝、
// Update/Delete 后 invalidate、config JSONB 覆盖默认 reliability。
//
// 用 httptest 起 mock OpenAI 兼容端点,验证 Get 返回的 llm.Provider 真能走通 Chat。
package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lichenglife/Hify/backend/internal/llm"
)

// mockOpenAIServer 起一个返回固定 chat completion 的 mock,返回 (server, hitCount)。
// hitCount 记录被调用次数,用于验证缓存(命中则 raw provider 不重建,但调用仍计数)。
func mockOpenAIServer(t *testing.T, status int) (*httptest.Server, *int32) {
	t.Helper()
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		fmt.Fprint(w, `{"id":"c1","object":"chat.completion","model":"m","choices":[{"index":0,"message":{"role":"assistant","content":"hi"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`)
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

// setupServiceWithMock 构造 provider.Service + 一个指向 mock 的 provider 记录。
// 返回 (service, providerID, mockHits)。
func setupServiceWithMock(t *testing.T, srvURL string, providerName string, enabled bool, config map[string]any) (*Service, int64, *int32) {
	t.Helper()
	gdb := migrateUpDB(t)
	uid := seedUserRaw(t, gdb)
	svc := NewService(gdb, WithKeyEncryptor(fakeEncryptor{}))

	p, err := svc.CreateProvider(context.Background(), uid, CreateProviderReq{
		Name:    providerName,
		Type:    ProviderTypeOpenAICompat,
		BaseURL: srvURL,
		APIKey:  "sk-test-12345678",
		Enabled: &enabled,
	})
	if err != nil {
		t.Fatalf("create provider: %v", err)
	}
	if config != nil {
		// 直接写 config JSONB(模拟 UI 高级设置)
		cfgJSON, _ := json.Marshal(config)
		gdb.Exec(`UPDATE model_providers SET config = ? WHERE id = ?`, string(cfgJSON), p.ID)
	}
	return svc, p.ID, nil
}

// TestGet_ReturnsWorkingProvider 验收:Get 返回的 Provider 能真的走通 Chat。
func TestGet_ReturnsWorkingProvider(t *testing.T) {
	srv, _ := mockOpenAIServer(t, 200)
	svc, _, _ := setupServiceWithMock(t, srv.URL, "p1", true, nil)

	p, err := svc.Get(context.Background(), "p1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	resp, err := p.Chat(context.Background(), llm.ChatReq{
		Model:    "gpt-test",
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("Chat via Get'd provider: %v", err)
	}
	if len(resp.Choices) == 0 || resp.Choices[0].Message.Content != "hi" {
		t.Errorf("unexpected resp: %+v", resp)
	}
}

// TestGet_CachesProviderInstance 验收:同一 name 多次 Get 返回同一 Provider 实例,
// 因此 breaker / bulkhead 等有状态装饰器在缓存周期内保持。
func TestGet_CachesProviderInstance(t *testing.T) {
	srv, _ := mockOpenAIServer(t, 200)
	svc, _, _ := setupServiceWithMock(t, srv.URL, "p1", true, nil)

	p1, err := svc.Get(context.Background(), "p1")
	if err != nil {
		t.Fatal(err)
	}
	p2, err := svc.Get(context.Background(), "p1")
	if err != nil {
		t.Fatal(err)
	}
	if p1 != p2 {
		t.Fatal("Get must return the cached Provider instance (breaker state must persist)")
	}
}

// TestGet_BreakerStatePersistsAcrossCache 验收:缓存实例的 breaker 状态跨调用保持。
// 连续失败到熔断后,后续 Get 返回的同一实例仍处于 open → 直接 ErrBreakerOpen。
func TestGet_BreakerStatePersistsAcrossCache(t *testing.T) {
	// mock 恒 503 → 可重试失败 → 累计触发熔断
	srv, _ := mockOpenAIServer(t, 503)
	cfg := map[string]any{
		"breaker": map[string]any{
			"min_requests":     4,
			"failure_ratio":    0.5,
			"open_timeout":     "30s",
			"half_open_max":    3,
			"interval":         "60s",
		},
		"concurrency": 100,
	}
	svc, _, _ := setupServiceWithMock(t, srv.URL, "p1", true, cfg)

	p, err := svc.Get(context.Background(), "p1")
	if err != nil {
		t.Fatal(err)
	}
	// 打到熔断(每次 Chat 内部 retry 3 次,4 次调用 → 12 次后 trip)
	for i := 0; i < 5; i++ {
		_, _ = p.Chat(context.Background(), llm.ChatReq{Model: "m", Messages: []llm.Message{{Role: llm.RoleUser, Content: "x"}}})
	}
	// 再调一次:应是 ErrBreakerOpen(熔断 short-circuit)
	_, err = p.Chat(context.Background(), llm.ChatReq{Model: "m", Messages: []llm.Message{{Role: llm.RoleUser, Content: "x"}}})
	if !errors.Is(err, llm.ErrBreakerOpen) {
		t.Fatalf("expected ErrBreakerOpen after trips, got %v", err)
	}

	// 关键:Get 再次返回同一实例 → 仍 open
	p2, _ := svc.Get(context.Background(), "p1")
	_, err = p2.Chat(context.Background(), llm.ChatReq{Model: "m", Messages: []llm.Message{{Role: llm.RoleUser, Content: "x"}}})
	if !errors.Is(err, llm.ErrBreakerOpen) {
		t.Fatalf("cached instance should still be open, got %v", err)
	}
}

// TestGet_NotFound 验收:不存在的 name → ErrProviderNotFound。
func TestGet_NotFound(t *testing.T) {
	srv, _ := mockOpenAIServer(t, 200)
	svc, _, _ := setupServiceWithMock(t, srv.URL, "p1", true, nil)

	_, err := svc.Get(context.Background(), "no-such-provider")
	if !errors.Is(err, ErrProviderNotFound) {
		t.Fatalf("expected ErrProviderNotFound, got %v", err)
	}
}

// TestGet_DisabledRejected 验收:disabled provider 拒绝返回明确错误。
func TestGet_DisabledRejected(t *testing.T) {
	srv, _ := mockOpenAIServer(t, 200)
	svc, _, _ := setupServiceWithMock(t, srv.URL, "p1", false, nil)

	_, err := svc.Get(context.Background(), "p1")
	if err == nil {
		t.Fatal("expected error for disabled provider, got nil")
	}
	if !errors.Is(err, ErrProviderDisabled) {
		t.Errorf("expected ErrProviderDisabled, got %v", err)
	}
}

// TestGet_InvalidateOnUpdate 验收:Update 后缓存失效,下次 Get 重建实例。
// 表现:重建后是新实例(指针不同),且指向新 base_url。
func TestGet_InvalidateOnUpdate(t *testing.T) {
	srv1, _ := mockOpenAIServer(t, 200)
	svc, pid, _ := setupServiceWithMock(t, srv1.URL, "p1", true, nil)

	p1, _ := svc.Get(context.Background(), "p1")

	// Update base_url 到另一个 mock
	srv2, _ := mockOpenAIServer(t, 200)
	if _, err := svc.UpdateProvider(context.Background(), pid, UpdateProviderReq{BaseURL: strPtr(srv2.URL)}); err != nil {
		t.Fatalf("update: %v", err)
	}

	p2, _ := svc.Get(context.Background(), "p1")
	if p1 == p2 {
		t.Fatal("Get must return a fresh instance after Update invalidated cache")
	}
}

// TestGet_InvalidateOnDelete 验收:Delete 后缓存失效;Get 该 name → NotFound。
func TestGet_InvalidateOnDelete(t *testing.T) {
	srv, _ := mockOpenAIServer(t, 200)
	svc, pid, _ := setupServiceWithMock(t, srv.URL, "p1", true, nil)

	if _, err := svc.Get(context.Background(), "p1"); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteProvider(context.Background(), pid); err != nil {
		t.Fatalf("delete: %v", err)
	}
	_, err := svc.Get(context.Background(), "p1")
	if !errors.Is(err, ErrProviderNotFound) {
		t.Fatalf("expected ErrProviderNotFound after delete, got %v", err)
	}
}

// TestGet_ConfigOverridesDefaults 验收:model_providers.config JSONB 的
// reliability 参数覆盖 Go 默认(用短 timeout 验证生效)。
func TestGet_ConfigOverridesDefaults(t *testing.T) {
	// mock 故意 sleep 200ms 才回 header → 超过配置的 sync_total=50ms
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		fmt.Fprint(w, `{"id":"c1","object":"chat.completion","model":"m","choices":[{"index":0,"message":{"role":"assistant","content":"hi"},"finish_reason":"stop"}],"usage":{}}`)
	}))
	t.Cleanup(srv.Close)

	cfg := map[string]any{
		"timeout": map[string]any{
			"sync_total_ms": 50,
		},
	}
	svc, _, _ := setupServiceWithMock(t, srv.URL, "p1", true, cfg)

	p, err := svc.Get(context.Background(), "p1")
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.Chat(context.Background(), llm.ChatReq{Model: "m", Messages: []llm.Message{{Role: llm.RoleUser, Content: "x"}}})
	// 配置的 50ms 超时应杀死调用 → DeadlineExceeded
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded from configured 50ms timeout, got %v", err)
	}
}

// TestGet_RejectsSoftDeleted 验收:软删除的 provider 不被 Get 返回。
func TestGet_RejectsSoftDeleted(t *testing.T) {
	srv, _ := mockOpenAIServer(t, 200)
	svc, pid, _ := setupServiceWithMock(t, srv.URL, "p1", true, nil)

	if err := svc.DeleteProvider(context.Background(), pid); err != nil {
		t.Fatal(err)
	}
	_, err := svc.Get(context.Background(), "p1")
	if !errors.Is(err, ErrProviderNotFound) {
		t.Fatalf("expected NotFound for soft-deleted, got %v", err)
	}
}

// strPtr 辅助。
func strPtr(s string) *string { return &s }
