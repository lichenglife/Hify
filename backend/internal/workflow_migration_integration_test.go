//go:build integration

// Package internal 集成测试:验证 workflow 域四张表迁移(000007)。
//
// 运行:
//
//	DATABASE_URL=postgres://hify:hify@127.0.0.1:5432/hify_test?sslmode=disable \
//	go test ./internal/... -tags=integration -run TestWorkflowMigration -count=1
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

// insertWorkflow 插一条 workflow,返回 id。需先有 app + user。
func insertWorkflow(t *testing.T, db *sql.DB, appID, ownerID int64, name string) int64 {
	t.Helper()
	var id int64
	err := db.QueryRow(`
		INSERT INTO workflows (app_id, name, owner_id) VALUES ($1, $2, $3) RETURNING id`,
		appID, name, ownerID).Scan(&id)
	if err != nil {
		t.Fatalf("insert workflow %q: %v", name, err)
	}
	return id
}

// insertWorkflowVersion 插一条版本,返回 id。
func insertWorkflowVersion(t *testing.T, db *sql.DB, wfID, createdBy int64, version int, status, dsl string) int64 {
	t.Helper()
	var id int64
	err := db.QueryRow(`
		INSERT INTO workflow_versions (workflow_id, version, status, dsl, created_by)
		VALUES ($1, $2, $3, $4::jsonb, $5) RETURNING id`,
		wfID, version, status, dsl, createdBy).Scan(&id)
	if err != nil {
		t.Fatalf("insert workflow_version: %v", err)
	}
	return id
}

// TestWorkflowMigration_TablesExist 验收:up 后四张表存在。
func TestWorkflowMigration_TablesExist(t *testing.T) {
	db := migrateUp(t)
	for _, table := range []string{"workflows", "workflow_versions", "workflow_runs", "workflow_run_steps"} {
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

// TestWorkflowMigration_DownUp 验收:回退 000007 再 up 能恢复。
func TestWorkflowMigration_DownUp(t *testing.T) {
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
	if err := m.Steps(-3); err != nil { // 回退 000009(agent)+000008(mcp)+000007(wf),drop workflows
		t.Fatalf("down 2 steps: %v", err)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	var exists bool
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name='workflows')`).Scan(&exists); err != nil {
		t.Fatalf("query: %v", err)
	}
	if exists {
		t.Fatal("workflows should be dropped after down")
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("second up: %v", err)
	}
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name='workflows')`).Scan(&exists); err != nil {
		t.Fatalf("query: %v", err)
	}
	if !exists {
		t.Fatal("workflows should reappear after up")
	}
}

// TestWorkflowMigration_VersionStatusCheck 验收:workflow_versions.status 只接受 draft/active/archived。
func TestWorkflowMigration_VersionStatusCheck(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "p1")
	mid := insertProviderModel(t, db, pid, "gpt-4o-mini")
	aid := insertApp(t, db, owner, mid, "a1")
	wid := insertWorkflow(t, db, aid, owner, "wf1")

	_, err := db.Exec(`INSERT INTO workflow_versions (workflow_id, version, status, created_by) VALUES ($1, 1, 'published', $2)`, wid, owner)
	if err == nil {
		t.Fatal("expected CHECK violation on bad version status")
	}
}

// TestWorkflowMigration_StepNodeTypeCheck 验收:workflow_run_steps.node_type 只接受 8 种。
func TestWorkflowMigration_StepNodeTypeCheck(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "p1")
	mid := insertProviderModel(t, db, pid, "gpt-4o-mini")
	aid := insertApp(t, db, owner, mid, "a1")
	wid := insertWorkflow(t, db, aid, owner, "wf1")

	_, err := db.Exec(`INSERT INTO workflow_runs (id, workflow_id, version) VALUES (gen_random_uuid(), $1, 1)`, wid)
	if err != nil {
		t.Fatalf("insert run: %v", err)
	}
	// bad node_type
	_, err = db.Exec(`INSERT INTO workflow_run_steps (run_id, node_id, node_type, step_index)
		SELECT id, 'n1', 'bad_type', 0 FROM workflow_runs WHERE workflow_id=$1`, wid)
	if err == nil {
		t.Fatal("expected CHECK violation on bad node_type")
	}
}

// TestWorkflowMigration_FKWorkflowsApp 验收:workflows.app_id FK,bogus 被拒。
func TestWorkflowMigration_FKWorkflowsApp(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	_, err := db.Exec(`INSERT INTO workflows (app_id, name, owner_id) VALUES (999999, 'x', $1)`, owner)
	if err == nil {
		t.Fatal("expected FK violation on bogus app_id")
	}
}

// TestWorkflowMigration_CascadeDeleteWorkflow 验收:删 workflow 连带删 versions + runs + steps。
func TestWorkflowMigration_CascadeDeleteWorkflow(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "p1")
	mid := insertProviderModel(t, db, pid, "gpt-4o-mini")
	aid := insertApp(t, db, owner, mid, "a1")
	wid := insertWorkflow(t, db, aid, owner, "wf1")
	insertWorkflowVersion(t, db, wid, owner, 1, "draft", `{"nodes":[],"edges":[]}`)

	// 建 run + step
	var runID string
	err := db.QueryRow(`INSERT INTO workflow_runs (id, workflow_id, version) VALUES (gen_random_uuid(), $1, 1) RETURNING id`, wid).Scan(&runID)
	if err != nil {
		t.Fatalf("insert run: %v", err)
	}
	_, err = db.Exec(`INSERT INTO workflow_run_steps (run_id, node_id, node_type, step_index) VALUES ($1, 'start', 'start', 0)`, runID)
	if err != nil {
		t.Fatalf("insert step: %v", err)
	}

	if _, err := db.Exec(`DELETE FROM workflows WHERE id = $1`, wid); err != nil {
		t.Fatalf("delete workflow: %v", err)
	}
	for _, q := range []string{
		`SELECT count(*) FROM workflow_versions WHERE workflow_id = $1`,
		`SELECT count(*) FROM workflow_runs WHERE workflow_id = $1`,
	} {
		var n int64
		if err := db.QueryRow(q, wid).Scan(&n); err != nil {
			t.Fatalf("count: %v", err)
		}
		if n != 0 {
			t.Fatalf("should be cascade-deleted, got %d", n)
		}
	}
	// steps 经 runs CASCADE 删
	var ns int64
	if err := db.QueryRow(`SELECT count(*) FROM workflow_run_steps WHERE run_id = $1`, runID).Scan(&ns); err != nil {
		t.Fatalf("count steps: %v", err)
	}
	if ns != 0 {
		t.Fatalf("steps should be cascade-deleted via runs, got %d", ns)
	}
}

// TestWorkflowMigration_VersionUnique 验收:(workflow_id, version) 唯一。
func TestWorkflowMigration_VersionUnique(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "p1")
	mid := insertProviderModel(t, db, pid, "gpt-4o-mini")
	aid := insertApp(t, db, owner, mid, "a1")
	wid := insertWorkflow(t, db, aid, owner, "wf1")
	insertWorkflowVersion(t, db, wid, owner, 1, "draft", `{}`)
	_, err := db.Exec(`INSERT INTO workflow_versions (workflow_id, version, status, created_by) VALUES ($1, 1, 'draft', $2)`, wid, owner)
	if err == nil {
		t.Fatal("expected unique violation on duplicate (workflow_id, version)")
	}
}

// TestWorkflowMigration_Indexes 验收:关键索引存在。
func TestWorkflowMigration_Indexes(t *testing.T) {
	db := migrateUp(t)
	want := []string{
		"idx_workflows_owner_created", "idx_workflows_created", "idx_workflows_app_id",
		"idx_wf_versions_workflow", "idx_wf_versions_status",
		"idx_wf_runs_workflow_started", "idx_wf_runs_status",
		"idx_wf_steps_run_index",
	}
	for _, name := range want {
		var exists bool
		err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE indexname = $1)`, name).Scan(&exists)
		if err != nil {
			t.Fatalf("check index %s: %v", name, err)
		}
		if !exists {
			t.Errorf("index %q missing", name)
		}
	}
}
