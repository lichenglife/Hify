import { http, HttpResponse } from 'msw'
import { apps, agentConfigs } from '../fixtures/apps'
import { page, ok, created, noContent, err, sseStream } from './_util'

export const appsHandlers = [
  http.get('/api/apps', ({ request }) => {
    const url = new URL(request.url)
    const t = url.searchParams.get('type')
    let list = apps
    if (t) list = apps.filter((a) => a.type === t)
    return ok(page(list, Number(url.searchParams.get('page') ?? 1), 20))
  }),
  http.post('/api/apps', async ({ request }) => {
    const body = await request.json() as { name: string; type: 'chat' | 'agent' | 'workflow' }
    return created({ id: Date.now(), name: body.name, type: body.type, description: '', owner_id: 1, provider_model_id: null, system_prompt: '', config: {}, published: false, created_at: new Date().toISOString() })
  }),
  http.get('/api/apps/:id', ({ params }) => {
    const a = apps.find((x) => x.id === Number(params.id))
    return a ? ok(a) : err('app_not_found', 'not found', 404)
  }),
  http.patch('/api/apps/:id', async ({ params, request }) => {
    const body = await request.json() as Record<string, unknown>
    const a = apps.find((x) => x.id === Number(params.id))!
    return ok({ ...a, ...body })
  }),
  http.delete('/api/apps/:id', () => noContent()),
  http.post('/api/apps/:id/publish', ({ params }) => ok({ ...apps.find((a) => a.id === Number(params.id))!, published: true })),
  http.post('/api/apps/:id/copy', async ({ request }) => {
    const body = await request.json() as { name: string }
    return created({ ...apps[0], id: Date.now(), name: body.name, published: false })
  }),
  http.get('/api/apps/:id/agent-config', ({ params }) => ok(agentConfigs[Number(params.id)] ?? { max_iterations: 6, tool_ids: [], dataset_ids: [], temperature: 0.7, top_p: 0.9 })),
  http.put('/api/apps/:id/agent-config', async ({ request }) => ok(await request.json())),
  http.get('/api/apps/:id/tools', () => ok({ items: [] })),
  http.put('/api/apps/:id/tools', () => new HttpResponse(null, { status: 200 })),
  http.post('/api/apps/:id/preview/stream', () => sseStream({ text: '这是 Prompt 调试的模拟输出。' })),
]
