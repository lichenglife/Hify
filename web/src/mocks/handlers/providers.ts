import { http } from 'msw'
import { providers, providerModels } from '../fixtures/providers'
import { page, ok, created, noContent, err } from './_util'

export const providersHandlers = [
  http.get('/api/model-providers', () => ok(page(providers, 1, 50))),
  http.post('/api/model-providers', async ({ request }) => {
    const body = await request.json() as { name: string; kind: string }
    if (providers.some((p) => p.name === body.name)) return err('conflict', '名称已存在', 409)
    return created({ id: Date.now(), name: body.name, kind: body.kind || 'openai-compatible', base_url: '', api_key_hint: 'sk-***new1', enabled: true, model_count: 0, created_at: new Date().toISOString() })
  }),
  http.get('/api/model-providers/:id', ({ params }) => {
    const p = providers.find((x) => x.id === Number(params.id))
    if (!p) return err('provider_not_found', 'not found', 404)
    return ok({ ...p, models: providerModels.filter((m) => m.provider_id === p.id) })
  }),
  http.patch('/api/model-providers/:id', async ({ params, request }) => {
    const body = await request.json() as Partial<{ base_url: string; api_key: string; enabled: boolean }>
    const p = providers.find((x) => x.id === Number(params.id))!
    return ok({ ...p, ...body, api_key_hint: body.api_key ? 'sk-***upd9' : p.api_key_hint })
  }),
  http.delete('/api/model-providers/:id', () => noContent()),
  http.post('/api/model-providers/:id/test', async () => {
    await new Promise((r) => setTimeout(r, 500))
    return ok({ ok: true, latency_ms: 412 })
  }),
  http.get('/api/model-providers/:id/models', ({ params }) => ok({ items: providerModels.filter((m) => m.provider_id === Number(params.id)) })),
  http.post('/api/model-providers/:id/models', async ({ request }) => {
    const body = await request.json() as { name: string; kind: 'llm' | 'embedding'; embedding_dim?: number; context_window?: number }
    return created({ id: Date.now(), provider_id: 1, name: body.name, kind: body.kind, embedding_dim: body.embedding_dim ?? null, context_window: body.context_window ?? null, enabled: true, is_default: false })
  }),
  http.patch('/api/model-providers/:id/models/:modelId', async ({ params, request }) => {
    const body = await request.json() as Partial<{ enabled: boolean; is_default: boolean; context_window: number }>
    const m = providerModels.find((x) => x.id === Number(params.modelId))!
    return ok({ ...m, ...body })
  }),
  http.delete('/api/model-providers/:id/models/:modelId', () => noContent()),
]
