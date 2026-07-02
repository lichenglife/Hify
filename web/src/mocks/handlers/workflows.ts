import { http } from 'msw'
import { workflows, workflowDsl } from '../fixtures/workflows'
import { page, ok, created, noContent, sseStream } from './_util'

export const workflowsHandlers = [
  http.get('/api/workflows', () => ok(page(workflows, 1, 50))),
  http.post('/api/workflows', async ({ request }) => {
    const body = await request.json() as { name: string }
    return created({ id: Date.now(), app_id: 4, name: body.name, description: '', latest_version: 1, active_version: null, created_at: new Date().toISOString(), dsl: workflowDsl })
  }),
  http.get('/api/workflows/:id', ({ params }) => ok({ ...workflows[0], id: Number(params.id), dsl: workflowDsl })),
  http.patch('/api/workflows/:id', () => ok({ ...workflows[0], dsl: workflowDsl })),
  http.delete('/api/workflows/:id', () => noContent()),
  http.get('/api/workflows/:id/versions', () => ok({ items: [{ workflow_id: 1, version: 1, status: 'archived', dsl: workflowDsl, created_by: 1, created_at: '2026-06-29T07:00:00Z' }, { workflow_id: 1, version: 2, status: 'active', dsl: workflowDsl, created_by: 1, created_at: '2026-06-30T07:00:00Z' }, { workflow_id: 1, version: 3, status: 'draft', dsl: workflowDsl, created_by: 1, created_at: '2026-07-01T00:00:00Z' }] })),
  http.get('/api/workflows/:id/versions/:version', () => ok({ workflow_id: 1, version: 2, status: 'active', dsl: workflowDsl, created_by: 1, created_at: '2026-06-30T07:00:00Z' })),
  http.post('/api/workflows/:id/versions/:version/publish', ({ params }) => ok({ workflow_id: 1, version: Number(params.version), status: 'active', dsl: workflowDsl, created_by: 1, created_at: new Date().toISOString() })),
  http.post('/api/workflows/:id/runs', () => ok({ id: 'run_' + Date.now(), workflow_id: 1, version: 2, status: 'succeeded', inputs: {}, outputs: { result: 'ok' }, error: null, started_at: new Date().toISOString(), finished_at: new Date().toISOString(), duration_ms: 1200 })),
  http.post('/api/workflows/:id/runs/stream', () => sseStream({ text: '工作流执行完成' })),
  http.get('/api/workflow-runs', () => ok({ items: [], next_cursor: null, has_more: false })),
  http.get('/api/workflow-runs/:runId', () => ok({ id: 'run_1', workflow_id: 1, version: 2, status: 'succeeded', inputs: {}, outputs: {}, error: null, started_at: new Date().toISOString(), finished_at: null, duration_ms: 0, steps: [] })),
  http.get('/api/workflow-runs/:runId/steps', () => ok({ items: [] })),
  http.post('/api/workflow-runs/:runId/cancel', () => noContent()),
]
