import { http } from 'msw'
import { apiKeys } from '../fixtures/apiKeys'
import { page, ok, created, noContent } from './_util'

export const apiKeysHandlers = [
  http.get('/api/api-keys', () => ok(page(apiKeys, 1, 50))),
  http.post('/api/api-keys', async ({ request }) => {
    const body = await request.json() as { name: string }
    const k = { id: Date.now(), name: body.name, prefix: 'hify_new1', enabled: true, user_id: 1, expires_at: null, created_at: new Date().toISOString(), secret: 'hify_live_' + Math.random().toString(36).slice(2, 18) }
    return created(k)
  }),
  http.delete('/api/api-keys/:id', () => noContent()),
]
