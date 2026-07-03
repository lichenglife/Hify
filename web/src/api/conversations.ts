import client from './client'
import type { StreamHandlers } from './sse'
import { streamPost } from './sse'

export interface KeysetResp<T> { items: T[]; next_cursor: string | null; has_more: boolean }

export interface Conversation {
  id: number; app_id: number; user_id: number
  title: string | null; last_message_at: string | null; created_at: string
  // 阶段0 后端 ConversationResp 不返回;可选保留供 mock/MVP 使用。
  pinned?: boolean; message_count?: number
}
export interface Message {
  id: number
  role: 'user' | 'assistant' | 'system' | 'tool'
  content: string
  tokens?: { prompt: number; completion: number }
  error_code?: string | null
  created_at: string
  // 阶段0 后端 MessageResp 不返回;可选保留供 logs 页(MVP)与 mock 使用。
  conversation_id?: number; app_id?: number; user_id?: number
  latency_ms?: number; cost?: number
}
export interface ChatStreamReq {
  content: string
  dataset_ids?: number[]
}

export async function listConversations(params: { app_id?: number; limit?: number; cursor?: string } = {}): Promise<KeysetResp<Conversation>> {
  const resp = await client.get<KeysetResp<Conversation>>('/conversations', { params })
  return resp.data
}
export async function createConversation(appId: number, req: { title?: string } = {}): Promise<Conversation> {
  const resp = await client.post<Conversation>(`/apps/${appId}/conversations`, req)
  return resp.data
}
export async function getConversation(id: number): Promise<Conversation> {
  const resp = await client.get<Conversation>(`/conversations/${id}`)
  return resp.data
}
export async function updateConversation(id: number, patch: { title?: string; pinned?: boolean }): Promise<Conversation> {
  const resp = await client.patch<Conversation>(`/conversations/${id}`, patch)
  return resp.data
}
export async function deleteConversation(id: number): Promise<void> {
  await client.delete(`/conversations/${id}`)
}
export async function listMessages(id: number, params: { limit?: number; cursor?: string } = {}): Promise<KeysetResp<Message>> {
  const resp = await client.get<KeysetResp<Message>>(`/conversations/${id}/messages`, { params })
  return resp.data
}
export function chatStream(id: number, req: ChatStreamReq, handlers: StreamHandlers): AbortController {
  return streamPost(`/conversations/${id}/chat/stream`, req, handlers)
}
export function regenerateStream(id: number, handlers: StreamHandlers): AbortController {
  return streamPost(`/conversations/${id}/regenerate/stream`, {}, handlers)
}
export async function stopConversation(id: number): Promise<void> {
  await client.post(`/conversations/${id}/stop`)
}
