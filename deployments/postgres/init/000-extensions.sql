-- deployments/postgres/init/000-extensions.sql
-- pgvector/pgvector:pg16 在容器首次启动时会执行 /docker-entrypoint-initdb.d/*.sql。
-- 此脚本确保新建数据库即可直接使用 pgvector，
-- 即便后端 migrate 尚未运行。
-- 业务表结构请继续通过 backend/migrations/ 管理。

CREATE EXTENSION IF NOT EXISTS vector;
