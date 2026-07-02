// web/src/mocks/fixtures/auth.ts
import type { User } from '../../api/auth'

export const adminUser: User = {
  id: 1, username: 'admin', role: 'admin', disabled: false, created_at: '2026-06-15T01:00:00Z',
}
export const normalUser: User = {
  id: 2, username: 'alice', role: 'user', disabled: false, created_at: '2026-06-20T03:00:00Z',
}

export function loginRespFor(username: string) {
  const user = username === 'alice' ? normalUser : adminUser
  return {
    access_token: `mock.${user.id}.${user.username}`,
    token_type: 'Bearer',
    expires_in: 86400,
    user,
  }
}
