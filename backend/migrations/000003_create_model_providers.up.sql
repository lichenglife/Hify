-- 000003_create_model_providers.up.sql
-- 模型供应商域两张表(契约 docs/dev/stage0-api-contracts.md §5;设计 docs/dev/database-design-spec.md §2.2/§7.8)。
--
--   model_providers : 账号 + 加密 API Key + 可靠性配置。业务主表,软删除。
--   provider_models : 账号下挂载的具体 model(llm / embedding)。配置引用数据,硬删除。
--
-- 关键决策(见 P0-PROVIDER-001 设计确认):
--   * name 全局唯一(含软删行)——契约 §5.3「软删除后仍占用」。
--   * provider_models 硬删除——契约 §5.10/5.11「变更=删建,未被引用才可删」。
--   * is_default 用部分唯一索引强制「每 (provider, capability) 至多一个默认」。
--   * api_key 只存密文 + hint;明文加解密在 P0-PROVIDER-001a 接入,本迁移只建结构。

CREATE TABLE IF NOT EXISTS model_providers (
    id                 BIGSERIAL    PRIMARY KEY,
    name               VARCHAR(64)  NOT NULL,
    type               VARCHAR(32)  NOT NULL,
    base_url           VARCHAR(512) NOT NULL,
    api_key_ciphertext TEXT         NOT NULL,
    api_key_hint       VARCHAR(32)  NOT NULL,
    enabled            BOOLEAN      NOT NULL DEFAULT TRUE,
    config             JSONB        NOT NULL DEFAULT '{}'::jsonb,
    owner_id           BIGINT       NOT NULL REFERENCES users(id),
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at         TIMESTAMPTZ  NULL,
    CONSTRAINT chk_model_providers_type CHECK (type IN ('openai_compat', 'anthropic', 'gemini'))
);

-- name 全局唯一:不带 WHERE deleted_at IS NULL,软删后同名仍占用。
CREATE UNIQUE INDEX IF NOT EXISTS uq_model_providers_name
    ON model_providers (name);

-- 列表查询:owner 过滤 + 时间倒序 + id 兜底(部分索引,仅未软删)。
CREATE INDEX IF NOT EXISTS idx_model_providers_owner_created
    ON model_providers (owner_id, created_at DESC, id DESC)
    WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS provider_models (
    id              BIGSERIAL    PRIMARY KEY,
    provider_id     BIGINT       NOT NULL REFERENCES model_providers (id),
    model_name      VARCHAR(128) NOT NULL,
    capability      VARCHAR(16)  NOT NULL,
    embedding_dim   INTEGER,
    context_window  INTEGER,
    enabled         BOOLEAN      NOT NULL DEFAULT TRUE,
    is_default      BOOLEAN      NOT NULL DEFAULT FALSE,
    config          JSONB        NOT NULL DEFAULT '{}'::jsonb,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT chk_provider_models_capability        CHECK (capability IN ('llm', 'embedding')),
    CONSTRAINT chk_provider_models_embedding_dim     CHECK (capability <> 'embedding' OR embedding_dim IS NOT NULL),
    CONSTRAINT chk_provider_models_embedding_dim_pos CHECK (embedding_dim IS NULL OR embedding_dim > 0)
);

-- 同一账号下 (model_name, capability) 唯一。
CREATE UNIQUE INDEX IF NOT EXISTS uq_provider_models_provider_name_cap
    ON provider_models (provider_id, model_name, capability);

-- 每个 (provider, capability) 至多一个默认 model。
CREATE UNIQUE INDEX IF NOT EXISTS uq_provider_models_default
    ON provider_models (provider_id, capability)
    WHERE is_default = TRUE;

-- 按 provider 列出其下 model 的主路径。
CREATE INDEX IF NOT EXISTS idx_provider_models_provider
    ON provider_models (provider_id);
