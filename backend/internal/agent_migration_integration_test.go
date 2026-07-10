//go:build integration

// Package internal 集成测试:验证 agent_configs 迁移(000009)。
//
// 运行:
//
//	DATABASE_URL=postgres://hify:hify@127.0.0.1:5432/hify_test?sslmode=disable \
//	go test ./internal/... -tags=integration -run TestAgentMigration -count=1
package internal

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
)

// TestAgentMigration_TablesExist 验收:up 后 agent_configs 表存在。
func TestAgentMigration_TablesExist(t *testing.T) {
	db := migrateUp(t)
	var exists bool
	err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = 'agent_configs')`).Scan(&exists)
	if err != nil {
		t.Fatalf("check table: %v", err)
	}
	if !exists {
		t.Fatal("agent_configs table missing after up")
	}
}

// TestAgentMigration_DownUp 验收:回退 000009 再 up 能恢复。
func TestAgentMigration_DownUp(t *testing.T) {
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
	if err := m.Steps(-1); err != nil {
		t.Fatalf("down 1 step: %v", err)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	var exists bool
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name='agent_configs')`).Scan(&exists); err != nil {
		t.Fatalf("query: %v", err)
	}
	if exists {
		t.Fatal("agent_configs should be dropped after down")
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("second up: %v", err)
	}
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name='agent_configs')`).Scan(&exists); err != nil {
		t.Fatalf("query: %v", err)
	}
	if !exists {
		t.Fatal("agent_configs should reappear after up")
	}
}

// TestAgentMigration_AppUnique 验收:app_id 唯一(一 app 一配置)。
func TestAgentMigration_AppUnique(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "p1")
	mid := insertProviderModel(t, db, pid, "gpt-4o-mini")
	aid := insertApp(t, db, owner, mid, "agent1")

	if _, err := db.Exec(`INSERT INTO agent_configs (app_id) VALUES ($1)`, aid); err != nil {
		t.Fatalf("first insert: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO agent_configs (app_id) VALUES ($1)`, aid); err == nil {
		t.Fatal("expected unique violation on duplicate app_id")
	}
}

// TestAgentMigration_MaxIterCheck 验收:max_iterations 1-20。
func TestAgentMigration_MaxIterCheck(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "p1")
	mid := insertProviderModel(t, db, pid, "gpt-4o-mini")
	aid := insertApp(t, db, owner, mid, "a1")

	if _, err := db.Exec(`INSERT INTO agent_configs (app_id, max_iterations) VALUES ($1, 0)`, aid); err == nil {
		t.Fatal("expected CHECK violation on max_iterations=0")
	}
	aid2 := insertApp(t, db, owner, mid, "a2")
	if _, err := db.Exec(`INSERT INTO agent_configs (app_id, max_iterations) VALUES ($1, 21)`, aid2); err == nil {
		t.Fatal("expected CHECK violation on max_iterations=21")
	}
}

// TestAgentMigration_CascadeDeleteApp 验收:删 app 连带删 agent_config。
func TestAgentMigration_CascadeDeleteApp(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "p1")
	mid := insertProviderModel(t, db, pid, "gpt-4o-mini")
	aid := insertApp(t, db, owner, mid, "a1")

	if _, err := db.Exec(`INSERT INTO agent_configs (app_id) VALUES ($1)`, aid); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if _, err := db.Exec(`DELETE FROM apps WHERE id = $1`, aid); err != nil {
		t.Fatalf("delete app: %v", err)
	}
	var n int64
	if err := db.QueryRow(`SELECT count(*) FROM agent_configs WHERE app_id = $1`, aid).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 0 {
		t.Fatalf("agent_config should be cascade-deleted, got %d", n)
	}
}
