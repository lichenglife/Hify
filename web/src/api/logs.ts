// 日志 API(MVP-LOG-001)。对齐后端 GET /api/logs/messages。
import client from './client'

export interface LogEntry {
  id: number; conversation_id: number; app_id: number; user_id: number
  role: string; content: string
  tokens?: { prompt: number; completion: number }
  latency_ms: number; error_code?: string; created_at: string
}

interface LogListResp { items: LogEntry[]; next_cursor?: string; has_more: boolean }

export async function listLogs(params: { app_id?: number; limit?: number; cursor?: string } = {}): Promise<LogListResp> {
  const resp = await client.get<LogListResp>('/logs/messages', { params })
  return resp.data
}
