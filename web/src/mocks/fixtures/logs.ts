// web/src/mocks/fixtures/logs.ts
import type { Message } from '../../api/conversations'
export const logs: Message[] = [
  { id: 'log1', conversation_id: 101, app_id: 1, user_id: 1, role: 'user', content: 'Hify 是什么?', tokens: { prompt: 8, completion: 0 }, latency_ms: 0, created_at: '2026-07-01T00:55:00Z' },
  { id: 'log2', conversation_id: 101, app_id: 1, user_id: 1, role: 'assistant', content: 'Hify 是团队内部 AI Agent 平台...', tokens: { prompt: 12, completion: 30 }, latency_ms: 820, cost: 0.001, created_at: '2026-07-01T01:00:00Z' },
  { id: 'log3', conversation_id: 102, app_id: 1, user_id: 2, role: 'assistant', content: '', tokens: { prompt: 10, completion: 0 }, latency_ms: 5000, error_code: 'llm_timeout', created_at: '2026-07-01T01:30:00Z' },
]
