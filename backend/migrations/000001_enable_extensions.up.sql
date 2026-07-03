-- 000001_enable_extensions.up.sql
-- 启用 Hify 必需的 Postgres 扩展。
-- 此迁移幂等：可在已启用扩展的数据库上重复执行。

-- pgvector：向量字段与 IVFFlat / HNSW 索引依赖。
-- pgvector/pgvector:pg16 镜像已预装该扩展，业务库需显式 CREATE EXTENSION 才能使用。
CREATE EXTENSION IF NOT EXISTS vector;
