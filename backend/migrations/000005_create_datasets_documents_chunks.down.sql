-- 000005_create_datasets_documents_chunks.down.sql
-- 回退 RAG 域三张表(会丢失知识库/文档/向量,仅本地开发)。
-- 先删 document_chunks,再 documents,再 datasets(依赖反向顺序)。

DROP INDEX IF EXISTS idx_chunks_document;
DROP INDEX IF EXISTS idx_chunks_dataset;
DROP TABLE IF EXISTS document_chunks;

DROP INDEX IF EXISTS idx_documents_status;
DROP INDEX IF EXISTS idx_documents_dataset_created;
DROP TABLE IF EXISTS documents;

DROP INDEX IF EXISTS idx_datasets_embedding_model_id;
DROP INDEX IF EXISTS idx_datasets_created;
DROP INDEX IF EXISTS idx_datasets_owner_created;
DROP TABLE IF EXISTS datasets;
