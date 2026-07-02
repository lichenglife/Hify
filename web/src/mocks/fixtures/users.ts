// web/src/mocks/fixtures/users.ts
import type { User } from '../../api/users'
export const users: User[] = [
  { id: 1, username: 'admin', role: 'admin', disabled: false, created_at: '2026-06-15T01:00:00Z' },
  { id: 2, username: 'alice', role: 'user', disabled: false, created_at: '2026-06-20T03:00:00Z' },
  { id: 3, username: 'bob', role: 'user', disabled: false, created_at: '2026-06-25T08:30:00Z' },
  { id: 4, username: 'carol', role: 'user', disabled: true, created_at: '2026-06-28T10:00:00Z' },
]
