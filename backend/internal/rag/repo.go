package rag

import (
	"context"
	"errors"

	"github.com/pgvector/pgvector-go"
	"gorm.io/gorm"
)

// repo 是域内私有数据访问层,只做 CRUD + 向量检索,不含业务规则。
type repo struct {
	db *gorm.DB
}

func newRepo(db *gorm.DB) *repo { return &repo{db: db} }

// WithTx 让 service 控制事务边界。
func (r *repo) WithTx(tx *gorm.DB) *repo { return &repo{db: tx} }

// ── datasets ─────────────────────────────────────────────────────

func (r *repo) CreateDataset(ctx context.Context, d *Dataset) error {
	return r.db.WithContext(ctx).Create(d).Error
}

func (r *repo) GetDatasetByID(ctx context.Context, id int64) (*Dataset, error) {
	var d Dataset
	if err := r.db.WithContext(ctx).First(&d, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrDatasetNotFound
		}
		return nil, err
	}
	return &d, nil
}

// ListDatasets 列未软删 dataset。MVP-RAG-001:所有人可读(不过滤 owner),前端据 owner_id 判断可编辑性。
func (r *repo) ListDatasets(ctx context.Context) ([]Dataset, error) {
	var ds []Dataset
	q := r.db.WithContext(ctx).Order("created_at DESC, id DESC").Limit(200)
	return ds, q.Find(&ds).Error
}

// UpdateDataset 按字段选择性更新。embedding_model_id/embedding_dim 不可改(§3.5,service 不传)。
func (r *repo) UpdateDataset(ctx context.Context, id int64, fields map[string]any) error {
	res := r.db.WithContext(ctx).Model(&Dataset{}).Where("id = ?", id).Updates(fields)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrDatasetNotFound
	}
	return nil
}

// GetDatasetsByIDs 批量取 dataset(供 Retrieve 按 embedding_model 分组)。未软删。
func (r *repo) GetDatasetsByIDs(ctx context.Context, ids []int64) ([]Dataset, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var ds []Dataset
	err := r.db.WithContext(ctx).Where("id IN ?", ids).Find(&ds).Error
	return ds, err
}

// DeleteDataset 软删除;FK ON DELETE CASCADE 在硬删时才触发,软删不连带删 documents。
// 阶段0 接受这一行为(软删的 dataset 其文档暂留,后续清理任务再处理);若需连带,service 可先硬删文档。
func (r *repo) DeleteDataset(ctx context.Context, id int64) error {
	res := r.db.WithContext(ctx).Delete(&Dataset{}, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrDatasetNotFound
	}
	return nil
}

// DatasetReferencesModel 判定是否有未软删 dataset 引用该 embedding_model_id。
// 供 provider.ReferenceChecker.ModelInUse 调用(provider 域不读 datasets 表,§11)。
func (r *repo) DatasetReferencesModel(ctx context.Context, modelID int64) (bool, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&Dataset{}).
		Where("embedding_model_id = ?", modelID).
		Count(&n).Error
	return n > 0, err
}

// CountDocumentsByDataset 统计 dataset 下文档数(含所有状态),供 DatasetResp 展示。
func (r *repo) CountDocumentsByDataset(ctx context.Context, datasetID int64) (int, error) {
	var n int64
	if err := r.db.WithContext(ctx).Model(&Document{}).
		Where("dataset_id = ?", datasetID).Count(&n).Error; err != nil {
		return 0, err
	}
	return int(n), nil
}

// ── documents ────────────────────────────────────────────────────

func (r *repo) CreateDocument(ctx context.Context, d *Document) error {
	return r.db.WithContext(ctx).Create(d).Error
}

func (r *repo) GetDocumentByID(ctx context.Context, id int64) (*Document, error) {
	var d Document
	if err := r.db.WithContext(ctx).First(&d, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrDocumentNotFound
		}
		return nil, err
	}
	return &d, nil
}

// ListDocumentsByDataset 按 dataset 倒序列文档。
func (r *repo) ListDocumentsByDataset(ctx context.Context, datasetID int64) ([]Document, error) {
	var docs []Document
	err := r.db.WithContext(ctx).
		Where("dataset_id = ?", datasetID).
		Order("created_at DESC, id DESC").
		Find(&docs).Error
	return docs, err
}

// DeleteDocument 硬删除;FK ON DELETE CASCADE 连带删 document_chunks。
func (r *repo) DeleteDocument(ctx context.Context, id int64) error {
	res := r.db.WithContext(ctx).Delete(&Document{}, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrDocumentNotFound
	}
	return nil
}

// UpdateDocumentStatus 更新文档状态 + 错误信息(失败时填 error_msg)。
func (r *repo) UpdateDocumentStatus(ctx context.Context, id int64, status DocumentStatus, errorMsg string) error {
	return r.db.WithContext(ctx).Model(&Document{}).Where("id = ?", id).
		Updates(map[string]any{
			"status":     status,
			"error_msg":  errorMsg,
			"updated_at": gorm.Expr("now()"),
		}).Error
}

// UpdateDocumentChunkCount 更新文档的分块数 + 状态(indexed)。
func (r *repo) UpdateDocumentChunkCount(ctx context.Context, id int64, count int) error {
	return r.db.WithContext(ctx).Model(&Document{}).Where("id = ?", id).
		Updates(map[string]any{
			"chunk_count": count,
			"status":      DocStatusIndexed,
			"updated_at":  gorm.Expr("now()"),
		}).Error
}

// ── document_chunks ──────────────────────────────────────────────

// CreateChunks 批量插入 chunks(GORM 批量 Create)。embedding 为 pgvector.Vector。
func (r *repo) CreateChunks(ctx context.Context, chunks []DocumentChunk) error {
	if len(chunks) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Create(&chunks).Error
}

// DeleteChunksByDocument 删除文档下所有 chunk(文档重建/删除时用;FK CASCADE 已管硬删,此供重建)。
func (r *repo) DeleteChunksByDocument(ctx context.Context, documentID int64) error {
	return r.db.WithContext(ctx).Where("document_id = ?", documentID).
		Delete(&DocumentChunk{}).Error
}

// chunkHit 是向量检索的命中行(含 score + filename,后者来自 join documents)。
type chunkHit struct {
	Content    string  `gorm:"column:content"`
	DocumentID int64   `gorm:"column:document_id"`
	DatasetID  int64   `gorm:"column:dataset_id"`
	Score      float64 `gorm:"column:score"`
	Filename   string  `gorm:"column:filename"`
}

// SearchChunks 向量检索:按 dataset 过滤 + 余弦距离排序 + LIMIT k。
// 强制 datasetIDs 非空(§8 禁止全库检索);q 为查询向量;`?::vector` 让 GORM 转 $N::vector。
// 顺序扫描(阶段0 不上 IVFFlat,变长 vector 列不支持索引)。
func (r *repo) SearchChunks(ctx context.Context, datasetIDs []int64, q pgvector.Vector, k int) ([]chunkHit, error) {
	if len(datasetIDs) == 0 {
		return nil, nil
	}
	if k <= 0 {
		k = 5
	}
	var hits []chunkHit
	err := r.db.WithContext(ctx).Raw(`
		SELECT c.content, c.document_id, c.dataset_id,
		       c.embedding <=> ?::vector AS score, d.filename
		FROM document_chunks c
		JOIN documents d ON d.id = c.document_id
		WHERE c.dataset_id IN ?
		ORDER BY c.embedding <=> ?::vector
		LIMIT ?`, q, datasetIDs, q, k).Scan(&hits).Error
	if err != nil {
		return nil, err
	}
	return hits, nil
}
