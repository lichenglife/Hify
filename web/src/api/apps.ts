import client from './client'
import type { PageResp } from './users'
import type { StreamHandlers } from './sse'
import { streamPost } from './sse'
import type { McpTool } from './mcpTools'

export type AppType = 'chat' | 'agent' | 'workflow'
export interface App {
  id: number; name: string; type: AppType; description: string
  owner_id: number; provider_model_id: number | null
  system_prompt: string; config: Record<string, unknown>
  published: boolean; created_at: string; provider_model_name?: string
}
export interface CreateAppReq {
  name: string; type: AppType; description?: string; provider_model_id?: number
  system_prompt?: string; config?: Record<string, unknown>
}
export type UpdateAppReq = Partial<CreateAppReq> & { published?: boolean }
export interface AgentConfig {
  max_iterations: number; tool_ids: number[]; dataset_ids: number[]
  temperature?: number; top_p?: number
}
export interface AppPreviewReq {
  messages: { role: 'user' | 'assistant' | 'system'; content: string }[]
  system_prompt_override?: string; config_override?: Record<string, unknown>; dataset_ids?: number[]
}

export async function listApps(params: { page?: number; page_size?: number; type?: AppType; q?: string } = {}): Promise<PageResp<App>> {
  const resp = await client.get<PageResp<App>>('/apps', { params })
  return resp.data
}
export async function createApp(req: CreateAppReq): Promise<App> {
  const resp = await client.post<App>('/apps', req)
  return resp.data
}
export async function getApp(id: number): Promise<App> {
  const resp = await client.get<App>(`/apps/${id}`)
  return resp.data
}
export async function updateApp(id: number, patch: UpdateAppReq): Promise<App> {
  const resp = await client.patch<App>(`/apps/${id}`, patch)
  return resp.data
}
export async function deleteApp(id: number): Promise<void> {
  await client.delete(`/apps/${id}`)
}
// 应用绑定知识库(MVP-APP-003)
export async function getAppDatasets(id: number): Promise<number[]> {
  const resp = await client.get<{ dataset_ids: number[] }>(`/apps/${id}/datasets`)
  return resp.data.dataset_ids ?? []
}
export async function setAppDatasets(id: number, datasetIds: number[]): Promise<void> {
  await client.put(`/apps/${id}/datasets`, { dataset_ids: datasetIds })
}
export async function publishApp(id: number): Promise<App> {
  const resp = await client.post<App>(`/apps/${id}/publish`)
  return resp.data
}
export async function copyApp(id: number, req: { name: string }): Promise<App> {
  const resp = await client.post<App>(`/apps/${id}/copy`, req)
  return resp.data
}
export async function getAgentConfig(id: number): Promise<AgentConfig> {
  const resp = await client.get<AgentConfig>(`/apps/${id}/agent-config`)
  return resp.data
}
export async function putAgentConfig(id: number, cfg: AgentConfig): Promise<AgentConfig> {
  const resp = await client.put<AgentConfig>(`/apps/${id}/agent-config`, cfg)
  return resp.data
}
export async function getAppTools(id: number): Promise<McpTool[]> {
  const resp = await client.get<{ items: McpTool[] }>(`/apps/${id}/tools`)
  return resp.data.items
}
export async function putAppTools(id: number, req: { tool_ids: number[] }): Promise<void> {
  await client.put(`/apps/${id}/tools`, req)
}
export function previewStream(id: number, req: AppPreviewReq, handlers: StreamHandlers): AbortController {
  return streamPost(`/apps/${id}/preview/stream`, req, handlers)
}
