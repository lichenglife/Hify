-- 000009_create_agent_configs.up.sql
-- Agent 域 agent_configs 表(设计 docs/dev/agent-module-design.md)。
--   agent_configs : agent 配置(每 app 一条,app_id 唯一)。归 agent 域。
--
-- 关键决策:
--   * app_id 唯一(一对一,一个 agent app 一条配置)。
--   * tool_ids JSONB 数组:绑定的 MCP 工具 id 列表(不建 app_mcp_tools 关联表,简单够用,§2.3)。
--   * dataset_ids JSONB 数组:RAG 知识库(可选)。
--   * max_iterations 防死循环(默认 6,§2.1 FC loop 边界)。
--   * temperature/top_p 生成参数。

CREATE TABLE IF NOT EXISTS agent_configs (
    id              BIGSERIAL    PRIMARY KEY,
    app_id          BIGINT       NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
    max_iterations  INTEGER      NOT NULL DEFAULT 6,
    tool_ids        JSONB        NOT NULL DEFAULT '[]'::jsonb,
    dataset_ids     JSONB        NOT NULL DEFAULT '[]'::jsonb,
    temperature     REAL         NULL,
    top_p           REAL         NULL,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT uq_agent_configs_app_id UNIQUE (app_id),
    CONSTRAINT chk_agent_max_iter CHECK (max_iterations >= 1 AND max_iterations <= 20)
);

-- app 反查(agent app 加载配置主路径)。
CREATE INDEX IF NOT EXISTS idx_agent_configs_app_id
    ON agent_configs (app_id);
