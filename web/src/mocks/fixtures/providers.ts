// web/src/mocks/fixtures/providers.ts
import type { ProviderListItem, ProviderModel } from '../../api/providers'

export const providers: ProviderListItem[] = [
  { id: 1, name: 'OpenAI 生产', kind: 'openai-compatible', base_url: 'https://api.openai.com/v1', api_key_hint: 'sk-***a1b2', enabled: true, model_count: 2, created_at: '2026-06-16T02:00:00Z' },
  { id: 2, name: 'DeepSeek', kind: 'openai-compatible', base_url: 'https://api.deepseek.com/v1', api_key_hint: 'sk-***c3d4', enabled: true, model_count: 1, created_at: '2026-06-18T05:00:00Z' },
  { id: 3, name: '通义千问', kind: 'openai-compatible', base_url: 'https://dashscope.aliyuncs.com/compatible-mode/v1', api_key_hint: 'sk-***e5f6', enabled: false, model_count: 1, created_at: '2026-06-22T07:00:00Z' },
]

export const providerModels: ProviderModel[] = [
  { id: 11, provider_id: 1, name: 'gpt-4o-mini', kind: 'llm', context_window: 128000, enabled: true, is_default: true },
  { id: 12, provider_id: 1, name: 'text-embedding-3-small', kind: 'embedding', embedding_dim: 1536, enabled: true, is_default: true },
  { id: 21, provider_id: 2, name: 'deepseek-chat', kind: 'llm', context_window: 64000, enabled: true, is_default: true },
  { id: 31, provider_id: 3, name: 'qwen-plus', kind: 'llm', context_window: 128000, enabled: false, is_default: false },
]
