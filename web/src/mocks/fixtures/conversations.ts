// web/src/mocks/fixtures/conversations.ts
import type { Conversation, Message } from '../../api/conversations'

export const conversations: Conversation[] = [
  { id: 101, app_id: 1, user_id: 1, title: '关于 Hify', pinned: true, message_count: 2, last_message_at: '2026-07-01T01:00:00Z', created_at: '2026-07-01T00:50:00Z' },
  { id: 102, app_id: 1, user_id: 1, title: null, pinned: false, message_count: 1, last_message_at: '2026-07-01T01:30:00Z', created_at: '2026-07-01T01:25:00Z' },
]

export const messages: Record<number, Message[]> = {
  101: [
    { id: 'm1', conversation_id: 101, app_id: 1, user_id: 1, role: 'user', content: 'Hify 是什么?', tokens: { prompt: 8, completion: 0 }, created_at: '2026-07-01T00:55:00Z' },
    { id: 'm2', conversation_id: 101, app_id: 1, user_id: 1, role: 'assistant', content: 'Hify 是一个面向团队内部的、可本地部署的 AI Agent 开发平台。', tokens: { prompt: 12, completion: 30 }, latency_ms: 820, created_at: '2026-07-01T01:00:00Z' },
  ],
  102: [],
}

export const cannedReply = 'Hify 是一个面向团队内部的、可本地部署的简化版 AI Agent 开发平台,对标 Dify 但只保留团队真正需要的核心能力:聊天助手、Agent、工作流、知识库 RAG。'
