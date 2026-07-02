import client from './client'
import type { PageResp } from './users'

export type ProviderKind = 'openai-compatible' | 'anthropic' | 'gemini' | 'ollama'
export type ModelKind = 'llm' | 'embedding'

export interface ModelProvider {
  id: number; name: string; kind: ProviderKind; base_url: string
  api_key_hint: string; enabled: boolean; model_count: number; created_at: string
}
export interface ProviderModel {
  id: number; provider_id: number; name: string; kind: ModelKind
  context_window?: number; embedding_dim?: number | null
  enabled: boolean; is_default: boolean
}
export interface CreateProviderReq { name: string; kind: ProviderKind; base_url: string; api_key: string }
export interface UpdateProviderReq { base_url?: string; api_key?: string; enabled?: boolean }
export interface CreateProviderModelReq {
  name: string; kind: ModelKind; context_window?: number; embedding_dim?: number; is_default?: boolean
}
export interface ProviderTestResult {
  ok: boolean; latency_ms?: number; error?: { code: string; message: string }
}

export async function listProviders(): Promise<PageResp<ModelProvider>> {
  const resp = await client.get<PageResp<ModelProvider>>('/model-providers')
  return resp.data
}
export async function createProvider(req: CreateProviderReq): Promise<ModelProvider> {
  const resp = await client.post<ModelProvider>('/model-providers', req)
  return resp.data
}
export async function getProvider(id: number): Promise<ModelProvider & { models: ProviderModel[] }> {
  const resp = await client.get<ModelProvider & { models: ProviderModel[] }>(`/model-providers/${id}`)
  return resp.data
}
export async function updateProvider(id: number, patch: UpdateProviderReq): Promise<ModelProvider> {
  const resp = await client.patch<ModelProvider>(`/model-providers/${id}`, patch)
  return resp.data
}
export async function deleteProvider(id: number): Promise<void> {
  await client.delete(`/model-providers/${id}`)
}
export async function testProvider(id: number): Promise<ProviderTestResult> {
  const resp = await client.post<ProviderTestResult>(`/model-providers/${id}/test`)
  return resp.data
}
export async function listProviderModels(id: number): Promise<ProviderModel[]> {
  const resp = await client.get<{ items: ProviderModel[] }>(`/model-providers/${id}/models`)
  return resp.data.items
}
export async function createProviderModel(id: number, req: CreateProviderModelReq): Promise<ProviderModel> {
  const resp = await client.post<ProviderModel>(`/model-providers/${id}/models`, req)
  return resp.data
}
export async function updateProviderModel(
  id: number, modelId: number,
  patch: Partial<Pick<ProviderModel, 'enabled' | 'is_default' | 'context_window'>>,
): Promise<ProviderModel> {
  const resp = await client.patch<ProviderModel>(`/model-providers/${id}/models/${modelId}`, patch)
  return resp.data
}
export async function deleteProviderModel(id: number, modelId: number): Promise<void> {
  await client.delete(`/model-providers/${id}/models/${modelId}`)
}
