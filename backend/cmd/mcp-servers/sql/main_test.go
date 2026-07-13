//go:build integration

// 集成测试:验证 sql-mcp-server 的只读 DB helper(list_tables / describe_table /
// read_table / readOnlyQuery)在真实 Postgres + pgvector 上的正确性与安全护栏。
//
// 运行(backend/ 目录):
//
//	DATABASE_URL=postgres://hify:hify@127.0.0.1:5432/hify_test?sslmode=disable \
//	go test ./cmd/mcp-servers/sql -tags=integration -count=1
//
// 测试自行 DROP SCHEMA + 全量 migrate,从干净 schema 开始;只做只读断言。
package main

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// testDSN 从环境变量读 DATABASE_URL;空则跳过(不默认,避免误连 dev 库)。
func testDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set; skipping sql-mcp-server integration test")
	}
	return dsn
}

// setupDB 重置 schema + 全量 migrate,返回干净库的 *sql.DB。
func setupDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := testDSN(t)
	resetSchema(t, dsn)

	// 本测试位于 backend/cmd/mcp-servers/sql/,migrations 在 backend/migrations。
	root := filepath.Join("..", "..", "..", "migrations")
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
	return db
}

// resetSchema DROP SCHEMA public CASCADE + 重建(与 internal 包测试同款)。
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

// TestListTables 验收:迁移后 public 模式含核心业务表。
func TestListTables(t *testing.T) {
	db := setupDB(t)
	tables, err := listTables(context.Background(), db)
	if err != nil {
		t.Fatalf("listTables: %v", err)
	}
	have := map[string]bool{}
	for _, ti := range tables {
		have[ti.Name] = true
	}
	for _, want := range []string{"users", "apps", "workflows", "mcp_servers", "mcp_tools", "document_chunks"} {
		if !have[want] {
			t.Errorf("expected table %q in list_tables result; got %v", want, tables)
		}
	}
}

// TestDescribeTable 验收:返回 users 表列定义;不存在表报错。
func TestDescribeTable(t *testing.T) {
	db := setupDB(t)
	cols, err := describeTable(context.Background(), db, "users")
	if err != nil {
		t.Fatalf("describeTable users: %v", err)
	}
	if len(cols) == 0 {
		t.Fatal("expected non-empty columns for users")
	}
	// users 表必有 id / username 列(见 000002 迁移)。
	names := map[string]bool{}
	for _, c := range cols {
		names[c.Name] = true
	}
	for _, want := range []string{"id", "username"} {
		if !names[want] {
			t.Errorf("expected column %q in users; got %v", want, cols)
		}
	}
	// 不存在的表应报错。
	if _, err := describeTable(context.Background(), db, "nope_xyz"); err == nil {
		t.Fatal("expected error describing missing table")
	}
}

// TestReadTable 验收:读 users 返回列与(空)行;不存在表报错。
func TestReadTable(t *testing.T) {
	db := setupDB(t)
	cols, rows, _, err := readTable(context.Background(), db, "users", 100)
	if err != nil {
		t.Fatalf("readTable users: %v", err)
	}
	if len(cols) == 0 {
		t.Fatal("expected non-empty columns for users")
	}
	// 干净库无数据,行数为 0 合理。
	if len(rows) != 0 {
		t.Errorf("expected 0 rows on clean users table, got %d", len(rows))
	}
	if _, _, _, err := readTable(context.Background(), db, "nope_xyz", 10); err == nil {
		t.Fatal("expected error reading missing table")
	}
}

// TestQueryReadOnly 验收:SELECT 正常返回;查询计划取列名与值(文本)。
func TestQueryReadOnly(t *testing.T) {
	db := setupDB(t)
	cols, rows, _, err := readOnlyQuery(context.Background(), db, "SELECT 1 AS one, 'x' AS s")
	if err != nil {
		t.Fatalf("query select: %v", err)
	}
	if len(cols) != 2 || cols[0] != "one" || cols[1] != "s" {
		t.Fatalf("unexpected columns: %v", cols)
	}
	if len(rows) != 1 || len(rows[0]) != 2 {
		t.Fatalf("unexpected rows shape: %v", rows)
	}
	if rows[0][0] != "1" || rows[0][1] != "x" {
		t.Fatalf("unexpected row values: %v", rows[0])
	}
}

// TestQueryRejectsWrites 验收:所有写/DDL 语句均被拒(isReadOnly 或 READ ONLY tx)。
func TestQueryRejectsWrites(t *testing.T) {
	db := setupDB(t)
	for _, q := range []string{
		"UPDATE users SET username='x'",
		"DELETE FROM users",
		"INSERT INTO users (username, password_hash, role) VALUES ('x', 'y', 'user')",
		"DROP TABLE users",
		"CREATE TABLE bad (id int)",
		"TRUNCATE users",
		// 即使首 token 是 WITH,内含写入也必须被 READ ONLY tx 拦截。
		"WITH ins AS (INSERT INTO users (username, password_hash, role) VALUES ('x','y','user') RETURNING 1) SELECT * FROM ins",
	} {
		if _, _, _, err := readOnlyQuery(context.Background(), db, q); err == nil {
			t.Errorf("expected error for write query: %q", q)
		}
	}
}

// TestIsReadOnly 验收:首 token 白名单 + 注释容忍。
func TestIsReadOnly(t *testing.T) {
	yes := []string{
		"SELECT 1",
		"  select 1  ",
		"WITH t AS (SELECT 1) SELECT * FROM t",
		"VALUES (1), (2)",
		"-- comment\nSELECT 1",
		"/* block */ SELECT 1",
	}
	for _, q := range yes {
		if !isReadOnly(q) {
			t.Errorf("expected isReadOnly=true for %q", q)
		}
	}
	no := []string{
		"UPDATE users SET x=1",
		"DELETE FROM t",
		"INSERT INTO t VALUES (1)",
		"DROP TABLE t",
		"CREATE TABLE t (id int)",
		"",
		"   ",
		"-- only comment",
	}
	for _, q := range no {
		if isReadOnly(q) {
			t.Errorf("expected isReadOnly=false for %q", q)
		}
	}
}
