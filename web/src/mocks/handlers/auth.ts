import { http, HttpResponse } from 'msw'
import { loginRespFor, adminUser, normalUser } from '../fixtures/auth'
import { ok, err } from './_util'

export const authHandlers = [
  http.post('/api/auth/login', async ({ request }) => {
    const body = await request.json() as { username: string; password: string }
    if (!body.username || !body.password) return err('validation_failed', '字段缺失', 400)
    if (body.password.length < 6) return err('validation_failed', '密码长度 6-128', 400)
    if (!['admin', 'alice'].includes(body.username)) return err('invalid_credentials', '用户名或密码错误', 401)
    return ok(loginRespFor(body.username))
  }),
  http.post('/api/auth/logout', () => new HttpResponse(null, { status: 204 })),
  http.get('/api/me', ({ request }) => {
    const token = request.headers.get('Authorization') ?? ''
    const id = token.includes('admin') ? 1 : token.includes('alice') ? 2 : 1
    return ok(id === 2 ? normalUser : adminUser)
  }),
  http.patch('/api/me', async ({ request }) => {
    const body = await request.json() as { username?: string }
    return ok({ ...adminUser, username: body.username ?? adminUser.username })
  }),
  http.post('/api/auth/change-password', () => new HttpResponse(null, { status: 204 })),
]
