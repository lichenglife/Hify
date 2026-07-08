package rag

import "time"

// ── 请求 DTO(binding tag 强制校验,不靠 service 兜底) ───────────

// CreateDatasetReq 新建知识库(契约 §7,本设计修订:embedding_model_id 引用 provider_models.id,
// embedding_dim 由 service 从 model 取,前端不传,防篡改 + 防 dim/model 不一致)。
type CreateDatasetReq struct {
	Name             string `json:"name" binding:"required,min=3,max=64"`
	Description      string `json:"description"`
	EmbeddingModelID int64  `json:"embedding_model_id" binding:"required"`
}

// UpdateDatasetReq 更新 dataset(MVP-RAG-001)。embedding_model_id/embedding_dim 不可改(§3.5)。
type UpdateDatasetReq struct {
	Name        *string `json:"name,omitempty" binding:"omitempty,min=3,max=64"`
	Description *string `json:"description,omitempty"`
}

// ── 响应 DTO ─────────────────────────────────────────────────────

// DatasetResp 知识库对外表示。embedding_model 为展示用 model_name(经 resolver.ModelName join)。
type DatasetResp struct {
	ID                int64     `json:"id"`
	Name              string    `json:"name"`
	Description       string    `json:"description"`
	EmbeddingModelID  int64     `json:"embedding_model_id"`
	EmbeddingModel    string    `json:"embedding_model"`
	EmbeddingDim      int       `json:"embedding_dim"`
	DocumentCount     int       `json:"document_count"`
	OwnerID           int64     `json:"owner_id"`
	CreatedAt         time.Time `json:"created_at"`
}

// DocumentResp 文档对外表示(契约 §7)。不含 storage_path(不暴露给用户)。
type DocumentResp struct {
	ID         int64           `json:"id"`
	Filename   string          `json:"filename"`
	SizeBytes  int64           `json:"size_bytes"`
	Status     string          `json:"status"`
	ChunkCount int             `json:"chunk_count"`
	ErrorMsg   string          `json:"error_msg,omitempty"`
	CreatedAt  time.Time       `json:"created_at"`
}

// ── 列表响应 ─────────────────────────────────────────────────────

// DatasetListResp 知识库列表(阶段0 不分页,小表)。
type DatasetListResp struct {
	Items []DatasetResp `json:"items"`
}

// DocumentListResp 文档列表。
type DocumentListResp struct {
	Items []DocumentResp `json:"items"`
}

// ── 检索结果(chat.Retriever 消费) ───────────────────────────────

// Chunk 是检索命中的文本块。导出供 chat 域 import 作类型契约(architecture §9 ⚠️:
// chat 可 import rag.Chunk 类型,不 import rag.Service)。Score 是余弦距离(越小越相似)。
type Chunk struct {
	DocumentID int64
	DatasetID  int64
	Content    string
	Score      float64
	Filename   string
}

// ── 转换:GORM model → DTO,集中在 dto.go ────────────────────────

func toDatasetResp(d *Dataset, modelName string, docCount int) DatasetResp {
	return DatasetResp{
		ID:                d.ID,
		Name:              d.Name,
		Description:       d.Description,
		EmbeddingModelID:  d.EmbeddingModelID,
		EmbeddingModel:    modelName,
		EmbeddingDim:      d.EmbeddingDim,
		DocumentCount:     docCount,
		OwnerID:           d.OwnerID,
		CreatedAt:         d.CreatedAt,
	}
}

func toDocumentResp(d *Document) DocumentResp {
	return DocumentResp{
		ID:         d.ID,
		Filename:   d.Filename,
		SizeBytes:  d.SizeBytes,
		Status:     string(d.Status),
		ChunkCount: d.ChunkCount,
		ErrorMsg:   d.ErrorMsg,
		CreatedAt:  d.CreatedAt,
	}
}

// ── 检索调试(MVP-RAG-004)────────────────────────────────────────

// RetrievalTestReq 检索调试请求。
type RetrievalTestReq struct {
	Query string `json:"query" binding:"required,min=1"`
}

// RetrievalHitResp 检索命中响应(决策2:单独 DTO,与内部 Chunk 分离)。
type RetrievalHitResp struct {
	DocumentID int64   `json:"document_id"`
	DatasetID  int64   `json:"dataset_id"`
	Content    string  `json:"content"`
	Score      float64 `json:"score"`
	Filename   string  `json:"filename"`
}

// RetrievalTestResp 检索调试响应。
type RetrievalTestResp struct {
	Hits []RetrievalHitResp `json:"hits"`
}
