//go:build integration

// Package internal 集成测试:验证 datasets / documents / document_chunks 迁移(000005)
// 在真实 Postgres + pgvector 上的约束、索引、级联、变长 vector、幂等性。
//
// 运行:
//
//	DATABASE_URL=postgres://hify:hify@127.0.0.1:5432/hify_test?sslmode=disable \
//	go test ./internal/... -tags=integration -run TestRAGMigration -count=1
//
// 复用 provider_migration_integration_test.go 的 migrateUp/seedUser/insertProvider helper(同 package)。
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

// insertEmbeddingModel 在 provider_models 插一条 embedding model,返回 id。供 datasets.embedding_model_id 引用。
func insertEmbeddingModel(t *testing.T, db *sql.DB, providerID int64, name string, dim int) int64 {
	t.Helper()
	var id int64
	err := db.QueryRow(`
		INSERT INTO provider_models (provider_id, model_name, capability, embedding_dim)
		VALUES ($1, $2, 'embedding', $3) RETURNING id`, providerID, name, dim).Scan(&id)
	if err != nil {
		t.Fatalf("insert embedding provider_model %q: %v", name, err)
	}
	return id
}

// insertDataset 插一条 dataset,返回 id。embedding_dim 与 model 的 dim 对齐。
func insertDataset(t *testing.T, db *sql.DB, ownerID, modelID int64, name string, dim int) int64 {
	t.Helper()
	var id int64
	err := db.QueryRow(`
		INSERT INTO datasets (name, embedding_model_id, embedding_dim, owner_id)
		VALUES ($1, $2, $3, $4) RETURNING id`, name, modelID, dim, ownerID).Scan(&id)
	if err != nil {
		t.Fatalf("insert dataset %q: %v", name, err)
	}
	return id
}

func insertDocument(t *testing.T, db *sql.DB, datasetID int64, filename, storagePath string) int64 {
	t.Helper()
	var id int64
	err := db.QueryRow(`
		INSERT INTO documents (dataset_id, filename, size_bytes, storage_path)
		VALUES ($1, $2, 100, $3) RETURNING id`, datasetID, filename, storagePath).Scan(&id)
	if err != nil {
		t.Fatalf("insert document %q: %v", filename, err)
	}
	return id
}

// insertChunk 插一条 chunk,embedding 用 pgvector 字面量 '[...]'::vector。
func insertChunk(t *testing.T, db *sql.DB, docID, datasetID int64, idx int, vectorLit string) {
	t.Helper()
	_, err := db.Exec(`
		INSERT INTO document_chunks (document_id, dataset_id, content, chunk_index, embedding)
		VALUES ($1, $2, $3, $4, $5::vector)`, docID, datasetID, "c", idx, vectorLit)
	if err != nil {
		t.Fatalf("insert chunk: %v", err)
	}
}

// TestRAGMigration_TablesExist 验收:up 后三张表存在。
func TestRAGMigration_TablesExist(t *testing.T) {
	db := migrateUp(t)
	for _, table := range []string{"datasets", "documents", "document_chunks"} {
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

// TestRAGMigration_DownUp 验收:回退 000005 再 up 能恢复,迁移可逆。
func TestRAGMigration_DownUp(t *testing.T) {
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
	if err := m.Steps(-5); err != nil { // 回退 000009(agent)+000008(mcp)+000007(wf)+000006(app_datasets)+000005(rag),drop datasets
		t.Fatalf("down 3 steps: %v", err)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	var exists bool
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name='datasets')`).Scan(&exists); err != nil {
		t.Fatalf("query: %v", err)
	}
	if exists {
		t.Fatal("datasets should be dropped after down")
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("second up: %v", err)
	}
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name='datasets')`).Scan(&exists); err != nil {
		t.Fatalf("query: %v", err)
	}
	if !exists {
		t.Fatal("datasets should reappear after up")
	}
}

// TestRAGMigration_DimCheck 验收:datasets.embedding_dim 必须 > 0。
func TestRAGMigration_DimCheck(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "p1")
	mid := insertEmbeddingModel(t, db, pid, "emb-small", 1536)

	_, err := db.Exec(`INSERT INTO datasets (name, embedding_model_id, embedding_dim, owner_id) VALUES ('bad', $1, 0, $2)`, mid, owner)
	if err == nil {
		t.Fatal("expected CHECK violation on embedding_dim = 0")
	}
}

// TestRAGMigration_DocumentStatusCheck 验收:documents.status 只接受 pending/indexing/indexed/failed。
func TestRAGMigration_DocumentStatusCheck(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "p1")
	mid := insertEmbeddingModel(t, db, pid, "emb-small", 1536)
	did := insertDataset(t, db, owner, mid, "ds1", 1536)

	_, err := db.Exec(`INSERT INTO documents (dataset_id, filename, size_bytes, storage_path, status) VALUES ($1, 'f', 1, '/p', 'done')`, did)
	if err == nil {
		t.Fatal("expected CHECK violation on bad document status")
	}
}

// TestRAGMigration_FKDatasetsModel 验收:datasets.embedding_model_id 外键存在,bogus 值被拒。
func TestRAGMigration_FKDatasetsModel(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)

	_, err := db.Exec(`INSERT INTO datasets (name, embedding_model_id, embedding_dim, owner_id) VALUES ('bad', 999999, 1536, $1)`, owner)
	if err == nil {
		t.Fatal("expected FK violation on bogus embedding_model_id")
	}
}

// TestRAGMigration_FKDocumentsDataset 验收:documents.dataset_id 外键存在,bogus 值被拒。
func TestRAGMigration_FKDocumentsDataset(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)

	_, err := db.Exec(`INSERT INTO documents (dataset_id, filename, size_bytes, storage_path) VALUES (999999, 'f', 1, '/p')`)
	_ = owner
	if err == nil {
		t.Fatal("expected FK violation on bogus dataset_id")
	}
}

// TestRAGMigration_CascadeDeleteDataset 验收:删 dataset 连带删 documents + chunks。
func TestRAGMigration_CascadeDeleteDataset(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "p1")
	mid := insertEmbeddingModel(t, db, pid, "emb-small", 3)
	did := insertDataset(t, db, owner, mid, "ds1", 3)
	docID := insertDocument(t, db, did, "a.md", "/p/a")
	insertChunk(t, db, docID, did, 0, "[0.1,0.2,0.3]")
	insertChunk(t, db, docID, did, 1, "[0.4,0.5,0.6]")

	if _, err := db.Exec(`DELETE FROM datasets WHERE id = $1`, did); err != nil {
		t.Fatalf("delete dataset: %v", err)
	}
	for _, q := range []struct{ tbl, col string; id int64 }{
		{"documents", "dataset_id", did},
		{"document_chunks", "dataset_id", did},
	} {
		var n int64
		if err := db.QueryRow(`SELECT count(*) FROM `+q.tbl+` WHERE `+q.col+` = $1`, q.id).Scan(&n); err != nil {
			t.Fatalf("count %s: %v", q.tbl, err)
		}
		if n != 0 {
			t.Fatalf("%s should be cascade-deleted, got %d", q.tbl, n)
		}
	}
}

// TestRAGMigration_CascadeDeleteDocument 验收:删 document 连带删 chunks。
func TestRAGMigration_CascadeDeleteDocument(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "p1")
	mid := insertEmbeddingModel(t, db, pid, "emb-small", 3)
	did := insertDataset(t, db, owner, mid, "ds1", 3)
	docID := insertDocument(t, db, did, "a.md", "/p/a")
	insertChunk(t, db, docID, did, 0, "[0.1,0.2,0.3]")

	if _, err := db.Exec(`DELETE FROM documents WHERE id = $1`, docID); err != nil {
		t.Fatalf("delete document: %v", err)
	}
	var n int64
	if err := db.QueryRow(`SELECT count(*) FROM document_chunks WHERE document_id = $1`, docID).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 0 {
		t.Fatalf("chunks should be cascade-deleted, got %d", n)
	}
}

// TestRAGMigration_VariableDimVector 验收(决策 1 关键):变长 vector 列可混存不同维度向量。
// 同一 document_chunks 表里存 dim=3 与 dim=4 的 chunk(分属不同 dataset),都能成功。
// 这是「不上 ANN 索引、变长列」方案能否落地的硬验证。
func TestRAGMigration_VariableDimVector(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "p1")
	mid3 := insertEmbeddingModel(t, db, pid, "emb-3", 3)
	mid4 := insertEmbeddingModel(t, db, pid, "emb-4", 4)
	ds3 := insertDataset(t, db, owner, mid3, "ds3", 3)
	ds4 := insertDataset(t, db, owner, mid4, "ds4", 4)
	doc3 := insertDocument(t, db, ds3, "a.md", "/p/a")
	doc4 := insertDocument(t, db, ds4, "b.md", "/p/b")

	// 不同维度向量同表混存,均应成功。
	insertChunk(t, db, doc3, ds3, 0, "[0.1,0.2,0.3]")
	insertChunk(t, db, doc4, ds4, 0, "[0.1,0.2,0.3,0.4]")

	// 同维度内 <=> 余弦检索可用(子查询带 ORDER BY,外层 count)。
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM (SELECT 1 FROM document_chunks WHERE dataset_id = $1 ORDER BY embedding <=> '[0.1,0.2,0.3]'::vector LIMIT 5) sub`, ds3).Scan(&n); err != nil {
		t.Fatalf("cosine search within dim=3: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected 1 hit in ds3, got %d", n)
	}
}

// TestRAGMigration_Indexes 验收:关键索引存在(命名见迁移 000005)。
func TestRAGMigration_Indexes(t *testing.T) {
	db := migrateUp(t)
	want := []string{
		"idx_datasets_owner_created", "idx_datasets_created", "idx_datasets_embedding_model_id",
		"idx_documents_dataset_created", "idx_documents_status",
		"idx_chunks_dataset", "idx_chunks_document",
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
