-- 000008_create_mcp_tables.down.sql
-- 回退 MCP 域两张表。

DROP INDEX IF EXISTS idx_mcp_tools_enabled;
DROP INDEX IF EXISTS idx_mcp_tools_server;
DROP TABLE IF EXISTS mcp_tools;

DROP INDEX IF EXISTS idx_mcp_servers_owner_created;
DROP TABLE IF EXISTS mcp_servers;
