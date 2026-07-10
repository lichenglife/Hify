package rag

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pgvector/pgvector-go"
	"gorm.io/gorm"

	"github.com/lichenglife/Hify/backend/internal/llm"
)

// EmbeddingModelResolver 把 dataset.embedding_model_id 解析为:
//   - ResolveEmbeddingModel: 已装饰 llm.Provider + model name + dim(校验 embedding 能力 + enabled)
//   - ModelName: model_name 字符串(轻量,展示用,不建 client)
//
// 由 rag 声明,provider.Service 实现,app.go 注入。rag 不 import provider(架构矩阵 ⚠️ 经接口)。
type EmbeddingModelResolver interface {
	ResolveEmbeddingModel(ctx context.Context, modelID int64) (llm.Provider, string, int, error)
	ModelName(ctx context.Context, modelID int64) (string, error)
}

// Config 持有 rag 域运行时配置(上传目录 + 大小限制)。
type Config struct {
	UploadDir string // 上传根目录(容器内/进程内路径,如 data/uploads)
	MaxSizeMB int    // 单文件上限(MB),默认 50
	ParserURL string // Python parser 微服务地址(空则不支持 PDF/Word;md/txt 仍可上传)
}

// Service 是 rag 域核心编排:知识库管理 / 文件上传 / 分段 / embedding / 检索。
type Service struct {
	repo        *repo
	resolver    EmbeddingModelResolver
	cfg         Config
	parser      *ParserClient // nil 时 PDF/Word 上传标 failed
	logger      *slog.Logger
}

// Option 是 NewService 的可选项。
type Option func(*Service)

// WithLogger 注入结构化日志器。
func WithLogger(l *slog.Logger) Option { return func(s *Service) { s.logger = l } }

// WithConfig 注入运行时配置(上传目录 + 大小限制 + parser url)。
func WithConfig(cfg Config) Option {
	return func(s *Service) {
		s.cfg = cfg
		if cfg.ParserURL != "" {
			s.parser = NewParserClient(cfg.ParserURL)
		}
	}
}

// NewService 装配 rag 域 service。db 必填;resolver 由 app.go 注入 provider.Service。
func NewService(db *gorm.DB, resolver EmbeddingModelResolver, opts ...Option) *Service {
	s := &Service{
		repo:     newRepo(db),
		resolver: resolver,
		cfg:      Config{UploadDir: "data/uploads", MaxSizeMB: 50},
	}
	for _, o := range opts {
		o(s)
	}
	if s.logger == nil {
		s.logger = slog.Default()
	}
	return s
}

// ── 知识库管理 ──────────────────────────────────────────────────

// CreateDataset 创建知识库。embedding_dim 由 resolver 从 provider_models 取(前端不传);
// resolver 同时校验 model 的 capability=embedding + enabled(§3.5 硬约束)。
func (s *Service) CreateDataset(ctx context.Context, ownerID int64, req CreateDatasetReq) (*Dataset, error) {
	if s.resolver == nil {
		return nil, llm.ErrResolveModelNotFound
	}
	_, _, dim, err := s.resolver.ResolveEmbeddingModel(ctx, req.EmbeddingModelID)
	if err != nil {
		return nil, err
	}
	d := &Dataset{
		Name:             req.Name,
		Description:      req.Description,
		EmbeddingModelID: req.EmbeddingModelID,
		EmbeddingDim:     dim,
		OwnerID:          ownerID,
	}
	if err := s.repo.CreateDataset(ctx, d); err != nil {
		return nil, err
	}
	return d, nil
}

// GetDataset 详情 + 文档计数 + model_name(展示用)。MVP-RAG-001:所有人可读。
func (s *Service) GetDataset(ctx context.Context, id, userID int64, isAdmin bool) (DatasetResp, error) {
	d, err := s.repo.GetDatasetByID(ctx, id)
	if err != nil {
		return DatasetResp{}, err
	}
	// 所有人可读,不校验 owner(仅写操作校验)
	modelName := ""
	if s.resolver != nil {
		if name, err := s.resolver.ModelName(ctx, d.EmbeddingModelID); err == nil {
			modelName = name
		}
	}
	docCount, _ := s.repo.CountDocumentsByDataset(ctx, id)
	return toDatasetResp(d, modelName, docCount), nil
}

// ListDatasets 列表(MVP-RAG-001:所有人可读),含 model_name + 文档计数。
func (s *Service) ListDatasets(ctx context.Context) ([]DatasetResp, error) {
	ds, err := s.repo.ListDatasets(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]DatasetResp, 0, len(ds))
	for i := range ds {
		modelName := ""
		if s.resolver != nil {
			if name, err := s.resolver.ModelName(ctx, ds[i].EmbeddingModelID); err == nil {
				modelName = name
			}
		}
		docCount, _ := s.repo.CountDocumentsByDataset(ctx, ds[i].ID)
		out = append(out, toDatasetResp(&ds[i], modelName, docCount))
	}
	return out, nil
}

// UpdateDataset 更新 dataset(name/description)。仅 owner 或 admin。
// embedding_model_id/embedding_dim 不可改(§3.5 硬约束,service 不接收)。
func (s *Service) UpdateDataset(ctx context.Context, id, userID int64, isAdmin bool, req UpdateDatasetReq) (*Dataset, error) {
	d, err := s.repo.GetDatasetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !isAdmin && d.OwnerID != userID {
		return nil, ErrForbidden
	}
	fields := map[string]any{}
	if req.Name != nil {
		fields["name"] = *req.Name
	}
	if req.Description != nil {
		fields["description"] = *req.Description
	}
	if len(fields) == 0 {
		return d, nil
	}
	if err := s.repo.UpdateDataset(ctx, id, fields); err != nil {
		return nil, err
	}
	return s.repo.GetDatasetByID(ctx, id)
}

// ResolveModelName 返回 embedding model 的展示名(供 handler 补响应字段)。
func (s *Service) ResolveModelName(ctx context.Context, modelID int64) (string, error) {
	if s.resolver == nil {
		return "", nil
	}
	return s.resolver.ModelName(ctx, modelID)
}

// CountDocuments 返回 dataset 下文档数(供 handler 补响应字段)。
func (s *Service) CountDocuments(ctx context.Context, datasetID int64) (int, error) {
	return s.repo.CountDocumentsByDataset(ctx, datasetID)
}

// DeleteDataset 软删除。仅 owner 或 admin。
func (s *Service) DeleteDataset(ctx context.Context, id, userID int64, isAdmin bool) error {
	d, err := s.repo.GetDatasetByID(ctx, id)
	if err != nil {
		return err
	}
	if !isAdmin && d.OwnerID != userID {
		return ErrForbidden
	}
	return s.repo.DeleteDataset(ctx, id)
}

// ── 文档上传 + embedding 入库 ──────────────────────────────────

// allowedExts 允许上传的扩展名(MVP-RAG-002 扩充:md/txt 本地解析;pdf/docx/pptx/html 走 parser)。
var allowedExts = map[string]bool{
	".md": true, ".txt": true,
	".pdf": true, ".docx": true, ".pptx": true, ".html": true, ".htm": true,
}

// localParseExts 本地直读(纯文本,不需 parser)。
var localParseExts = map[string]bool{".md": true, ".txt": true}

// UploadDocument 处理一次上传:校验 → 落盘 → 分段 → 批量 embedding → 入库 → 状态流转。
// 阶段0 同步处理(契约 §7);任一环节失败 → status=failed + error_msg,不抛半成品 chunks。
// filename 已由 handler 取 multipart.Filename;size 为读取后字节数;reader 为文件内容。
func (s *Service) UploadDocument(ctx context.Context, datasetID, userID int64, isAdmin bool, filename string, size int64, reader io.Reader) (*Document, error) {
	d, err := s.repo.GetDatasetByID(ctx, datasetID)
	if err != nil {
		return nil, err
	}
	if !isAdmin && d.OwnerID != userID {
		return nil, ErrForbidden
	}
	ext := strings.ToLower(filepath.Ext(filename))
	if !allowedExts[ext] {
		return nil, ErrUnsupportedFileType
	}
	if s.cfg.MaxSizeMB > 0 && size > int64(s.cfg.MaxSizeMB)*1024*1024 {
		return nil, ErrFileTooLarge
	}

	// 先建 document(pending)拿 docID,再落盘到 <datasetID>/<docID>/<filename>。
	doc := &Document{
		DatasetID:   datasetID,
		Filename:    filepath.Base(filename), // 防 path traversal
		SizeBytes:   size,
		Status:      DocStatusIndexing,
		StoragePath: "", // 落盘后回填
	}
	if err := s.repo.CreateDocument(ctx, doc); err != nil {
		return nil, err
	}

	// 落盘。
	relPath := filepath.Join(fmt.Sprintf("%d", datasetID), fmt.Sprintf("%d", doc.ID), doc.Filename)
	absPath := filepath.Join(s.cfg.UploadDir, relPath)
	if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		_ = s.repo.UpdateDocumentStatus(ctx, doc.ID, DocStatusFailed, "mkdir: "+err.Error())
		return nil, err
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		_ = s.repo.UpdateDocumentStatus(ctx, doc.ID, DocStatusFailed, "read: "+err.Error())
		return nil, err
	}
	if err := os.WriteFile(absPath, data, 0o644); err != nil {
		_ = s.repo.UpdateDocumentStatus(ctx, doc.ID, DocStatusFailed, "write: "+err.Error())
		return nil, err
	}
	doc.StoragePath = relPath
	if err := s.repo.db.WithContext(ctx).Model(&Document{}).Where("id = ?", doc.ID).
		Update("storage_path", relPath).Error; err != nil {
		s.logger.Warn("update storage_path failed", "doc", doc.ID, "err", err)
	}

	// 解析文本:md/txt 本地直读;pdf/docx/pptx/html 走 parser 微服务(MVP-RAG-002)。
	text, perr := s.parseFile(ctx, ext, doc.Filename, data)
	if perr != nil {
		s.logger.Warn("parse document failed", "doc", doc.ID, "ext", ext, "err", perr)
		_ = s.repo.UpdateDocumentStatus(ctx, doc.ID, DocStatusFailed, "parse: "+perr.Error())
		doc.Status = DocStatusFailed
		doc.ErrorMsg = "parse: " + perr.Error()
		return doc, nil
	}

	// 处理(分段 + embedding + 入库)。失败 → status=failed。
	chunkCount, err := s.indexDocument(ctx, d, doc, text)
	if err != nil {
		s.logger.Warn("index document failed", "doc", doc.ID, "err", err)
		_ = s.repo.UpdateDocumentStatus(ctx, doc.ID, DocStatusFailed, err.Error())
		doc.Status = DocStatusFailed
		doc.ErrorMsg = err.Error()
		return doc, nil // 返回 doc(含 failed 状态),不抛错让 handler 返回 201(契约:失败为 failed 状态)
	}
	doc.Status = DocStatusIndexed
	doc.ChunkCount = chunkCount
	return doc, nil
}

// indexDocument 分段 → 批量 embedding → 入库 chunks → 更新 chunk_count。返回 chunk 数。
// parseFile 按扩展名解析文件为纯文本(MVP-RAG-002)。
// md/txt 本地直读(decode);pdf/docx/pptx/html 走 parser 微服务(经 ParserClient)。
// parser 未配置或不可达 -> error(调用方标 document failed)。
func (s *Service) parseFile(ctx context.Context, ext, filename string, data []byte) (string, error) {
	if localParseExts[ext] {
		return string(data), nil
	}
	// 需 parser 的格式。
	if s.parser == nil {
		return "", fmt.Errorf("parser not configured (cannot parse %s)", ext)
	}
	return s.parser.Parse(ctx, filename, data)
}

func (s *Service) indexDocument(ctx context.Context, d *Dataset, doc *Document, text string) (int, error) {
	chunks := Split(text, defaultChunkSize, defaultOverlap)
	if len(chunks) == 0 {
		return 0, fmt.Errorf("empty document, no chunks")
	}
	if s.resolver == nil {
		return 0, llm.ErrResolveModelNotFound
	}
	prov, modelName, dim, err := s.resolver.ResolveEmbeddingModel(ctx, d.EmbeddingModelID)
	if err != nil {
		return 0, err
	}
	vectors, err := embedBatch(ctx, prov, modelName, chunks, dim)
	if err != nil {
		return 0, err
	}
	rows := make([]DocumentChunk, len(chunks))
	for i, c := range chunks {
		rows[i] = DocumentChunk{
			DocumentID: doc.ID,
			DatasetID:  d.ID,
			Content:    c,
			ChunkIndex: i,
			Embedding:  pgvector.NewVector(vectors[i]),
			Metadata:   map[string]any{},
		}
	}
	if err := s.repo.CreateChunks(ctx, rows); err != nil {
		return 0, err
	}
	if err := s.repo.UpdateDocumentChunkCount(ctx, doc.ID, len(rows)); err != nil {
		return 0, err
	}
	return len(rows), nil
}

// embedBatch 批量向量化,分批(每批 64)避免单次 API 过大;校验每条 dim 与 expectDim 一致。
// 返回顺序与 inputs 对齐。
const embedBatchSize = 64

func embedBatch(ctx context.Context, prov llm.Provider, modelName string, inputs []string, expectDim int) ([][]float32, error) {
	out := make([][]float32, len(inputs))
	for i := 0; i < len(inputs); i += embedBatchSize {
		end := i + embedBatchSize
		if end > len(inputs) {
			end = len(inputs)
		}
		resp, err := prov.Embedding(ctx, llm.EmbedReq{Model: modelName, Inputs: inputs[i:end]})
		if err != nil {
			return nil, err
		}
		// 按 Index 对齐(防御:某些实现可能乱序返回)。
		for _, item := range resp.Data {
			if item.Index < 0 || item.Index >= end-i {
				return nil, fmt.Errorf("embedding index out of range: %d", item.Index)
			}
			if len(item.Embedding) != expectDim {
				return nil, fmt.Errorf("embedding dim mismatch: got %d want %d", len(item.Embedding), expectDim)
			}
			out[i+item.Index] = item.Embedding
		}
	}
	// 校验无缺失。
	for i, v := range out {
		if v == nil {
			return nil, fmt.Errorf("missing embedding for chunk %d", i)
		}
	}
	return out, nil
}

// ListDocuments 列 dataset 下文档。仅 owner 或 admin。
func (s *Service) ListDocuments(ctx context.Context, datasetID, userID int64, isAdmin bool) ([]Document, error) {
	d, err := s.repo.GetDatasetByID(ctx, datasetID)
	if err != nil {
		return nil, err
	}
	if !isAdmin && d.OwnerID != userID {
		return nil, ErrForbidden
	}
	return s.repo.ListDocumentsByDataset(ctx, datasetID)
}

// DeleteDocument 删文档(owner/admin)+ 关联 chunks(CASCADE)+ 本地文件。
func (s *Service) DeleteDocument(ctx context.Context, datasetID, docID, userID int64, isAdmin bool) error {
	d, err := s.repo.GetDatasetByID(ctx, datasetID)
	if err != nil {
		return err
	}
	if !isAdmin && d.OwnerID != userID {
		return ErrForbidden
	}
	doc, err := s.repo.GetDocumentByID(ctx, docID)
	if err != nil {
		return err
	}
	if doc.DatasetID != datasetID {
		return ErrDocumentNotFound
	}
	// 先删文件(失败不阻塞 DB 删除,记日志)。
	if doc.StoragePath != "" {
		abs := filepath.Join(s.cfg.UploadDir, doc.StoragePath)
		if err := os.Remove(abs); err != nil && !os.IsNotExist(err) {
			s.logger.Warn("remove file failed", "doc", docID, "err", err)
		}
	}
	return s.repo.DeleteDocument(ctx, docID)
}

// ── 检索(chat.Retriever 实现) ────────────────────────────────

// Retrieve 供 chat.StreamChat 调用:按 dataset_ids 检索 top-k 相关 chunk。
// 按 embedding_model_id 分组(不同模型向量空间不可混检),每组各 embed query + 检索,
// 合并后按 score 升序(余弦距离越小越相似)取前 k。
//
// 边界(architecture §10.1):chat 声明 Retriever 接口返回 []rag.Chunk,rag 实现,app.go 注入。
// RetrievalTest 检索调试(MVP-RAG-004):单 dataset,owner/admin 权限,返回 top-5 命中。
// 复用 Retrieve 逻辑(按 dataset embedding model 分组检索)。
func (s *Service) RetrievalTest(ctx context.Context, datasetID int64, query string, userID int64, isAdmin bool) ([]Chunk, error) {
	d, err := s.repo.GetDatasetByID(ctx, datasetID)
	if err != nil {
		return nil, err
	}
	if !isAdmin && d.OwnerID != userID {
		return nil, ErrForbidden
	}
	return s.Retrieve(ctx, []int64{datasetID}, query, 5)
}

func (s *Service) Retrieve(ctx context.Context, datasetIDs []int64, query string, k int) ([]Chunk, error) {
	if len(datasetIDs) == 0 {
		return nil, nil
	}
	if k <= 0 {
		k = 5
	}
	if s.resolver == nil {
		return nil, llm.ErrResolveModelNotFound
	}
	datasets, err := s.repo.GetDatasetsByIDs(ctx, datasetIDs)
	if err != nil {
		return nil, err
	}
	if len(datasets) == 0 {
		return nil, ErrDatasetNotFound
	}

	// 按 embedding_model_id 分组:同模型的 dataset 一组,共享一次 query embedding。
	groups := make(map[int64][]Dataset) // modelID -> datasets
	for i := range datasets {
		groups[datasets[i].EmbeddingModelID] = append(groups[datasets[i].EmbeddingModelID], datasets[i])
	}

	var allHits []chunkHit
	for modelID, group := range groups {
		prov, modelName, dim, err := s.resolver.ResolveEmbeddingModel(ctx, modelID)
		if err != nil {
			return nil, err
		}
		qVec, err := embedBatch(ctx, prov, modelName, []string{query}, dim)
		if err != nil {
			return nil, err
		}
		ids := make([]int64, len(group))
		for i := range group {
			ids[i] = group[i].ID
		}
		hits, err := s.repo.SearchChunks(ctx, ids, pgvector.NewVector(qVec[0]), k)
		if err != nil {
			return nil, err
		}
		allHits = append(allHits, hits...)
	}

	// 合并后按 score 升序取前 k。
	sort.Slice(allHits, func(i, j int) bool { return allHits[i].Score < allHits[j].Score })
	if len(allHits) > k {
		allHits = allHits[:k]
	}
	out := make([]Chunk, len(allHits))
	for i, h := range allHits {
		out[i] = Chunk{
			DocumentID: h.DocumentID,
			DatasetID:  h.DatasetID,
			Content:    h.Content,
			Score:      h.Score,
			Filename:   h.Filename,
		}
	}
	return out, nil
}

// ── provider.ReferenceChecker 实现(provider 域反向询问引用) ────
//
// rag.Service 结构化满足 provider.ReferenceChecker(不 import provider,Go duck typing)。
// app.go 把 composite(chat+rag)经 provider.SetReferenceChecker 注入。

// ModelInUse 判定是否有未软删 dataset 引用该 embedding_model_id。
func (s *Service) ModelInUse(ctx context.Context, modelID int64) (bool, error) {
	return s.repo.DatasetReferencesModel(ctx, modelID)
}

// ProviderInUse 阶段0:rag 不读 provider_models,无法直接判断 provider 是否被引用;返回 false,
// 由 provider.DeleteModel 逐 model ModelInUse 兜底(与 chat 同策略)。
func (s *Service) ProviderInUse(ctx context.Context, providerID int64) (bool, error) {
	return false, nil
}

// errIsResolve 判断是否为 provider 解析类错误(供 handler 映射 HTTP)。
func errIsResolve(err error) bool {
	return errors.Is(err, llm.ErrResolveModelNotFound) ||
		errors.Is(err, llm.ErrResolveModelDisabled) ||
		errors.Is(err, llm.ErrResolveModelNotEmbedding) ||
		errors.Is(err, llm.ErrResolveProviderDisabled)
}
