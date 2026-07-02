// web/src/mocks/fixtures/apps.ts
import type { App } from '../../api/apps'
import type { AgentConfig } from '../../api/apps'

export const apps: App[] = [
  { id: 1, name: '通用助手', type: 'chat', description: '日常问答', owner_id: 1, provider_model_id: 11, system_prompt: '你是一个有用的助手', config: {}, published: true, created_at: '2026-06-17T01:00:00Z', provider_model_name: 'gpt-4o-mini' },
  { id: 2, name: '客服 Agent', type: 'agent', description: '带工具的客服', owner_id: 1, provider_model_id: 21, system_prompt: '你是客服,可调用工具查询订单', config: {}, published: false, created_at: '2026-06-24T03:00:00Z', provider_model_name: 'deepseek-chat' },
  { id: 3, name: '文档问答', type: 'chat', description: '基于知识库', owner_id: 2, provider_model_id: 11, system_prompt: '基于知识库回答', config: {}, published: true, created_at: '2026-06-27T05:00:00Z', provider_model_name: 'gpt-4o-mini' },
  { id: 4, name: '入职流程', type: 'workflow', description: '自动化入职', owner_id: 1, provider_model_id: null, system_prompt: '', config: {}, published: false, created_at: '2026-06-29T07:00:00Z' },
]

export const agentConfigs: Record<number, AgentConfig> = {
  2: { max_iterations: 6, tool_ids: [1], dataset_ids: [1], temperature: 0.7, top_p: 0.9 },
}
