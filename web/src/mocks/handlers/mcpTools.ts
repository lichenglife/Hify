import { http } from 'msw'
import { mcpTools } from '../fixtures/mcpTools'
import { page, ok, created, noContent } from './_util'

export const mcpToolsHandlers = [
  http.get('/api/mcp-tools', () => ok(page(mcpTools, 1, 50))),
  http.post('/api/mcp-tools', async ({ request }) => {
    const body = await request.json() as { name: string; kind: 'builtin' | 'mcp' | 'openapi'; schema: Record<string, unknown> }
    return created({ id: Date.now(), name: body.name, description: '', kind: body.kind, enabled: true, schema: body.schema, created_at: new Date().toISOString() })
  }),
  http.get('/api/mcp-tools/:id', ({ params }) => ok(mcpTools.find((t) => t.id === Number(params.id))!)),
  http.patch('/api/mcp-tools/:id', async ({ params, request }) => {
    const body = await request.json() as Partial<{ enabled: boolean }>
    return ok({ ...mcpTools.find((t) => t.id === Number(params.id))!, ...body })
  }),
  http.delete('/api/mcp-tools/:id', () => noContent()),
  http.post('/api/mcp-tools/:id/invoke', async ({ request }) => {
    const body = await request.json() as { args: Record<string, unknown> }
    return ok({ result: { ok: true, args: body.args } })
  }),
]
