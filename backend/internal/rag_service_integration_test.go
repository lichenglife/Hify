//go:build integration

// Package internal 集成测试:验证 rag.Service 端到端(dataset CRUD / 上传 / 分段 / embedding / 检索)。
// 用真实 Postgres + pgvector;EmbeddingModelResolver 与 llm.Provider 用 fake(不调真 LLM)。
//
// 运行:
//
//	DATABASE_URL=postgres://hify:hify@127.0.0.1:5432/hify_test?sslmode=disable \
//	go test ./internal/... -tags=integration -run TestRAGService -count=1
package internal

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/lichenglife/Hify/backend/internal/llm"
	"github.com/lichenglife/Hify/backend/internal/rag"
)

// testGormDB 打开一个指向测试库的 gorm 连接(迁移已由 migrateUp 应用)。
// 与 migrateUp 返回的 *sql.DB 独立;两者指向同一库。
func testGormDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := testDSN(t)
	gdb, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatalf("gorm open: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := gdb.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return gdb
}

// fakeEmbedProvider 实现 llm.Provider,Embedding 按内容产出确定性向量:
// 含 "退款" → [1,0,...],否则 → [0,1,0,...](dim>=2)。供检索排序验收。
type fakeEmbedProvider struct{ dim int }

func (f *fakeEmbedProvider) Chat(ctx context.Context, req llm.ChatReq) (llm.ChatResp, error) {
	return llm.ChatResp{}, nil
}
func (f *fakeEmbedProvider) StreamChat(ctx context.Context, req llm.ChatReq) (llm.StreamReader, error) {
	return nil, nil
}
func (f *fakeEmbedProvider) Embedding(ctx context.Context, req llm.EmbedReq) (llm.EmbedResp, error) {
	out := make([]llm.EmbedItem, len(req.Inputs))
	for i, in := range req.Inputs {
		v := make([]float32, f.dim)
		if strings.Contains(in, "退款") {
			v[0] = 1
		} else {
			v[1%f.dim] = 1
		}
		out[i] = llm.EmbedItem{Index: i, Embedding: v}
	}
	return llm.EmbedResp{Data: out}, nil
}
func (f *fakeEmbedProvider) Ping(ctx context.Context) error { return nil }

// fakeEmbedResolver 实现 rag.EmbeddingModelResolver。
type fakeEmbedResolver struct {
	prov     llm.Provider
	dim      int
	notEmbed bool // true → ResolveEmbeddingModel 返回 ErrResolveModelNotEmbedding
}

func (f *fakeEmbedResolver) ResolveEmbeddingModel(ctx context.Context, modelID int64) (llm.Provider, string, int, error) {
	if f.notEmbed {
		return nil, "", 0, llm.ErrResolveModelNotEmbedding
	}
	return f.prov, "fake-emb", f.dim, nil
}
func (f *fakeEmbedResolver) ModelName(ctx context.Context, modelID int64) (string, error) {
	return "fake-emb", nil
}

// newRAGSvc 构造一个接 fake resolver 的 rag.Service,上传目录用 t.TempDir()。
func newRAGSvc(t *testing.T, db *gorm.DB, dim int, notEmbed bool) *rag.Service {
	t.Helper()
	prov := &fakeEmbedProvider{dim: dim}
	res := &fakeEmbedResolver{prov: prov, dim: dim, notEmbed: notEmbed}
	return rag.NewService(db, res,
		rag.WithConfig(rag.Config{UploadDir: t.TempDir(), MaxSizeMB: 50}),
	)
}

// seedEmbeddingModel seed 一个 provider + embedding model,返回 model id(满足 datasets FK)。
func seedEmbeddingModel(t *testing.T, db *sql.DB, ownerID int64) int64 {
	t.Helper()
	pid := insertProvider(t, db, ownerID, "p1")
	return insertEmbeddingModel(t, db, pid, "fake-emb", 4)
}

// TestRAGService_CreateDataset 验收:创建 dataset,dim 从 resolver 取;非 embedding 模型被拒。
func TestRAGService_CreateDataset(t *testing.T) {
	sqlDB := migrateUp(t)
	db := testGormDB(t)
	owner := seedUser(t, sqlDB)
	mid := seedEmbeddingModel(t, sqlDB, owner)

	// 正常创建。
	svc := newRAGSvc(t, db, 4, false)
	d, err := svc.CreateDataset(context.Background(), owner, rag.CreateDatasetReq{
		Name: "kb1", EmbeddingModelID: mid,
	})
	if err != nil {
		t.Fatalf("create dataset: %v", err)
	}
	if d.EmbeddingDim != 4 {
		t.Errorf("dim: want 4 got %d", d.EmbeddingDim)
	}

	// 非 embedding 模型被拒。
	svcBad := newRAGSvc(t, db, 4, true)
	_, err = svcBad.CreateDataset(context.Background(), owner, rag.CreateDatasetReq{
		Name: "kb2", EmbeddingModelID: mid,
	})
	if err != llm.ErrResolveModelNotEmbedding {
		t.Fatalf("expected ErrResolveModelNotEmbedding, got %v", err)
	}
}

// TestRAGService_UploadAndIndex 验收:上传 MD → 分段 → embedding 入库 → status=indexed + chunk_count>0。
func TestRAGService_UploadAndIndex(t *testing.T) {
	sqlDB := migrateUp(t)
	db := testGormDB(t)
	owner := seedUser(t, sqlDB)
	mid := seedEmbeddingModel(t, sqlDB, owner)
	svc := newRAGSvc(t, db, 4, false)
	d, _ := svc.CreateDataset(context.Background(), owner, rag.CreateDatasetReq{
		Name: "kb1", EmbeddingModelID: mid,
	})

	text := strings.Repeat("退款流程说明。", 200) // >800 rune → 多 chunk
	doc, err := svc.UploadDocument(context.Background(), d.ID, owner, true,
		"intro.md", int64(len(text)), strings.NewReader(text))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if doc.Status != rag.DocStatusIndexed {
		t.Fatalf("status: want indexed got %s (err=%s)", doc.Status, doc.ErrorMsg)
	}
	if doc.ChunkCount == 0 {
		t.Fatal("chunk_count should be > 0")
	}

	// 文档列表能查到。
	docs, err := svc.ListDocuments(context.Background(), d.ID, owner, true)
	if err != nil {
		t.Fatalf("list docs: %v", err)
	}
	if len(docs) != 1 {
		t.Fatalf("expected 1 doc, got %d", len(docs))
	}
}

// TestRAGService_UploadUnsupportedType 验收:非 md/txt 被拒。
func TestRAGService_UploadUnsupportedType(t *testing.T) {
	sqlDB := migrateUp(t)
	db := testGormDB(t)
	owner := seedUser(t, sqlDB)
	mid := seedEmbeddingModel(t, sqlDB, owner)
	svc := newRAGSvc(t, db, 4, false)
	d, _ := svc.CreateDataset(context.Background(), owner, rag.CreateDatasetReq{
		Name: "kb1", EmbeddingModelID: mid,
	})
	_, err := svc.UploadDocument(context.Background(), d.ID, owner, true,
		"a.pdf", 10, strings.NewReader("x"))
	if err != rag.ErrUnsupportedFileType {
		t.Fatalf("expected ErrUnsupportedFileType, got %v", err)
	}
}

// TestRAGService_Retrieve 验收:检索按 dataset 过滤 + score 排序 + LIMIT k。
// 退款 chunk 排前(向量距离 0),非退款 chunk 排后(距离 1)。
func TestRAGService_Retrieve(t *testing.T) {
	sqlDB := migrateUp(t)
	db := testGormDB(t)
	owner := seedUser(t, sqlDB)
	mid := seedEmbeddingModel(t, sqlDB, owner)
	svc := newRAGSvc(t, db, 4, false)
	d, _ := svc.CreateDataset(context.Background(), owner, rag.CreateDatasetReq{
		Name: "kb1", EmbeddingModelID: mid,
	})

	// 上传含 "退款" 的文档。
	refundText := strings.Repeat("退款流程", 200)
	if _, err := svc.UploadDocument(context.Background(), d.ID, owner, true,
		"refund.md", int64(len(refundText)), strings.NewReader(refundText)); err != nil {
		t.Fatalf("upload refund: %v", err)
	}
	// 上传不含 "退款" 的文档。
	otherText := strings.Repeat("产品介绍", 200)
	if _, err := svc.UploadDocument(context.Background(), d.ID, owner, true,
		"intro.md", int64(len(otherText)), strings.NewReader(otherText)); err != nil {
		t.Fatalf("upload other: %v", err)
	}

	// 检索 "退款" → 退款 chunk 距离 0 排前。
	chunks, err := svc.Retrieve(context.Background(), []int64{d.ID}, "退款", 5)
	if err != nil {
		t.Fatalf("retrieve: %v", err)
	}
	if len(chunks) == 0 {
		t.Fatal("expected hits, got 0")
	}
	// 第一个命中必须含 "退款"(距离 0 < 距离 1)。
	if !strings.Contains(chunks[0].Content, "退款") {
		t.Errorf("top chunk should contain 退款, got: %q", chunks[0].Content)
	}
	// 所有命中均来自该 dataset。
	for _, c := range chunks {
		if c.DatasetID != d.ID {
			t.Errorf("chunk from wrong dataset: %d", c.DatasetID)
		}
	}
}

// TestRAGService_RetrieveEmptyDatasets 验收:空 dataset_ids → nil(nil error)。
func TestRAGService_RetrieveEmptyDatasets(t *testing.T) {
	migrateUp(t)
	db := testGormDB(t)
	svc := newRAGSvc(t, db, 4, false)
	chunks, err := svc.Retrieve(context.Background(), nil, "x", 5)
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
	if chunks != nil {
		t.Fatalf("expected nil chunks, got %v", chunks)
	}
}

// TestRAGService_RetrieveIsolatesByDataset 验收:检索只返回指定 dataset 的 chunk,不串库。
func TestRAGService_RetrieveIsolatesByDataset(t *testing.T) {
	sqlDB := migrateUp(t)
	db := testGormDB(t)
	owner := seedUser(t, sqlDB)
	mid := seedEmbeddingModel(t, sqlDB, owner)
	svc := newRAGSvc(t, db, 4, false)
	d1, _ := svc.CreateDataset(context.Background(), owner, rag.CreateDatasetReq{Name: "kb1", EmbeddingModelID: mid})
	d2, _ := svc.CreateDataset(context.Background(), owner, rag.CreateDatasetReq{Name: "kb2", EmbeddingModelID: mid})

	text := strings.Repeat("退款流程", 200)
	svc.UploadDocument(context.Background(), d1.ID, owner, true, "a.md", int64(len(text)), strings.NewReader(text))
	svc.UploadDocument(context.Background(), d2.ID, owner, true, "b.md", int64(len(text)), strings.NewReader(text))

	// 只查 d1 → 命中应只来自 d1。
	chunks, _ := svc.Retrieve(context.Background(), []int64{d1.ID}, "退款", 10)
	for _, c := range chunks {
		if c.DatasetID != d1.ID {
			t.Errorf("expected chunks only from d1, got dataset %d", c.DatasetID)
		}
	}
}

// TestRAGService_ModelInUse 验收:dataset 引用 model → ModelInUse=true(provider 删 model 兜底)。
func TestRAGService_ModelInUse(t *testing.T) {
	sqlDB := migrateUp(t)
	db := testGormDB(t)
	owner := seedUser(t, sqlDB)
	mid := seedEmbeddingModel(t, sqlDB, owner)
	svc := newRAGSvc(t, db, 4, false)
	svc.CreateDataset(context.Background(), owner, rag.CreateDatasetReq{Name: "kb1", EmbeddingModelID: mid})

	inUse, err := svc.ModelInUse(context.Background(), mid)
	if err != nil {
		t.Fatalf("ModelInUse: %v", err)
	}
	if !inUse {
		t.Error("expected model in use after creating dataset")
	}
	inUse2, _ := svc.ModelInUse(context.Background(), 999)
	if inUse2 {
		t.Error("model 999 should not be in use")
	}
}
