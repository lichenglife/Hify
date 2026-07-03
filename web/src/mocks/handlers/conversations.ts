import { http } from 'msw'
import { conversations, messages, cannedReply } from '../fixtures/conversations'
import { keyset, ok, created, noContent, sseStream } from './_util'

export const conversationsHandlers = [
  http.get('/api/conversations', ({ request }) => {
    const url = new URL(request.url)
    let list = conversations
    if (url.searchParams.get('app_id')) list = conversations.filter((c) => c.app_id === Number(url.searchParams.get('app_id')))
    return ok(keyset(list, 50, url.searchParams.get('cursor') ?? undefined))
  }),
  http.post('/api/apps/:id/conversations', async ({ params, request }) => {
    const body = await request.json() as { title?: string }
    return created({ id: Date.now(), app_id: Number(params.id), user_id: 1, title: body.title ?? null, pinned: false, message_count: 0, last_message_at: null, created_at: new Date().toISOString() })
  }),
  http.get('/api/conversations/:id', ({ params }) => ok(conversations.find((c) => c.id === Number(params.id))!)),
  http.patch('/api/conversations/:id', async ({ params, request }) => {
    const body = await request.json() as Partial<{ title: string; pinned: boolean }>
    return ok({ ...conversations.find((c) => c.id === Number(params.id))!, ...body })
  }),
  http.delete('/api/conversations/:id', () => noContent()),
  http.get('/api/conversations/:id/messages', ({ params, request }) => {
    const url = new URL(request.url)
    const list = messages[Number(params.id)] ?? []
    return ok(keyset(list, Number(url.searchParams.get('limit') ?? 50), url.searchParams.get('cursor') ?? undefined))
  }),
  http.post('/api/conversations/:id/chat/stream', () => sseStream({ text: cannedReply, messageId: Date.now() })),
  http.post('/api/conversations/:id/regenerate/stream', () => sseStream({ text: cannedReply, messageId: Date.now() })),
  http.post('/api/conversations/:id/stop', () => noContent()),
]
