// MCP 工具域 API 封装。对齐后端 internal/mcp(两层:mcp-servers + mcp_tools)。
// server 配置 admin-only;工具发现/调用 admin。
import client from './client'

// ── MCP server ───────────────────────────────────────────────────

export type Transport = 'sse' | 'http'

export interface McpServer {
  id: number; name: string; transport: string; url: string
  enabled: boolean; owner_id: number; created_at: string
}

export interface CreateMcpServerReq {
  name: string; transport: Transport; url: string; enabled?: boolean
}

export interface UpdateMcpServerReq {
  transport?: Transport; url?: string; enabled?: boolean
}

// ── MCP tool(从 server 发现)─────────────────────────────────────

export interface McpTool {
  id: number; server_id: number; server_name: string
  name: string; description: string
  input_schema: Record<string, unknown>; enabled: boolean; discovered_at: string
}

export interface CallToolResp {
  result: string; is_error: boolean
}

// ── server CRUD ──────────────────────────────────────────────────

export async function listMcpServers(): Promise<{ items: McpServer[] }> {
  const resp = await client.get<{ items: McpServer[] }>('/mcp-servers')
  return resp.data
}

export async function createMcpServer(req: CreateMcpServerReq): Promise<McpServer> {
  const resp = await client.post<McpServer>('/mcp-servers', req)
  return resp.data
}

export async function getMcpServer(id: number): Promise<McpServer> {
  const resp = await client.get<McpServer>(`/mcp-servers/${id}`)
  return resp.data
}

export async function updateMcpServer(id: number, patch: UpdateMcpServerReq): Promise<McpServer> {
  const resp = await client.patch<McpServer>(`/mcp-servers/${id}`, patch)
  return resp.data
}

export async function deleteMcpServer(id: number): Promise<void> {
  await client.delete(`/mcp-servers/${id}`)
}

// ── 工具发现 + 列表 + 启停 ───────────────────────────────────────

export async function discoverTools(serverId: number): Promise<{ items: McpTool[] }> {
  const resp = await client.post<{ items: McpTool[] }>(`/mcp-servers/${serverId}/discover`)
  return resp.data
}

export async function listMcpTools(serverId: number): Promise<{ items: McpTool[] }> {
  const resp = await client.get<{ items: McpTool[] }>(`/mcp-servers/${serverId}/tools`)
  return resp.data
}

export async function toggleMcpTool(serverId: number, toolId: number, enabled: boolean): Promise<void> {
  await client.patch(`/mcp-servers/${serverId}/tools/${toolId}`, { enabled })
}

// ── 工具调用(调试 debug)─────────────────────────────────────────

export async function callMcpTool(serverId: number, toolId: number, args: Record<string, unknown>): Promise<CallToolResp> {
  const resp = await client.post<CallToolResp>(`/mcp-servers/${serverId}/tools/${toolId}/call`, { arguments: args })
  return resp.data
}
