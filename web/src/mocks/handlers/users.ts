import { http } from 'msw'
import { users } from '../fixtures/users'
import { page, ok, created, noContent, err } from './_util'

export const usersHandlers = [
  http.get('/api/users', ({ request }) => {
    const url = new URL(request.url)
    return ok(page(users, Number(url.searchParams.get('page') ?? 1), Number(url.searchParams.get('page_size') ?? 20)))
  }),
  http.post('/api/users', async ({ request }) => {
    const body = await request.json() as { username: string; password: string; role: 'admin' | 'user' }
    if (users.some((u) => u.username === body.username)) return err('conflict', '用户名已存在', 409)
    const u = { id: Date.now(), username: body.username, role: body.role, disabled: false, created_at: new Date().toISOString() }
    return created(u)
  }),
  http.patch('/api/users/:id', async ({ params, request }) => {
    const body = await request.json() as Partial<{ role: 'admin' | 'user'; disabled: boolean }>
    const u = users.find((x) => x.id === Number(params.id))!
    return ok({ ...u, ...body })
  }),
  http.delete('/api/users/:id', () => noContent()),
  http.post('/api/users/:id/reset-password', () => noContent()),
]
