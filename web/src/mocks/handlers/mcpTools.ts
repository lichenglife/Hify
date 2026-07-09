import { http } from 'msw'
import { mcpServers, mcpTools } from '../fixtures/mcpTools'
import { ok, created, noContent } from './_util'

// 对齐后端 internal/mcp(server + tools 两层)。
export const mcpToolsHandlers = [
  // ── server CRUD ──────────────────────────────────────────────
  http.get('/api/mcp-servers', () => ok({ items: mcpServers })),
  http.post('/api/mcp-servers', async ({ request }) => {
    const body = await request.json() as { name: string; transport: string; url: string; enabled?: boolean }
    const s = { id: Date.now(), name: body.name, transport: body.transport, url: body.url, enabled: body.enabled ?? true, owner_id: 1, created_at: new Date().toISOString() }
    return created(s)
  }),
  http.patch('/api/mcp-servers/:id', async ({ params, request }) => {
    const body = await request.json() as Partial<{ enabled: boolean; url: string }>
    return ok({ ...mcpServers.find((s) => s.id === Number(params.id))!, ...body })
  }),
  http.delete('/api/mcp-servers/:id', () => noContent()),

  // ── 工具发现 + 列表 + 启停 ────────────────────────────────────
  http.post('/api/mcp-servers/:id/discover', ({ params }) => {
    const sid = Number(params.id)
    return ok({ items: mcpTools[sid] || [] })
  }),
  http.get('/api/mcp-servers/:id/tools', ({ params }) => {
    const sid = Number(params.id)
    return ok({ items: mcpTools[sid] || [] })
  }),
  http.patch('/api/mcp-servers/:id/tools/:tool_id', async ({ request }) => {
    const body = await request.json() as { enabled: boolean }
    return ok({ ...({} as object), enabled: body.enabled })
  }),

  // ── 工具调用(调试)──────────────────────────────────────────
  http.post('/api/mcp-servers/:id/tools/:tool_id/call', async ({ request }) => {
    const body = await request.json() as { arguments: Record<string, unknown> }
    return ok({ result: `(mock)调用成功,参数: ${JSON.stringify(body.arguments)}`, is_error: false })
  }),
]
