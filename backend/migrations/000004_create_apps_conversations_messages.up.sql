-- 000004_create_apps_conversations_messages.up.sql
-- Chat 域三张表(契约 docs/dev/stage0-api-contracts.md §6;设计 docs/dev/database-design-spec.md §2.3/§2.4/§5.4/§7)。
--   apps          : 应用元数据(chat 域所有,§11 硬约束——agent/workflow 不读 apps)。业务主表,软删除。
--   conversations : 会话。硬删除 + CASCADE messages(阶段1 咨询决策)。
--   messages      : 会话日志,大表(§5.4)。日志表不软删、keyset 分页、避免宽行。
--
-- 关键决策(见 docs/dev/chat-module-design.md):
--   * messages.id BIGSERIAL(int64),DTO id int64(前端 Message.id 阶段4 改 number)。
--   * conversations 硬删 + ON DELETE CASCADE 连带删 messages。
--   * apps.provider_model_id 默认 RESTRICT;阶段3 由 chat 实现 provider.ReferenceChecker
--     返回 409 model_in_use,FK 为兜底(provider 域不读 apps 表,§11)。
--   * apps.type / messages.role 用 CHECK;apps.name 允许同名(无唯一约束),长度 service 校验。

CREATE TABLE IF NOT EXISTS apps (
    id                  BIGSERIAL    PRIMARY KEY,
    name                VARCHAR(128) NOT NULL,
    type                VARCHAR(16)  NOT NULL,
    description         TEXT         NOT NULL DEFAULT '',
    provider_model_id   BIGINT       NULL REFERENCES provider_models(id),
    system_prompt       TEXT         NOT NULL DEFAULT '',
    config              JSONB        NOT NULL DEFAULT '{}'::jsonb,
    published           BOOLEAN      NOT NULL DEFAULT FALSE,
    owner_id            BIGINT       NOT NULL REFERENCES users(id),
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at          TIMESTAMPTZ  NULL,
    CONSTRAINT chk_apps_type CHECK (type IN ('chat', 'agent', 'workflow'))
);

-- 普通用户列表:owner 过滤 + 时间倒序 + id 兜底(部分索引,仅未软删)。
CREATE INDEX IF NOT EXISTS idx_apps_owner_created
    ON apps (owner_id, created_at DESC, id DESC) WHERE deleted_at IS NULL;
-- 管理员列表:全部应用,时间倒序。
CREATE INDEX IF NOT EXISTS idx_apps_created
    ON apps (created_at DESC, id DESC) WHERE deleted_at IS NULL;
-- provider/model 删除时反查引用(provider.ReferenceChecker.ModelInUse 用)。
CREATE INDEX IF NOT EXISTS idx_apps_provider_model_id
    ON apps (provider_model_id);

CREATE TABLE IF NOT EXISTS conversations (
    id              BIGSERIAL    PRIMARY KEY,
    app_id          BIGINT       NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
    user_id         BIGINT       NOT NULL REFERENCES users(id),
    title           TEXT         NULL,
    last_message_at TIMESTAMPTZ  NULL,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT now()
);

-- 聊天页按 app 列会话(倒序);当前用户过滤在 service 层。
CREATE INDEX IF NOT EXISTS idx_conversations_app_created
    ON conversations (app_id, created_at DESC, id DESC);
-- 用户自己的会话列表。
CREATE INDEX IF NOT EXISTS idx_conversations_user_created
    ON conversations (user_id, created_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS messages (
    id                 BIGSERIAL    PRIMARY KEY,
    conversation_id    BIGINT       NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    app_id             BIGINT       NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
    user_id            BIGINT       NOT NULL REFERENCES users(id),
    role               VARCHAR(16)  NOT NULL,
    content            TEXT         NOT NULL DEFAULT '',
    prompt_tokens      INTEGER      NOT NULL DEFAULT 0,
    completion_tokens  INTEGER      NOT NULL DEFAULT 0,
    total_tokens       INTEGER      NOT NULL DEFAULT 0,
    latency_ms         INTEGER      NOT NULL DEFAULT 0,
    cost_microusd      BIGINT       NOT NULL DEFAULT 0,
    error_code         VARCHAR(64)  NULL,
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT chk_messages_role CHECK (role IN ('user', 'assistant', 'system', 'tool'))
);

-- 聊天历史:按会话正序拉消息(keyset,§6.3)。
CREATE INDEX IF NOT EXISTS idx_messages_conversation_created
    ON messages (conversation_id, created_at ASC, id ASC);
-- 日志查询:按 app / user 倒序(§5.4)。
CREATE INDEX IF NOT EXISTS idx_messages_app_created
    ON messages (app_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_messages_user_created
    ON messages (user_id, created_at DESC, id DESC);
