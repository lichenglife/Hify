import { HttpResponse } from 'msw'

export function page<T>(items: T[], page = 1, page_size = 20) {
  const start = (page - 1) * page_size
  return { items: items.slice(start, start + page_size), total: items.length, page, page_size }
}

export function keyset<T>(items: T[], limit = 50, cursor?: string) {
  const start = cursor ? Number(cursor) : 0
  const batch = items.slice(start, start + limit)
  const next = start + limit < items.length ? String(start + limit) : null
  return { items: batch, next_cursor: next, has_more: next !== null }
}

export function ok(body: unknown) { return HttpResponse.json(body as Record<string, unknown>) }
export function created(body: unknown) { return HttpResponse.json(body as Record<string, unknown>, { status: 201 }) }
export function noContent() { return new HttpResponse(null, { status: 204 }) }
export function err(code: string, message: string, status: number) {
  return HttpResponse.json({ error: { code, message } }, { status })
}

export function sseStream(opts: {
  text: string
  messageId?: number
  onToken?: () => void
}): Response {
  const encoder = new TextEncoder()
  const stream = new ReadableStream({
    async start(controller) {
      const chunks = opts.text.split('')
      for (const ch of chunks) {
        controller.enqueue(encoder.encode(`event: message\ndata: ${JSON.stringify({ delta: ch, message_id: opts.messageId })}\n\n`))
        await new Promise((r) => setTimeout(r, 25))
      }
      controller.enqueue(encoder.encode(`event: done\ndata: ${JSON.stringify({ message_id: opts.messageId ?? 0, tokens: { prompt: 10, completion: chunks.length } })}\n\n`))
      controller.close()
    },
  })
  return new HttpResponse(stream, { headers: { 'Content-Type': 'text/event-stream', 'Cache-Control': 'no-cache', 'Connection': 'keep-alive' } })
}
