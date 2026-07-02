import { http } from 'msw'
import { logs } from '../fixtures/logs'
import { keyset, ok } from './_util'

export const logsHandlers = [
  http.get('/api/messages', ({ request }) => {
    const url = new URL(request.url)
    return ok(keyset(logs, 50, url.searchParams.get('cursor') ?? undefined))
  }),
]
