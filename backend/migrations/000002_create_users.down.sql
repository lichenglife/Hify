-- 000002_create_users.down.sql
-- 回滚用户表。注意：会丢失全部用户数据，仅用于本地开发。

DROP INDEX IF EXISTS idx_users_created_active;
DROP INDEX IF EXISTS uq_users_username_active;
DROP TABLE IF EXISTS users;