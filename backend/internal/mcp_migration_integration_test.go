//go:build integration

// Package internal 集成测试:验证 mcp 域两张表迁移(000008)。
//
// 运行:
//
//	DATABASE_URL=postgres://hify:hify@127.0.0.1:5432/hify_test?sslmode=disable \
//	go test ./internal/... -tags=integration -run TestMCPMigration -count=1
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

// insertMCPServer 插一条 mcp_server,返回 id。
func insertMCPServer(t *testing.T, db *sql.DB, ownerID int64, name, url string) int64 {
	t.Helper()
	var id int64
	err := db.QueryRow(`
		INSERT INTO mcp_servers (name, transport, url, owner_id) VALUES ($1, 'sse', $2, $3) RETURNING id`,
		name, url, ownerID).Scan(&id)
	if err != nil {
		t.Fatalf("insert mcp_server %q: %v", name, err)
	}
	return id
}

// TestMCPMigration_TablesExist 验收:up 后两张表存在。
func TestMCPMigration_TablesExist(t *testing.T) {
	db := migrateUp(t)
	for _, table := range []string{"mcp_servers", "mcp_tools"} {
		var exists bool
		err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = $1)`, table).Scan(&exists)
		if err != nil {
			t.Fatalf("check table %s: %v", table, err)
		}
		if !exists {
			t.Errorf("table %q missing after up", table)
		}
	}
}

// TestMCPMigration_DownUp 验收:回退 000008 再 up 能恢复。
func TestMCPMigration_DownUp(t *testing.T) {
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
	if err := m.Steps(-2); err != nil { // 回退 000009(agent)+000008(mcp)
		t.Fatalf("down 1 step: %v", err)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	var exists bool
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name='mcp_servers')`).Scan(&exists); err != nil {
		t.Fatalf("query: %v", err)
	}
	if exists {
		t.Fatal("mcp_servers should be dropped after down")
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("second up: %v", err)
	}
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name='mcp_servers')`).Scan(&exists); err != nil {
		t.Fatalf("query: %v", err)
	}
	if !exists {
		t.Fatal("mcp_servers should reappear after up")
	}
}

// TestMCPMigration_TransportCheck 验收:transport 只接受 sse/http。
func TestMCPMigration_TransportCheck(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	_, err := db.Exec(`INSERT INTO mcp_servers (name, transport, url, owner_id) VALUES ('bad', 'stdio', 'http://x', $1)`, owner)
	if err == nil {
		t.Fatal("expected CHECK violation on bad transport")
	}
}

// TestMCPMigration_NameUnique 验收:name 全局唯一。
func TestMCPMigration_NameUnique(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	insertMCPServer(t, db, owner, "order", "http://localhost:9001/sse")
	_, err := db.Exec(`INSERT INTO mcp_servers (name, transport, url, owner_id) VALUES ('order', 'sse', 'http://x', $1)`, owner)
	if err == nil {
		t.Fatal("expected unique violation on duplicate name")
	}
}

// TestMCPMigration_CascadeDeleteServer 验收:删 server 连带删 tools。
func TestMCPMigration_CascadeDeleteServer(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	sid := insertMCPServer(t, db, owner, "order", "http://localhost:9001/sse")
	if _, err := db.Exec(`INSERT INTO mcp_tools (server_id, name, description) VALUES ($1, 'query_order', '查订单')`, sid); err != nil {
		t.Fatalf("insert tool: %v", err)
	}
	if _, err := db.Exec(`DELETE FROM mcp_servers WHERE id = $1`, sid); err != nil {
		t.Fatalf("delete server: %v", err)
	}
	var n int64
	if err := db.QueryRow(`SELECT count(*) FROM mcp_tools WHERE server_id = $1`, sid).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 0 {
		t.Fatalf("tools should be cascade-deleted, got %d", n)
	}
}

// TestMCPMigration_ToolUniquePerServer 验收:(server_id, name) 唯一。
func TestMCPMigration_ToolUniquePerServer(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	sid := insertMCPServer(t, db, owner, "order", "http://localhost:9001/sse")
	if _, err := db.Exec(`INSERT INTO mcp_tools (server_id, name, description) VALUES ($1, 'query_order', '查订单')`, sid); err != nil {
		t.Fatalf("first insert: %v", err)
	}
	_, err := db.Exec(`INSERT INTO mcp_tools (server_id, name, description) VALUES ($1, 'query_order', '查订单')`, sid)
	if err == nil {
		t.Fatal("expected unique violation on duplicate (server_id, name)")
	}
}
