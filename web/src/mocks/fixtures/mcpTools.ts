// web/src/mocks/fixtures/mcpTools.ts
import type { McpTool } from '../../api/mcpTools'
export const mcpTools: McpTool[] = [
  { id: 1, name: 'query_order', description: '查询订单状态', kind: 'builtin', enabled: true, schema: { type: 'object', properties: { order_id: { type: 'string' } }, required: ['order_id'] }, created_at: '2026-06-25T01:00:00Z' },
  { id: 2, name: 'web_search', description: '联网搜索', kind: 'mcp', enabled: true, schema: { type: 'object', properties: { q: { type: 'string' } }, required: ['q'] }, created_at: '2026-06-26T02:00:00Z' },
  { id: 3, name: 'send_email', description: '发送邮件', kind: 'openapi', enabled: false, schema: { type: 'object', properties: { to: { type: 'string' }, subject: { type: 'string' } }, required: ['to', 'subject'] }, created_at: '2026-06-27T03:00:00Z' },
]
