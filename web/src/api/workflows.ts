import client from './client'
import type { PageResp } from './users'
import type { KeysetResp } from './conversations'
import type { StreamHandlers } from './sse'
import { streamPost } from './sse'

export type NodeType = 'start' | 'end' | 'llm' | 'retrieval' | 'http' | 'if_else' | 'code' | 'variable_assigner'
export interface WorkflowNode { id: string; type: NodeType; data: Record<string, unknown> }
export interface WorkflowEdge { id: string; source: string; target: string; source_handle?: string; target_handle?: string }
export interface WorkflowDSL { nodes: WorkflowNode[]; edges: WorkflowEdge[] }

export interface Workflow {
  id: number; app_id: number; name: string; description: string
  latest_version: number; active_version: number | null; created_at: string
}
export interface WorkflowDetail extends Workflow { dsl: WorkflowDSL }
export interface CreateWorkflowReq { app_id: number; name: string; description?: string; dsl?: WorkflowDSL }
export interface WorkflowVersion {
  workflow_id: number; version: number; status: 'draft' | 'active' | 'archived'
  dsl: WorkflowDSL; created_by: number; created_at: string
}
export interface WorkflowRun {
  id: string; workflow_id: number; version: number
  status: 'running' | 'succeeded' | 'failed' | 'canceled'
  inputs: Record<string, unknown>; outputs: Record<string, unknown> | null
  error?: { code: string; message: string } | null
  started_at: string; finished_at: string | null; duration_ms: number
}
export interface WorkflowRunStep {
  run_id: string; node_id: string; node_type: NodeType
  status: 'pending' | 'running' | 'succeeded' | 'failed' | 'skipped'
  inputs: Record<string, unknown>; outputs: Record<string, unknown>
  error?: { code: string; message: string } | null
  started_at: string; finished_at: string | null
}
export interface WorkflowRunReq { inputs: Record<string, unknown>; version?: number }

export async function listWorkflows(params: { page?: number; page_size?: number } = {}): Promise<PageResp<Workflow>> {
  const resp = await client.get<PageResp<Workflow>>('/workflows', { params })
  return resp.data
}
export async function createWorkflow(req: CreateWorkflowReq): Promise<WorkflowDetail> {
  const resp = await client.post<WorkflowDetail>('/workflows', req)
  return resp.data
}
export async function getWorkflow(id: number): Promise<WorkflowDetail> {
  const resp = await client.get<WorkflowDetail>(`/workflows/${id}`)
  return resp.data
}
export async function updateWorkflow(id: number, patch: Partial<CreateWorkflowReq>): Promise<WorkflowDetail> {
  const resp = await client.patch<WorkflowDetail>(`/workflows/${id}`, patch)
  return resp.data
}
// 保存新版本 DSL(MVP-WF-001)
export async function saveVersion(id: number, req: { dsl: WorkflowDSL }): Promise<WorkflowVersion> {
  const resp = await client.post<WorkflowVersion>(`/workflows/${id}/versions`, req)
  return resp.data
}
export async function deleteWorkflow(id: number): Promise<void> {
  await client.delete(`/workflows/${id}`)
}
export async function listWorkflowVersions(id: number): Promise<WorkflowVersion[]> {
  const resp = await client.get<{ items: WorkflowVersion[] }>(`/workflows/${id}/versions`)
  return resp.data.items
}
export async function getWorkflowVersion(id: number, version: number): Promise<WorkflowVersion> {
  const resp = await client.get<WorkflowVersion>(`/workflows/${id}/versions/${version}`)
  return resp.data
}
export async function publishWorkflowVersion(id: number, version: number): Promise<WorkflowVersion> {
  const resp = await client.post<WorkflowVersion>(`/workflows/${id}/versions/${version}/publish`)
  return resp.data
}
export async function runWorkflow(id: number, req: WorkflowRunReq): Promise<WorkflowRun> {
  const resp = await client.post<WorkflowRun>(`/workflows/${id}/runs`, req)
  return resp.data
}
export function runWorkflowStream(id: number, req: WorkflowRunReq, handlers: StreamHandlers): AbortController {
  return streamPost(`/workflows/${id}/runs/stream`, req, handlers)
}
export async function listWorkflowRuns(params: { workflow_id?: number; limit?: number; cursor?: string } = {}): Promise<KeysetResp<WorkflowRun>> {
  const resp = await client.get<KeysetResp<WorkflowRun>>('/workflow-runs', { params })
  return resp.data
}
export async function getWorkflowRun(runId: string): Promise<WorkflowRun & { steps: WorkflowRunStep[] }> {
  const resp = await client.get<WorkflowRun & { steps: WorkflowRunStep[] }>(`/workflow-runs/${runId}`)
  return resp.data
}
export async function getWorkflowRunSteps(runId: string): Promise<WorkflowRunStep[]> {
  const resp = await client.get<{ items: WorkflowRunStep[] }>(`/workflow-runs/${runId}/steps`)
  return resp.data.items
}
export async function cancelWorkflowRun(runId: string): Promise<void> {
  await client.post(`/workflow-runs/${runId}/cancel`)
}
