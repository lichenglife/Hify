// web/src/mocks/fixtures/mcpTools.ts
import type { McpServer, McpTool } from '../../api/mcpTools'

export const mcpServers: McpServer[] = [
  { id: 1, name: 'order-service', transport: 'sse', url: 'http://localhost:9001/sse', enabled: true, owner_id: 1, created_at: '2026-07-09T10:00:00Z' },
  { id: 2, name: 'ticket-service', transport: 'sse', url: 'http://localhost:9002/sse', enabled: true, owner_id: 1, created_at: '2026-07-09T10:00:00Z' },
]

export const mcpTools: Record<number, McpTool[]> = {
  1: [
    { id: 11, server_id: 1, server_name: 'order-service', name: 'query_order', description: '查询订单状态、金额、物流', input_schema: { type: 'object', properties: { order_id: { type: 'string', description: '订单号' } }, required: ['order_id'] }, enabled: true, discovered_at: '2026-07-09T10:00:00Z' },
    { id: 12, server_id: 1, server_name: 'order-service', name: 'refund_order', description: '发起订单退款', input_schema: { type: 'object', properties: { order_id: { type: 'string' }, reason: { type: 'string', description: '退款原因' } }, required: ['order_id', 'reason'] }, enabled: true, discovered_at: '2026-07-09T10:00:00Z' },
  ],
  2: [
    { id: 21, server_id: 2, server_name: 'ticket-service', name: 'create_ticket', description: '创建客服工单', input_schema: { type: 'object', properties: { title: { type: 'string' }, description: { type: 'string' }, priority: { type: 'string' } }, required: ['title', 'description', 'priority'] }, enabled: true, discovered_at: '2026-07-09T10:00:00Z' },
    { id: 22, server_id: 2, server_name: 'ticket-service', name: 'query_ticket', description: '查询工单状态', input_schema: { type: 'object', properties: { ticket_id: { type: 'string' } }, required: ['ticket_id'] }, enabled: true, discovered_at: '2026-07-09T10:00:00Z' },
  ],
}
