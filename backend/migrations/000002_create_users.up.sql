-- 000002_create_users.up.sql
-- 用户表。密码仅存 bcrypt hash；角色限制为 admin / user；用户名唯一。
-- 软删除使用 deleted_at（gorm.DeletedAt），列表查询需要按 deleted_at IS NULL 过滤。

CREATE TABLE IF NOT EXISTS users (
    id            BIGSERIAL PRIMARY KEY,
    username      VARCHAR(64)  NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    role          VARCHAR(16)  NOT NULL DEFAULT 'user',
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at    TIMESTAMPTZ  NULL,
    CONSTRAINT chk_users_role CHECK (role IN ('admin', 'user'))
);

-- 唯一索引：未软删的用户名必须唯一。
CREATE UNIQUE INDEX IF NOT EXISTS uq_users_username_active
    ON users (username)
    WHERE deleted_at IS NULL;

-- 列表查询索引：软删过滤 + 时间倒序。
CREATE INDEX IF NOT EXISTS idx_users_created_active
    ON users (created_at DESC, id DESC)
    WHERE deleted_at IS NULL;