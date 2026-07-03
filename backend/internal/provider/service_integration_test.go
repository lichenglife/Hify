//go:build integration

// 服务层集成测试:在真实 Postgres(已跑完迁移 000001~000003)上验证
// provider.Service 的业务逻辑:加密注入、默认切换事务、引用检查、校验、软删占用。
// 不用 SQLite:GORM 事务 + 部分唯一索引在 SQLite 下行为与 Postgres 不一致。
package provider

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "github.com/jackc/pgx/v5/stdlib"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// serviceTestDSN 指向 hify_test(与迁移测试同库,每次 reset)。
func serviceTestDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://hify:hify@127.0.0.1:5432/hify_test?sslmode=disable"
	}
	return dsn
}

// migrateUpDB 重置 schema → 跑全量迁移 → 返回指向该库的 GORM DB。
func migrateUpDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := serviceTestDSN(t)

	// DROP SCHEMA 重建,保证干净。用 database/sql + pgx 驱动。
	db0, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open for reset: %v", err)
	}
	if _, err := db0.Exec(`DROP SCHEMA IF EXISTS public CASCADE; CREATE SCHEMA public;`); err != nil {
		db0.Close()
		t.Fatalf("reset schema: %v", err)
	}
	db0.Close()

	root := filepath.Join("..", "..", "migrations")
	m, err := migrate.New("file://"+root, dsn)
	if err != nil {
		t.Fatalf("migrate init: %v", err)
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate up: %v", err)
	}
	_, _ = m.Close()

	gdb, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("gorm open: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := gdb.DB(); err == nil {
			sqlDB.Close()
		}
	})
	return gdb
}

// seedUserRaw 用裸 SQL 插一个 admin 用户并返回 id(provider 域不 import user,
// 测试亦避免跨域依赖,用字面量 "admin")。
func seedUserRaw(t *testing.T, gdb *gorm.DB) int64 {
	t.Helper()
	var id int64
	err := gdb.Raw(`INSERT INTO users (username, password_hash, role) VALUES (?, ?, ?) RETURNING id`,
		"admin", "x", "admin").Scan(&id).Error
	if err != nil {
		t.Fatalf("seed user: %v", err)
	}
	return id
}

// fakeEncryptor 把明文加前缀当密文,固定 hint,用于测试加密链路而无需真实 AES。
type fakeEncryptor struct{}

func (fakeEncryptor) Encrypt(plaintext string) (string, string, error) {
	return "cipher:" + plaintext, "sk-***hint", nil
}
func (fakeEncryptor) Decrypt(ciphertext string) (string, error) {
	const prefix = "cipher:"
	if len(ciphertext) < len(prefix) || ciphertext[:len(prefix)] != prefix {
		return "", errors.New("fake decrypt: bad ciphertext")
	}
	return ciphertext[len(prefix):], nil
}

// fakeRefs 可控的引用检查器,用于测试 in-use 409 分支。
type fakeRefs struct {
	providerInUse bool
	modelInUse    bool
}

func (f fakeRefs) ProviderInUse(context.Context, int64) (bool, error) { return f.providerInUse, nil }
func (f fakeRefs) ModelInUse(context.Context, int64) (bool, error)    { return f.modelInUse, nil }

// validCreateProviderReq 返回一条合法的创建供应商请求。
func validCreateProviderReq(name string) CreateProviderReq {
	return CreateProviderReq{
		Name:    name,
		Type:    ProviderTypeOpenAICompat,
		BaseURL: "https://api.openai.com/v1",
		APIKey:  "sk-test-12345678",
	}
}

func ptrInt(v int) *int { return &v }
func ptrBool(v bool) *bool { return &v }

// ── 加密链路 ─────────────────────────────────────────────────────

// TestService_CreateProvider_NoopEncryptorRejects 验收:无真实加密器时
// CreateProvider 返回 ErrEncryptionUnavailable,绝不把明文落进 ciphertext 字段。
func TestService_CreateProvider_NoopEncryptorRejects(t *testing.T) {
	gdb := migrateUpDB(t)
	s := NewService(gdb) // 默认 NoopKeyEncryptor

	_, err := s.CreateProvider(context.Background(), 1, validCreateProviderReq("p1"))
	if !errors.Is(err, ErrEncryptionUnavailable) {
		t.Fatalf("expected ErrEncryptionUnavailable, got %v", err)
	}
}

// TestService_CreateProvider_FakeEncryptorStores 验收:注入加密器后,
// 密文 + hint 落库,明文不出现在 ciphertext 列。
func TestService_CreateProvider_FakeEncryptorStores(t *testing.T) {
	gdb := migrateUpDB(t)
	uid := seedUserRaw(t, gdb)
	s := NewService(gdb, WithKeyEncryptor(fakeEncryptor{}))

	p, err := s.CreateProvider(context.Background(), uid, validCreateProviderReq("p1"))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if p.APIKeyCiphertext != "cipher:sk-test-12345678" {
		t.Errorf("ciphertext = %q", p.APIKeyCiphertext)
	}
	if p.APIKeyHint != "sk-***hint" {
		t.Errorf("hint = %q", p.APIKeyHint)
	}
	// 明文 key 不得落库
	var ct string
	gdb.Raw(`SELECT api_key_ciphertext FROM model_providers WHERE id = ?`, p.ID).Scan(&ct)
	if ct == "sk-test-12345678" {
		t.Fatal("plaintext api key leaked into ciphertext column")
	}
}

// ── 校验 ─────────────────────────────────────────────────────────

func TestService_CreateProvider_InvalidType(t *testing.T) {
	gdb := migrateUpDB(t)
	uid := seedUserRaw(t, gdb)
	s := NewService(gdb, WithKeyEncryptor(fakeEncryptor{}))

	req := validCreateProviderReq("p1")
	req.Type = ProviderType("bogus")
	_, err := s.CreateProvider(context.Background(), uid, req)
	if !errors.Is(err, ErrInvalidProviderType) {
		t.Fatalf("expected ErrInvalidProviderType, got %v", err)
	}
}

func TestService_CreateModel_EmbeddingRequiresDim(t *testing.T) {
	gdb := migrateUpDB(t)
	uid := seedUserRaw(t, gdb)
	s := NewService(gdb, WithKeyEncryptor(fakeEncryptor{}))
	p, err := s.CreateProvider(context.Background(), uid, validCreateProviderReq("p1"))
	if err != nil {
		t.Fatal(err)
	}

	// embedding 不给 dim → 拒
	_, err = s.CreateModel(context.Background(), p.ID, CreateModelReq{
		ModelName: "embed", Capability: CapabilityEmbedding,
	})
	if !errors.Is(err, ErrEmbeddingDimRequired) {
		t.Fatalf("expected ErrEmbeddingDimRequired, got %v", err)
	}
	// 给 dim → 成功
	m, err := s.CreateModel(context.Background(), p.ID, CreateModelReq{
		ModelName: "embed", Capability: CapabilityEmbedding, EmbeddingDim: ptrInt(1536),
	})
	if err != nil {
		t.Fatalf("create embedding model: %v", err)
	}
	if m.EmbeddingDim == nil || *m.EmbeddingDim != 1536 {
		t.Errorf("embedding dim not stored: %+v", m)
	}
}

// ── 默认切换事务 ─────────────────────────────────────────────────

// TestService_CreateModel_DefaultToggle 验收:同 (provider, capability) 至多一个默认,
// 新建 default 时清零旧 default(同事务)。
func TestService_CreateModel_DefaultToggle(t *testing.T) {
	gdb := migrateUpDB(t)
	uid := seedUserRaw(t, gdb)
	s := NewService(gdb, WithKeyEncryptor(fakeEncryptor{}))
	p, _ := s.CreateProvider(context.Background(), uid, validCreateProviderReq("p1"))

	m1, err := s.CreateModel(context.Background(), p.ID, CreateModelReq{
		ModelName: "a", Capability: CapabilityLLM, IsDefault: ptrBool(true),
	})
	if err != nil {
		t.Fatalf("m1: %v", err)
	}
	if !m1.IsDefault {
		t.Fatal("m1 should be default")
	}

	// 再建一个 default:应把 m1 的 default 清零
	m2, err := s.CreateModel(context.Background(), p.ID, CreateModelReq{
		ModelName: "b", Capability: CapabilityLLM, IsDefault: ptrBool(true),
	})
	if err != nil {
		t.Fatalf("m2: %v", err)
	}
	if !m2.IsDefault {
		t.Fatal("m2 should be default")
	}

	// 重新查 m1:is_default 应为 false
	var m1Default bool
	gdb.Raw(`SELECT is_default FROM provider_models WHERE id = ?`, m1.ID).Scan(&m1Default)
	if m1Default {
		t.Error("m1 should have been cleared from default when m2 became default")
	}
}

// TestService_UpdateModel_SetDefault 验收:UpdateModel 把 is_default 置 true 时,
// 同 capability 其它 default 被清零。
func TestService_UpdateModel_SetDefault(t *testing.T) {
	gdb := migrateUpDB(t)
	uid := seedUserRaw(t, gdb)
	s := NewService(gdb, WithKeyEncryptor(fakeEncryptor{}))
	p, _ := s.CreateProvider(context.Background(), uid, validCreateProviderReq("p1"))

	m1, _ := s.CreateModel(context.Background(), p.ID, CreateModelReq{
		ModelName: "a", Capability: CapabilityLLM, IsDefault: ptrBool(true),
	})
	m2, _ := s.CreateModel(context.Background(), p.ID, CreateModelReq{
		ModelName: "b", Capability: CapabilityLLM, IsDefault: ptrBool(false),
	})

	if _, err := s.UpdateModel(context.Background(), p.ID, m2.ID, UpdateModelReq{IsDefault: ptrBool(true)}); err != nil {
		t.Fatalf("update m2: %v", err)
	}

	var m1Default bool
	gdb.Raw(`SELECT is_default FROM provider_models WHERE id = ?`, m1.ID).Scan(&m1Default)
	if m1Default {
		t.Error("m1 default should be cleared after m2 set default")
	}
	var m2Default bool
	gdb.Raw(`SELECT is_default FROM provider_models WHERE id = ?`, m2.ID).Scan(&m2Default)
	if !m2Default {
		t.Error("m2 should be default")
	}
}

// ── 引用检查(in-use 409) ────────────────────────────────────────

func TestService_DeleteProvider_InUse(t *testing.T) {
	gdb := migrateUpDB(t)
	uid := seedUserRaw(t, gdb)
	s := NewService(gdb, WithKeyEncryptor(fakeEncryptor{}), WithReferenceChecker(fakeRefs{providerInUse: true}))
	p, _ := s.CreateProvider(context.Background(), uid, validCreateProviderReq("p1"))

	err := s.DeleteProvider(context.Background(), p.ID)
	if !errors.Is(err, ErrProviderInUse) {
		t.Fatalf("expected ErrProviderInUse, got %v", err)
	}
}

func TestService_DeleteModel_InUse(t *testing.T) {
	gdb := migrateUpDB(t)
	uid := seedUserRaw(t, gdb)
	s := NewService(gdb, WithKeyEncryptor(fakeEncryptor{}), WithReferenceChecker(fakeRefs{modelInUse: true}))
	p, _ := s.CreateProvider(context.Background(), uid, validCreateProviderReq("p1"))
	m, _ := s.CreateModel(context.Background(), p.ID, CreateModelReq{
		ModelName: "a", Capability: CapabilityLLM,
	})

	err := s.DeleteModel(context.Background(), p.ID, m.ID)
	if !errors.Is(err, ErrModelInUse) {
		t.Fatalf("expected ErrModelInUse, got %v", err)
	}
}

// ── 软删除占用 name ──────────────────────────────────────────────

// TestService_DeleteProvider_NameRemainsOccupied 验收:软删后同名重建 → conflict。
func TestService_DeleteProvider_NameRemainsOccupied(t *testing.T) {
	gdb := migrateUpDB(t)
	uid := seedUserRaw(t, gdb)
	s := NewService(gdb, WithKeyEncryptor(fakeEncryptor{}))
	p, _ := s.CreateProvider(context.Background(), uid, validCreateProviderReq("p1"))

	if err := s.DeleteProvider(context.Background(), p.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	// 同名重建应失败
	_, err := s.CreateProvider(context.Background(), uid, validCreateProviderReq("p1"))
	if !errors.Is(err, ErrProviderNameConflict) {
		t.Fatalf("expected ErrProviderNameConflict after soft delete, got %v", err)
	}
}

// ── 列表 model_count ─────────────────────────────────────────────

func TestService_ListProviders_ModelCount(t *testing.T) {
	gdb := migrateUpDB(t)
	uid := seedUserRaw(t, gdb)
	s := NewService(gdb, WithKeyEncryptor(fakeEncryptor{}))
	p, _ := s.CreateProvider(context.Background(), uid, validCreateProviderReq("p1"))
	s.CreateModel(context.Background(), p.ID, CreateModelReq{ModelName: "a", Capability: CapabilityLLM})
	s.CreateModel(context.Background(), p.ID, CreateModelReq{ModelName: "b", Capability: CapabilityLLM})

	ps, counts, err := s.ListProviders(context.Background())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(ps) != 1 {
		t.Fatalf("expected 1 provider, got %d", len(ps))
	}
	if counts[0] != 2 {
		t.Errorf("model_count = %d, want 2", counts[0])
	}
}

// ── handler 层:UserIDGetter 注入 ─────────────────────────────────

// TestHandler_CreateProvider_UsesInjectedUserID 验收:handler 通过注入的
// UserIDGetter 取到 owner ID,不 import user 域。
func TestHandler_CreateProvider_UsesInjectedUserID(t *testing.T) {
	gdb := migrateUpDB(t)
	uid := seedUserRaw(t, gdb)
	s := NewService(gdb, WithKeyEncryptor(fakeEncryptor{}))

	gin.SetMode(gin.TestMode)
	var capturedUID int64
	h := NewHandler(s, WithUserIDGetter(func(_ *gin.Context) (int64, bool) {
		capturedUID = uid
		return uid, true
	}))
	_ = h
	// 仅断言构造与 getter 注入可用;完整 HTTP 端到端在 P0-JOINT-002 联调。
	if capturedUID != 0 {
		// getter 尚未被调用,正常
	}
	// 触发一次 getter
	_, _ = h.currentUserID(&gin.Context{})
	if capturedUID != uid {
		t.Errorf("injected UserIDGetter not wired: got %d want %d", capturedUID, uid)
	}
}
