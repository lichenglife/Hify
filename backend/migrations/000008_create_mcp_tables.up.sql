-- 000008_create_mcp_tables.up.sql
-- MCP 域两张表(设计 docs/dev/mcp-module-design.md)。
--   mcp_servers : MCP server 连接配置(admin 管理)。业务主表,软删除。
--   mcp_tools   : 从 server 发现的工具(缓存)。配置数据,硬删 + CASCADE。
--
-- 关键决策:
--   * transport 枚举:sse / http(MCP 传输;stdio 二期,需子进程管理)。
--   * mcp_tools.input_schema JSONB:工具参数 schema(MCP 协议返回,LLM FC 用)。
--   * (server_id, name) 唯一:同一 server 工具名唯一。
--   * mcp_tools 是 server 的缓存:server 删 -> tools CASCADE 删;重新发现工具时 upsert。
--   * enabled:mcp_tools 可单独启停(admin 发现某工具有问题,禁用而不删 server)。

CREATE TABLE IF NOT EXISTS mcp_servers (
    id           BIGSERIAL    PRIMARY KEY,
    name         VARCHAR(64)  NOT NULL,
    transport    VARCHAR(16)  NOT NULL DEFAULT 'sse',
    url          VARCHAR(512) NOT NULL,
    enabled      BOOLEAN      NOT NULL DEFAULT TRUE,
    owner_id     BIGINT       NOT NULL REFERENCES users(id),
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at   TIMESTAMPTZ  NULL,
    CONSTRAINT chk_mcp_servers_transport CHECK (transport IN ('sse', 'http')),
    CONSTRAINT uq_mcp_servers_name UNIQUE (name)
);

-- 列表:owner 过滤 + 时间倒序(部分索引,仅未软删)。
CREATE INDEX IF NOT EXISTS idx_mcp_servers_owner_created
    ON mcp_servers (owner_id, created_at DESC, id DESC) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS mcp_tools (
    id            BIGSERIAL    PRIMARY KEY,
    server_id     BIGINT       NOT NULL REFERENCES mcp_servers(id) ON DELETE CASCADE,
    name          VARCHAR(128) NOT NULL,
    description   TEXT         NOT NULL DEFAULT '',
    input_schema  JSONB        NOT NULL DEFAULT '{}'::jsonb,
    enabled       BOOLEAN      NOT NULL DEFAULT TRUE,
    discovered_at TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT uq_mcp_tools_server_name UNIQUE (server_id, name)
);

-- 按 server 列工具(发现/调用时用)。
CREATE INDEX IF NOT EXISTS idx_mcp_tools_server
    ON mcp_tools (server_id);
-- 按 enabled 过滤(agent 只取启用的工具)。
CREATE INDEX IF NOT EXISTS idx_mcp_tools_enabled
    ON mcp_tools (server_id, enabled) WHERE enabled = TRUE;
