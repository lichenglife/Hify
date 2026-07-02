// web/src/mocks/fixtures/apiKeys.ts
import type { ApiKey } from '../../api/apiKeys'
export const apiKeys: ApiKey[] = [
  { id: 1, name: '内部集成-生产', prefix: 'hify_a1b2', enabled: true, user_id: 1, expires_at: null, created_at: '2026-06-19T02:00:00Z' },
  { id: 2, name: '报表系统', prefix: 'hify_c3d4', enabled: true, user_id: 1, expires_at: '2026-12-31T00:00:00Z', created_at: '2026-06-21T06:00:00Z' },
  { id: 3, name: '测试用', prefix: 'hify_e5f6', enabled: false, user_id: 2, expires_at: null, created_at: '2026-06-26T09:00:00Z' },
]
