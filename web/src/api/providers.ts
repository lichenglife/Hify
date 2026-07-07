// 模型供应商域 API 封装。字段严格对齐后端 dto.go + docs/dev/stage0-api-contracts.md §5。
// 后端 type 枚举:openai_compat / anthropic / gemini(Ollama 走 openai_compat,不单列)。
// 后端 capability 枚举:llm / embedding。
import client from './client'

export type ProviderType = 'openai_compat' | 'anthropic' | 'gemini'
export type ModelCapability = 'llm' | 'embedding'

export interface ModelProvider {
  id: number
  name: string
  type: ProviderType
  base_url: string
  api_key_hint: string
  enabled: boolean
  created_at: string
}

export interface ProviderListItem extends ModelProvider {
  model_count: number
}

export interface ProviderModel {
  id: number
  provider_id: number
  model_name: string
  capability: ModelCapability
  embedding_dim?: number | null
  context_window?: number | null
  enabled: boolean
  is_default: boolean
}

export interface ProviderDetail extends ModelProvider {
  models: ProviderModel[]
}

export interface CreateProviderReq {
  name: string
  type: ProviderType
  base_url: string
  api_key: string
  enabled?: boolean
}

export interface UpdateProviderReq {
  base_url?: string
  api_key?: string
  enabled?: boolean
}

export interface CreateProviderModelReq {
  model_name: string
  capability: ModelCapability
  embedding_dim?: number
  context_window?: number
  is_default?: boolean
  enabled?: boolean
}

export interface UpdateProviderModelReq {
  enabled?: boolean
  is_default?: boolean
  context_window?: number
}

export interface ProviderTestResult {
  ok: boolean
  latency_ms?: number
  error?: { code: string; message: string }
}

// ── 供应商 ───────────────────────────────────────────────────────

export async function listProviders(): Promise<ProviderListItem[]> {
  const resp = await client.get<{ items: ProviderListItem[] }>('/model-providers')
  return resp.data.items
}

export async function getProvider(id: number): Promise<ProviderDetail> {
  const resp = await client.get<ProviderDetail>(`/model-providers/${id}`)
  return resp.data
}

export async function createProvider(req: CreateProviderReq): Promise<ModelProvider> {
  const resp = await client.post<ModelProvider>('/model-providers', req)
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

// ── provider 下挂 model ──────────────────────────────────────────

export async function listProviderModels(providerId: number): Promise<ProviderModel[]> {
  const resp = await client.get<{ items: ProviderModel[] }>(`/model-providers/${providerId}/models`)
  return resp.data.items
}

export async function createProviderModel(
  providerId: number,
  req: CreateProviderModelReq,
): Promise<ProviderModel> {
  const resp = await client.post<ProviderModel>(`/model-providers/${providerId}/models`, req)
  return resp.data
}

export async function updateProviderModel(
  providerId: number,
  modelId: number,
  patch: UpdateProviderModelReq,
): Promise<ProviderModel> {
  const resp = await client.patch<ProviderModel>(`/model-providers/${providerId}/models/${modelId}`, patch)
  return resp.data
}

export async function deleteProviderModel(providerId: number, modelId: number): Promise<void> {
  await client.delete(`/model-providers/${providerId}/models/${modelId}`)
}
