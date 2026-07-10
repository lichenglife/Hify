//go:build integration

// Package internal 集成测试:验证 app_datasets 迁移(000006)+ 绑定关系。
//
// 运行:
//
//	DATABASE_URL=postgres://hify:hify@127.0.0.1:5432/hify_test?sslmode=disable \
//	go test ./internal/... -tags=integration -run TestAppDatasetsMigration -count=1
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

// TestAppDatasetsMigration_TablesExist 验收:up 后 app_datasets 表存在。
func TestAppDatasetsMigration_TablesExist(t *testing.T) {
	db := migrateUp(t)
	var exists bool
	err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = 'app_datasets')`).Scan(&exists)
	if err != nil {
		t.Fatalf("check table: %v", err)
	}
	if !exists {
		t.Fatal("app_datasets table missing after up")
	}
}

// TestAppDatasetsMigration_DownUp 验收:回退 000006 再 up 能恢复。
func TestAppDatasetsMigration_DownUp(t *testing.T) {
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
	if err := m.Steps(-4); err != nil { // 回退 000009(agent)+000008(mcp)+000007(wf)+000006(app_datasets),drop app_datasets
		t.Fatalf("down 4 steps: %v", err)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	var exists bool
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name='app_datasets')`).Scan(&exists); err != nil {
		t.Fatalf("query: %v", err)
	}
	if exists {
		t.Fatal("app_datasets should be dropped after down")
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("second up: %v", err)
	}
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name='app_datasets')`).Scan(&exists); err != nil {
		t.Fatalf("query: %v", err)
	}
	if !exists {
		t.Fatal("app_datasets should reappear after up")
	}
}

// TestAppDatasetsMigration_FKs 验收:双 FK(app_id / dataset_id)bogus 值被拒。
func TestAppDatasetsMigration_FKs(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "p1")
	mid := insertEmbeddingModel(t, db, pid, "emb", 4)
	aid := insertApp(t, db, owner, mid, "a1")
	did := insertDataset(t, db, owner, mid, "d1", 4)

	// bogus app_id
	if _, err := db.Exec(`INSERT INTO app_datasets (app_id, dataset_id) VALUES (999999, $1)`, did); err == nil {
		t.Fatal("expected FK violation on bogus app_id")
	}
	// bogus dataset_id
	if _, err := db.Exec(`INSERT INTO app_datasets (app_id, dataset_id) VALUES ($1, 999999)`, aid); err == nil {
		t.Fatal("expected FK violation on bogus dataset_id")
	}
}

// TestAppDatasetsMigration_CascadeDeleteDataset 验收:删 dataset 连带删 app_datasets 绑定。
func TestAppDatasetsMigration_CascadeDeleteDataset(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "p1")
	mid := insertEmbeddingModel(t, db, pid, "emb", 4)
	aid := insertApp(t, db, owner, mid, "a1")
	did := insertDataset(t, db, owner, mid, "d1", 4)

	if _, err := db.Exec(`INSERT INTO app_datasets (app_id, dataset_id) VALUES ($1, $2)`, aid, did); err != nil {
		t.Fatalf("insert binding: %v", err)
	}
	if _, err := db.Exec(`DELETE FROM datasets WHERE id = $1`, did); err != nil {
		t.Fatalf("delete dataset: %v", err)
	}
	var n int64
	if err := db.QueryRow(`SELECT count(*) FROM app_datasets WHERE dataset_id = $1`, did).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 0 {
		t.Fatalf("app_datasets binding should be cascade-deleted, got %d", n)
	}
}

// TestAppDatasetsMigration_CompositePK 验收:复合主键防重复绑定。
func TestAppDatasetsMigration_CompositePK(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "p1")
	mid := insertEmbeddingModel(t, db, pid, "emb", 4)
	aid := insertApp(t, db, owner, mid, "a1")
	did := insertDataset(t, db, owner, mid, "d1", 4)

	if _, err := db.Exec(`INSERT INTO app_datasets (app_id, dataset_id) VALUES ($1, $2)`, aid, did); err != nil {
		t.Fatalf("first insert: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO app_datasets (app_id, dataset_id) VALUES ($1, $2)`, aid, did); err == nil {
		t.Fatal("expected duplicate PK violation on re-insert same (app_id, dataset_id)")
	}
}
