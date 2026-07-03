-- 000005_create_datasets_documents_chunks.up.sql
-- RAG 域三张表(契约 docs/dev/stage0-api-contracts.md §7;设计 docs/dev/rag-module-design.md;
--   数据模型 docs/dev/database-design-spec.md §2.7)。
--   datasets         : 知识库元数据。业务主表,软删除。
--   documents        : 文档记录。硬删除 + CASCADE chunks。
--   document_chunks  : 向量数据,大表(§5.4)。不软删,FK CASCADE。
--
-- 关键决策(见 docs/dev/rag-module-design.md §3.3,阶段 1 用户确认):
--   * 向量列用变长 vector(不指定 N):不同 embedding 模型 dim 不同(768/1536/3072),
--     同表混存;pgvector 变长 vector 支持 <=> 只要两两同维(同 dataset 绑定单模型保证)。
--   * 阶段0 不上 IVFFlat/HNSW 索引:索引需固定维度,与变长列冲突;顺序扫描,<10 万 chunk
--     毫秒级。红线 6:触及 30 万 chunk 再评审(届时按维度分表 + IVFFlat,或升 HNSW)。
--   * datasets.embedding_model_id REFERENCES provider_models(id) RESTRICT:与 apps.provider_model_id
--     一致;删 model 时 service 层先做 in_use 检查返回 409 model_in_use,FK 为兜底(§11 rag 不读 apps/datasets 表)。
--   * embedding_dim 由 service 从 provider_models.embedding_dim 取(前端不传),创建后不可改(§3.5 硬约束);
--     DB 层不强制不可改,靠 service UPDATE 不含该列 + 文档约束。
--   * datasets 软删除(业务主表,防误删);name 不设唯一(允许同名)。
--   * documents / document_chunks 硬删除 + CASCADE:文档是数据载体,删即清;chunks 大表不软删。
--   * 强制 dataset 过滤检索:idx_chunks_dataset 支撑 WHERE dataset_id IN (...) 再排序,禁止全库检索(§8)。

CREATE TABLE IF NOT EXISTS datasets (
    id                  BIGSERIAL    PRIMARY KEY,
    name                VARCHAR(128) NOT NULL,
    description         TEXT         NOT NULL DEFAULT '',
    embedding_model_id  BIGINT       NOT NULL REFERENCES provider_models(id),
    embedding_dim       INTEGER      NOT NULL,
    owner_id            BIGINT       NOT NULL REFERENCES users(id),
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at          TIMESTAMPTZ  NULL,
    CONSTRAINT chk_datasets_embedding_dim CHECK (embedding_dim > 0)
);

-- 普通用户列表:owner 过滤 + 时间倒序 + id 兜底(部分索引,仅未软删)。
CREATE INDEX IF NOT EXISTS idx_datasets_owner_created
    ON datasets (owner_id, created_at DESC, id DESC) WHERE deleted_at IS NULL;
-- 管理员列表:全部知识库,时间倒序。
CREATE INDEX IF NOT EXISTS idx_datasets_created
    ON datasets (created_at DESC, id DESC) WHERE deleted_at IS NULL;
-- provider/model 删除时反查引用(provider.ReferenceChecker.ModelInUse 用,§11)。
CREATE INDEX IF NOT EXISTS idx_datasets_embedding_model_id
    ON datasets (embedding_model_id);

CREATE TABLE IF NOT EXISTS documents (
    id            BIGSERIAL     PRIMARY KEY,
    dataset_id    BIGINT        NOT NULL REFERENCES datasets(id) ON DELETE CASCADE,
    filename      VARCHAR(255)  NOT NULL,
    size_bytes    BIGINT        NOT NULL,
    status        VARCHAR(16)   NOT NULL DEFAULT 'pending',
    error_msg     TEXT          NOT NULL DEFAULT '',
    storage_path  TEXT          NOT NULL,
    chunk_count   INTEGER       NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ   NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ   NOT NULL DEFAULT now(),
    CONSTRAINT chk_documents_status CHECK (status IN ('pending', 'indexing', 'indexed', 'failed'))
);

-- 文档列表:按 dataset 倒序。
CREATE INDEX IF NOT EXISTS idx_documents_dataset_created
    ON documents (dataset_id, created_at DESC, id DESC);
-- 状态轮询(pending/indexing);已终态(indexed/failed)不索引。
CREATE INDEX IF NOT EXISTS idx_documents_status
    ON documents (status) WHERE status IN ('pending', 'indexing');

CREATE TABLE IF NOT EXISTS document_chunks (
    id           BIGSERIAL    PRIMARY KEY,
    document_id  BIGINT       NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    dataset_id   BIGINT       NOT NULL REFERENCES datasets(id) ON DELETE CASCADE,
    content      TEXT         NOT NULL,
    chunk_index  INTEGER      NOT NULL,
    embedding    vector       NOT NULL,
    metadata     JSONB        NOT NULL DEFAULT '{}'::jsonb,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT now()
);

-- 检索主路径:先按 dataset 过滤再相似度排序。service 层强制传 dataset_ids,禁止全库检索(§8)。
CREATE INDEX IF NOT EXISTS idx_chunks_dataset
    ON document_chunks (dataset_id);
-- 文档删除时反查/统计 chunk(FK CASCADE 已管删除,此索引供计数与按文档清理)。
CREATE INDEX IF NOT EXISTS idx_chunks_document
    ON document_chunks (document_id);
