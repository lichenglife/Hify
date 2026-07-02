import client from './client'
import type { PageResp } from './users'

export interface ApiKey {
  id: number; name: string; prefix: string; enabled: boolean
  user_id: number; expires_at: string | null; created_at: string
}
export interface CreateApiKeyReq { name: string; scope?: { app_ids?: number[] }; expires_at?: string }
export interface CreateApiKeyResp extends ApiKey { secret: string }

export async function listApiKeys(params: { user_id?: number } = {}): Promise<PageResp<ApiKey>> {
  const resp = await client.get<PageResp<ApiKey>>('/api-keys', { params })
  return resp.data
}
export async function createApiKey(req: CreateApiKeyReq): Promise<CreateApiKeyResp> {
  const resp = await client.post<CreateApiKeyResp>('/api-keys', req)
  return resp.data
}
export async function deleteApiKey(id: number): Promise<void> {
  await client.delete(`/api-keys/${id}`)
}
