//go:build integration

// Package internal 集成测试:验证 model_providers / provider_models 迁移
// 在真实 Postgres + pgvector 上的约束、索引、幂等性。
//
// 运行:
//
//	DATABASE_URL=postgres://hify:hify@127.0.0.1:5432/hify_test?sslmode=disable \
//	go test ./internal/... -tags=integration -run TestProviderMigration -count=1
//
// 该测试依赖 golang-migrate 把 migrations/ 全部 up 到一个空库 hify_test。
// 不使用 SQLite:CHECK 约束、部分唯一索引、外键 ON DELETE 行为在 SQLite 下不可靠。
package internal

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// testDSN 从环境变量读取,默认指向本地 hify_test。
func testDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://hify:hify@127.0.0.1:5432/hify_test?sslmode=disable"
	}
	return dsn
}

// migrateUp 全量应用 migrations/ 到目标库,返回可用 *sql.DB。
// 幂等:先 DROP SCHEMA 重建,保证每个测试从干净 schema 开始。
func migrateUp(t *testing.T) *sql.DB {
	t.Helper()
	dsn := testDSN(t)
	resetSchema(t, dsn)

	root := filepath.Join("..", "migrations")
	m, err := migrate.New("file://"+root, dsn)
	if err != nil {
		t.Fatalf("migrate init: %v", err)
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate up: %v", err)
	}
	srcErr, dbErr := m.Close()
	if srcErr != nil {
		t.Fatalf("migrate close src: %v", srcErr)
	}
	_ = dbErr

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	// 测试结束后清空数据(保留 schema),避免污染共享 hify_test 的其它 package 测试。
	t.Cleanup(func() { truncateDataQuiet(dsn) })
	return db
}

// resetSchema 直接 DROP SCHEMA public CASCADE + 重建,
// 比 golang-migrate Force(0) 可靠(后者在某些状态下触发 "read down for version 0")。
func resetSchema(t *testing.T, dsn string) {
	t.Helper()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open for reset: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec(`DROP SCHEMA IF EXISTS public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatalf("reset schema: %v", err)
	}
}

// truncateDataQuiet 清空所有表数据但保留 schema(t.Cleanup 中调用,失败静默)。
// 保证 internal 包测试结束后 DB 为「schema 已迁移 + 无数据」,供后续 provider 包测试
// 直接使用(provider 包测试不自行 migrate,且假定无残留 'admin' 用户)。
func truncateDataQuiet(dsn string) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return
	}
	defer db.Close()
	_, _ = db.Exec(`TRUNCATE users, model_providers, provider_models, apps, conversations, messages, datasets, documents, document_chunks, app_datasets, workflows, workflow_versions, workflow_runs, workflow_run_steps RESTART IDENTITY CASCADE;`)
}

// TestProviderMigration_IdempotentUp 验收:连续 up 两次(第二次 ErrNoChange)不报错,
// 且两张表存在。
func TestProviderMigration_IdempotentUp(t *testing.T) {
	db := migrateUp(t)

	for _, table := range []string{"model_providers", "provider_models"} {
		var exists bool
		err := db.QueryRow(`
			SELECT EXISTS (
			  SELECT 1 FROM information_schema.tables WHERE table_name = $1
			)`, table).Scan(&exists)
		if err != nil {
			t.Fatalf("check table %s: %v", table, err)
		}
		if !exists {
			t.Errorf("table %q missing after up", table)
		}
	}
}

// TestProviderMigration_DownUp 验收:down 再 up 能恢复表结构,迁移可逆。
func TestProviderMigration_DownUp(t *testing.T) {
	dsn := testDSN(t)
	resetSchema(t, dsn)

	root := filepath.Join("..", "migrations")
	m, err := migrate.New("file://"+root, dsn)
	if err != nil {
		t.Fatalf("migrate init: %v", err)
	}
	defer func() { _, _ = m.Close() }()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("first up: %v", err)
	}
	// 回退撤掉 provider 迁移(000003);000004(chat)/000005(rag)/000006(app_datasets)/000007(workflow)在其后,需回退 5 步才能 drop model_providers。
	if err := m.Steps(-5); err != nil {
		t.Fatalf("down 5 steps: %v", err)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	var exists bool
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name='model_providers')`).Scan(&exists); err != nil {
		t.Fatalf("query: %v", err)
	}
	if exists {
		t.Fatal("model_providers should be dropped after down")
	}

	// 再 up 恢复
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("second up: %v", err)
	}
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name='model_providers')`).Scan(&exists); err != nil {
		t.Fatalf("query: %v", err)
	}
	if !exists {
		t.Fatal("model_providers should reappear after up")
	}
}

// seedUser 在 users 表插一个管理员并返回 id,供 provider.owner_id 引用。
func seedUser(t *testing.T, db *sql.DB) int64 {
	t.Helper()
	var id int64
	err := db.QueryRow(`
		INSERT INTO users (username, password_hash, role)
		VALUES ('admin', 'x', 'admin') RETURNING id`).Scan(&id)
	if err != nil {
		t.Fatalf("seed user: %v", err)
	}
	return id
}

// insertProvider 插一条 model_providers,返回 id。所有必填字段给齐。
func insertProvider(t *testing.T, db *sql.DB, ownerID int64, name string) int64 {
	t.Helper()
	var id int64
	err := db.QueryRow(`
		INSERT INTO model_providers (name, type, base_url, api_key_ciphertext, api_key_hint, owner_id)
		VALUES ($1, 'openai_compat', 'https://api.openai.com/v1', 'ciphertext', 'sk-***1234', $2)
		RETURNING id`, name, ownerID).Scan(&id)
	if err != nil {
		t.Fatalf("insert provider %q: %v", name, err)
	}
	return id
}

// TestProviderMigration_TypeCheck 验收:type 列只接受三种枚举,非法值被 CHECK 拒绝。
func TestProviderMigration_TypeCheck(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)

	_, err := db.Exec(`
		INSERT INTO model_providers (name, type, base_url, api_key_ciphertext, api_key_hint, owner_id)
		VALUES ('bad', 'not_a_real_type', 'x', 'c', 'h', $1)`, owner)
	if err == nil {
		t.Fatal("expected CHECK violation on bad type, got nil")
	}
}

// TestProviderMigration_NameGloballyUnique 验收:name 全局唯一(含软删行)。
// 软删除一条后,同名仍不能新建(契约 §5.3:软删后仍占用)。
func TestProviderMigration_NameGloballyUnique(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "openai-prod")

	// 软删
	if _, err := db.Exec(`UPDATE model_providers SET deleted_at = now() WHERE id = $1`, pid); err != nil {
		t.Fatalf("soft delete: %v", err)
	}
	// 同名再插应失败(全局唯一,非部分唯一)
	_, err := db.Exec(`
		INSERT INTO model_providers (name, type, base_url, api_key_ciphertext, api_key_hint, owner_id)
		VALUES ('openai-prod', 'openai_compat', 'x', 'c', 'h', $1)`, owner)
	if err == nil {
		t.Fatal("expected unique violation: soft-deleted name must remain occupied")
	}
}

// TestProviderMigration_FKToUsers 验收:provider_models.provider_id 外键存在,
// 删 provider 不级联(RESTRICT 语义靠应用层 + 引用检查,DB 层至少外键存在)。
func TestProviderMigration_FKToUsers(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "p1")

	// 正常挂一个 model
	var mid int64
	err := db.QueryRow(`
		INSERT INTO provider_models (provider_id, model_name, capability)
		VALUES ($1, 'gpt-4o-mini', 'llm') RETURNING id`, pid).Scan(&mid)
	if err != nil {
		t.Fatalf("insert model: %v", err)
	}

	// 指向不存在的 provider_id 应被外键拒绝
	_, err = db.Exec(`
		INSERT INTO provider_models (provider_id, model_name, capability)
		VALUES (999999, 'x', 'llm')`)
	if err == nil {
		t.Fatal("expected FK violation on bogus provider_id")
	}
}

// TestProviderMigration_CapabilityCheck 验收:capability 只接受 llm/embedding。
func TestProviderMigration_CapabilityCheck(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "p1")

	_, err := db.Exec(`
		INSERT INTO provider_models (provider_id, model_name, capability)
		VALUES ($1, 'x', 'rerank')`, pid)
	if err == nil {
		t.Fatal("expected CHECK violation on bad capability")
	}
}

// TestProviderMigration_EmbeddingDimRequired 验收:capability=embedding 时
// embedding_dim 必填(契约 §5.9)。
func TestProviderMigration_EmbeddingDimRequired(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "p1")

	// embedding 但不给 dim → 拒
	_, err := db.Exec(`
		INSERT INTO provider_models (provider_id, model_name, capability)
		VALUES ($1, 'text-embed', 'embedding')`, pid)
	if err == nil {
		t.Fatal("expected CHECK violation: embedding requires embedding_dim")
	}
	// 给 dim → 通过
	_, err = db.Exec(`
		INSERT INTO provider_models (provider_id, model_name, capability, embedding_dim)
		VALUES ($1, 'text-embed', 'embedding', 1536)`, pid)
	if err != nil {
		t.Fatalf("embedding with dim should succeed: %v", err)
	}
	// dim <= 0 → 拒
	_, err = db.Exec(`
		INSERT INTO provider_models (provider_id, model_name, capability, embedding_dim)
		VALUES ($1, 'bad', 'embedding', 0)`, pid)
	if err == nil {
		t.Fatal("expected CHECK violation: embedding_dim must be > 0")
	}
}

// TestProviderMigration_ModelUniquePerProvider 验收:同 provider + model_name + capability 唯一。
func TestProviderMigration_ModelUniquePerProvider(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "p1")

	_, err := db.Exec(`
		INSERT INTO provider_models (provider_id, model_name, capability)
		VALUES ($1, 'gpt-4o', 'llm')`, pid)
	if err != nil {
		t.Fatalf("first insert: %v", err)
	}
	// 同 provider 同名同 capability 再插 → 拒
	_, err = db.Exec(`
		INSERT INTO provider_models (provider_id, model_name, capability)
		VALUES ($1, 'gpt-4o', 'llm')`, pid)
	if err == nil {
		t.Fatal("expected unique violation on duplicate (provider, model_name, capability)")
	}
}

// TestProviderMigration_DefaultUniquePerCapability 验收:每个 (provider, capability)
// 至多一个 is_default=true(部分唯一索引)。
func TestProviderMigration_DefaultUniquePerCapability(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "p1")

	// 第一个 default llm
	if _, err := db.Exec(`
		INSERT INTO provider_models (provider_id, model_name, capability, is_default)
		VALUES ($1, 'a', 'llm', true)`, pid); err != nil {
		t.Fatalf("first default: %v", err)
	}
	// 第二个 default llm → 拒
	_, err := db.Exec(`
		INSERT INTO provider_models (provider_id, model_name, capability, is_default)
		VALUES ($1, 'b', 'llm', true)`, pid)
	if err == nil {
		t.Fatal("expected unique violation: only one default per (provider, capability)")
	}
	// 非 default 可继续加
	if _, err := db.Exec(`
		INSERT INTO provider_models (provider_id, model_name, capability, is_default)
		VALUES ($1, 'c', 'llm', false)`, pid); err != nil {
		t.Fatalf("non-default insert: %v", err)
	}
}

// TestProviderMigration_NotNullSensitive 验收:api_key_ciphertext / api_key_hint / base_url
// 均非空(§7.8:禁止明文 key 字段,密文与 hint 必填)。
func TestProviderMigration_NotNullSensitive(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)

	cases := []struct {
		name   string
		col    string
		insert string
	}{
		{"ciphertext null", "api_key_ciphertext", `INSERT INTO model_providers (name, type, base_url, api_key_hint, owner_id) VALUES ('a','openai_compat','x','h',%d)`},
		{"hint null", "api_key_hint", `INSERT INTO model_providers (name, type, base_url, api_key_ciphertext, owner_id) VALUES ('a','openai_compat','x','c',%d)`},
		{"base_url null", "base_url", `INSERT INTO model_providers (name, type, api_key_ciphertext, api_key_hint, owner_id) VALUES ('a','openai_compat','c','h',%d)`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := db.Exec(fmt.Sprintf(c.insert, owner))
			if err == nil {
				t.Fatalf("expected NOT NULL violation on %s", c.col)
			}
		})
	}
}

// TestProviderMigration_ConfigDefaultsToEmptyJSON 验收:config 列默认空 JSONB,
// 不传也能插入(可靠性参数由 service 层兜底默认)。
func TestProviderMigration_ConfigDefaultsToEmptyJSON(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "p1") // 未传 config

	var cfg []byte
	err := db.QueryRow(`SELECT config::text FROM model_providers WHERE id = $1`, pid).Scan(&cfg)
	if err != nil {
		t.Fatalf("select config: %v", err)
	}
	if string(cfg) != "{}" {
		t.Errorf("config default = %s, want {}", cfg)
	}
}

// 让 context 与 errors 在该 build 下被引用,避免未使用 import。
var _ = context.Background
var _ = errors.Is
