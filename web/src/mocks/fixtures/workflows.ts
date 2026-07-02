// web/src/mocks/fixtures/workflows.ts
import type { Workflow, WorkflowDSL } from '../../api/workflows'

export const workflows: Workflow[] = [
  { id: 1, app_id: 4, name: '入职流程', description: '自动创建账号与发送欢迎邮件', latest_version: 3, active_version: 2, created_at: '2026-06-29T07:00:00Z' },
]

export const workflowDsl: WorkflowDSL = {
  nodes: [
    { id: 'n1', type: 'start', data: { inputs: ['name', 'email'] } },
    { id: 'n2', type: 'llm', data: { prompt: '为新员工 {{name}} 写欢迎语' } },
    { id: 'n3', type: 'end', data: {} },
  ],
  edges: [
    { id: 'e1', source: 'n1', target: 'n2' },
    { id: 'e2', source: 'n2', target: 'n3' },
  ],
}
