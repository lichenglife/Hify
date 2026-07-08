-- 000007_create_workflows.up.sql
-- Workflow 域四张表(契约 web/src/api/workflows.ts;设计 docs/dev/workflow-module-design.md;
--   数据模型 docs/dev/database-design-spec.md §2.5)。
--   workflows           : 工作流定义,版本化。业务主表,软删除。
--   workflow_versions   : DSL 版本(draft/active/archived)。配置数据,硬删 + CASCADE。
--   workflow_runs       : 运行实例。大表(§5.4),不软删,keyset 分页。
--   workflow_run_steps  : 每节点执行步骤。大表,FK CASCADE runs。
--
-- 关键决策(见 docs/dev/workflow-module-design.md):
--   * workflows.app_id REFERENCES apps(id) RESTRICT:apps 归 chat 域(§11),workflow 经 app_id 关联,
--     但 workflow 域不读 apps 表(只 FK 引用,架构层面不 import chat 包)。
--   * 版本化:DSL 改了存新版本,active_version 指向发布版,运行用发布版(可复现)。
--   * runs/steps 大表:不软删,keyset 分页,避免宽行(§5.4)。
--   * runs.id 用 uuid(运行实例标识,便于 SSE/日志追踪),非 BIGSERIAL。
--   * 节点类型 7 种(§2.1):start/end/llm/retrieval/http/if_else/variable_assigner;
--     code 节点 WF-005 评估,默认延后(红线 8 admin-only)。

CREATE TABLE IF NOT EXISTS workflows (
    id               BIGSERIAL    PRIMARY KEY,
    app_id           BIGINT       NOT NULL REFERENCES apps(id),
    name             VARCHAR(128) NOT NULL,
    description      TEXT         NOT NULL DEFAULT '',
    latest_version   INTEGER      NOT NULL DEFAULT 0,
    active_version   INTEGER      NULL,
    owner_id         BIGINT       NOT NULL REFERENCES users(id),
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at       TIMESTAMPTZ  NULL
);

-- 列表:owner 过滤 + 时间倒序(部分索引,仅未软删)。
CREATE INDEX IF NOT EXISTS idx_workflows_owner_created
    ON workflows (owner_id, created_at DESC, id DESC) WHERE deleted_at IS NULL;
-- 全部列表(admin):时间倒序。
CREATE INDEX IF NOT EXISTS idx_workflows_created
    ON workflows (created_at DESC, id DESC) WHERE deleted_at IS NULL;
-- app 反查(某 app 下的 workflow)。
CREATE INDEX IF NOT EXISTS idx_workflows_app_id
    ON workflows (app_id);

CREATE TABLE IF NOT EXISTS workflow_versions (
    id            BIGSERIAL    PRIMARY KEY,
    workflow_id   BIGINT       NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
    version       INTEGER      NOT NULL,
    status        VARCHAR(16)  NOT NULL DEFAULT 'draft',
    dsl           JSONB        NOT NULL DEFAULT '{}'::jsonb,
    created_by    BIGINT       NOT NULL REFERENCES users(id),
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT chk_wf_versions_status CHECK (status IN ('draft', 'active', 'archived')),
    CONSTRAINT uq_wf_versions_workflow_version UNIQUE (workflow_id, version)
);

-- 按 workflow 列版本(倒序)。
CREATE INDEX IF NOT EXISTS idx_wf_versions_workflow
    ON workflow_versions (workflow_id, version DESC);
-- 按 status 过滤(查 active 版本)。
CREATE INDEX IF NOT EXISTS idx_wf_versions_status
    ON workflow_versions (workflow_id, status) WHERE status = 'active';

CREATE TABLE IF NOT EXISTS workflow_runs (
    id            UUID         PRIMARY KEY,
    workflow_id   BIGINT       NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
    version       INTEGER      NOT NULL,
    status        VARCHAR(16)  NOT NULL DEFAULT 'running',
    inputs        JSONB        NOT NULL DEFAULT '{}'::jsonb,
    outputs       JSONB        NOT NULL DEFAULT '{}'::jsonb,
    error_code    VARCHAR(64)  NULL,
    error_msg     TEXT         NOT NULL DEFAULT '',
    started_at    TIMESTAMPTZ  NOT NULL DEFAULT now(),
    finished_at   TIMESTAMPTZ  NULL,
    duration_ms   INTEGER      NOT NULL DEFAULT 0,
    CONSTRAINT chk_wf_runs_status CHECK (status IN ('running', 'succeeded', 'failed', 'canceled'))
);

-- 按 workflow 列运行(倒序,keyset 分页主路径)。
CREATE INDEX IF NOT EXISTS idx_wf_runs_workflow_started
    ON workflow_runs (workflow_id, started_at DESC, id DESC);
-- 按 status 过滤(查 running)。
CREATE INDEX IF NOT EXISTS idx_wf_runs_status
    ON workflow_runs (status) WHERE status = 'running';

CREATE TABLE IF NOT EXISTS workflow_run_steps (
    id            BIGSERIAL    PRIMARY KEY,
    run_id        UUID         NOT NULL REFERENCES workflow_runs(id) ON DELETE CASCADE,
    node_id       VARCHAR(64)  NOT NULL,
    node_type     VARCHAR(32)  NOT NULL,
    step_index    INTEGER      NOT NULL,
    status        VARCHAR(16)  NOT NULL DEFAULT 'pending',
    inputs        JSONB        NOT NULL DEFAULT '{}'::jsonb,
    outputs       JSONB        NOT NULL DEFAULT '{}'::jsonb,
    error_code    VARCHAR(64)  NULL,
    error_msg     TEXT         NOT NULL DEFAULT '',
    started_at    TIMESTAMPTZ  NOT NULL DEFAULT now(),
    finished_at   TIMESTAMPTZ  NULL,
    CONSTRAINT chk_wf_steps_status CHECK (status IN ('pending', 'running', 'succeeded', 'failed', 'skipped')),
    CONSTRAINT chk_wf_steps_node_type CHECK (node_type IN ('start', 'end', 'llm', 'retrieval', 'http', 'if_else', 'variable_assigner', 'code'))
);

-- 按 run 列步骤(正序,执行顺序)。
CREATE INDEX IF NOT EXISTS idx_wf_steps_run_index
    ON workflow_run_steps (run_id, step_index ASC);
