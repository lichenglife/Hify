import client from './client'
import type { PageResp } from './users'

export type ToolKind = 'builtin' | 'mcp' | 'openapi'
export interface McpTool {
  id: number; name: string; description: string; kind: ToolKind; enabled: boolean
  schema: Record<string, unknown>; auth_config?: Record<string, unknown>; created_at: string
}
export interface CreateMcpToolReq {
  name: string; description?: string; kind: ToolKind
  schema: Record<string, unknown>; auth_config?: Record<string, unknown>
}

export async function listMcpTools(params: { page?: number; page_size?: number } = {}): Promise<PageResp<McpTool>> {
  const resp = await client.get<PageResp<McpTool>>('/mcp-tools', { params })
  return resp.data
}
export async function createMcpTool(req: CreateMcpToolReq): Promise<McpTool> {
  const resp = await client.post<McpTool>('/mcp-tools', req)
  return resp.data
}
export async function getMcpTool(id: number): Promise<McpTool> {
  const resp = await client.get<McpTool>(`/mcp-tools/${id}`)
  return resp.data
}
export async function updateMcpTool(id: number, patch: Partial<CreateMcpToolReq> & { enabled?: boolean }): Promise<McpTool> {
  const resp = await client.patch<McpTool>(`/mcp-tools/${id}`, patch)
  return resp.data
}
export async function deleteMcpTool(id: number): Promise<void> {
  await client.delete(`/mcp-tools/${id}`)
}
export async function invokeMcpTool(id: number, req: { args: Record<string, unknown> }): Promise<{ result: unknown }> {
  const resp = await client.post<{ result: unknown }>(`/mcp-tools/${id}/invoke`, req)
  return resp.data
}
