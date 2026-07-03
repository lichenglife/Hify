// Package rag 是 Hify 的知识库 + 检索域。
//
// 职责(见 .claude/code-organization.md 与 docs/dev/rag-module-design.md):
//   - 管理 datasets / documents / document_chunks 三张表(§11 硬约束——归属 rag 域)。
//   - 文档上传(MD/TXT)+ 固定分段 + embedding(经 EmbeddingModelResolver 接口走 provider 装饰器栈,
//     红线 10)+ pgvector 入库 + dataset-filtered 向量检索。
//   - 实现 chat 域声明的 Retriever 接口(app.go 注入),供 chat.StreamChat 拼 RAG prompt。
//
// 边界(.claude/architecture.md §12 import 矩阵):
//   - 可 import platform ✅、llm ✅
//   - provider ⚠️(经本域声明的 EmbeddingModelResolver 接口,app.go 注入)
//   - user ❌(经 UserIDGetter 接口,router.go 注入 user.CurrentUserID)
//   - chat/agent/workflow/mcp/apikey ❌(chat 反向调 rag 经 Retriever 接口,rag 不调 chat)
package rag

import (
	"time"

	"github.com/pgvector/pgvector-go"
	"gorm.io/gorm"
)

// DocumentStatus 文档状态枚举(与迁移 000005 chk_documents_status 一一对应,改值须同步迁移)。
type DocumentStatus string

const (
	DocStatusPending  DocumentStatus = "pending"
	DocStatusIndexing DocumentStatus = "indexing"
	DocStatusIndexed  DocumentStatus = "indexed"
	DocStatusFailed   DocumentStatus = "failed"
)

// Dataset 是 datasets 表的 GORM 模型(rag 域所有,§11)。业务主表,软删除。
// embedding_model_id / embedding_dim 创建后不可改(§3.5 硬约束):service UPDATE 不含这两列,
// 切模型 = 全量重建(删 chunks 重新 embedding)。DB 层不加强制,靠 service + 文档约束。
// 仅域内使用,绝不作为 HTTP 响应直接返回。
type Dataset struct {
	ID                int64          `gorm:"primaryKey"`
	Name              string         `gorm:"size:128;not null"`
	Description       string         `gorm:"not null;default:''"`
	EmbeddingModelID  int64          `gorm:"column:embedding_model_id;not null"`
	EmbeddingDim      int            `gorm:"column:embedding_dim;not null"`
	OwnerID           int64          `gorm:"column:owner_id;not null"`
	CreatedAt         time.Time      `gorm:"not null;default:now()"`
	UpdatedAt         time.Time      `gorm:"not null;default:now()"`
	DeletedAt         gorm.DeletedAt `gorm:"index"`
}

func (Dataset) TableName() string { return "datasets" }

// Document 是 documents 表的 GORM 模型。硬删除 + ON DELETE CASCADE chunks。
// storage_path 是相对上传根目录的路径,绝不直接暴露给用户(§open-source-standard)。
type Document struct {
	ID           int64         `gorm:"primaryKey"`
	DatasetID    int64         `gorm:"column:dataset_id;not null"`
	Filename     string        `gorm:"size:255;not null"`
	SizeBytes    int64         `gorm:"column:size_bytes;not null"`
	Status       DocumentStatus `gorm:"size:16;not null;default:'pending'"`
	ErrorMsg     string        `gorm:"column:error_msg;not null;default:''"`
	StoragePath  string        `gorm:"column:storage_path;not null"`
	ChunkCount   int           `gorm:"column:chunk_count;not null;default:0"`
	CreatedAt    time.Time     `gorm:"not null;default:now()"`
	UpdatedAt    time.Time     `gorm:"not null;default:now()"`
}

func (Document) TableName() string { return "documents" }

// DocumentChunk 是 document_chunks 表的 GORM 模型。大表(§5.4),不软删,FK CASCADE。
// embedding 用 pgvector-go 的 Vector 类型(变长 vector 列,支持混存不同 dim,阶段0 顺序扫描)。
type DocumentChunk struct {
	ID          int64           `gorm:"primaryKey"`
	DocumentID  int64           `gorm:"column:document_id;not null"`
	DatasetID   int64           `gorm:"column:dataset_id;not null"`
	Content     string          `gorm:"not null"`
	ChunkIndex  int             `gorm:"column:chunk_index;not null"`
	Embedding   pgvector.Vector `gorm:"type:vector;not null"`
	Metadata    map[string]any  `gorm:"serializer:json;not null;default:'{}'"`
	CreatedAt   time.Time       `gorm:"not null;default:now()"`
}

func (DocumentChunk) TableName() string { return "document_chunks" }
