-- 000001_enable_extensions.down.sql
-- 撤销 vector 扩展。
-- 注意：仅当数据库中没有任何 vector 列时才允许 DROP，否则会破坏 RAG 数据。
-- 默认使用 IF EXISTS + CASCADE 以保证回滚不阻塞；运维需自行确认数据可丢弃。

DROP EXTENSION IF EXISTS vector CASCADE;
