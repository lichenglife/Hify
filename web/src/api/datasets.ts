import client from './client'
import { upload } from './client'
import type { PageResp } from './users'
import type { KeysetResp } from './conversations'

export interface Dataset {
  id: number; name: string; description: string
  embedding_model: string; embedding_dim: number
  owner_id: number; created_at: string; document_count?: number
}
export interface DatasetDetail extends Dataset {
  document_count: number; chunk_count: number; size_bytes: number
}
export interface CreateDatasetReq {
  name: string; description?: string; embedding_model: string; embedding_dim: number
}
export type DocumentStatus = 'pending' | 'parsing' | 'chunking' | 'embedding' | 'indexed' | 'failed'
export interface Document {
  id: number; dataset_id: number; filename: string; mime_type: string; size_bytes: number
  status: DocumentStatus; chunk_count: number; error_message: string | null; created_at: string
}
export interface DocumentChunk {
  id: number; document_id: number; dataset_id: number; content: string
  token_count: number; metadata: Record<string, unknown>; created_at: string
}
export interface RetrievalHit { chunk_id: number; document_id: number; content: string; score: number }

export async function listDatasets(params: { page?: number; page_size?: number; q?: string } = {}): Promise<PageResp<Dataset>> {
  const resp = await client.get<PageResp<Dataset>>('/datasets', { params })
  return resp.data
}
export async function createDataset(req: CreateDatasetReq): Promise<Dataset> {
  const resp = await client.post<Dataset>('/datasets', req)
  return resp.data
}
export async function getDataset(id: number): Promise<DatasetDetail> {
  const resp = await client.get<DatasetDetail>(`/datasets/${id}`)
  return resp.data
}
export async function updateDataset(id: number, patch: { name?: string; description?: string }): Promise<Dataset> {
  const resp = await client.patch<Dataset>(`/datasets/${id}`, patch)
  return resp.data
}
export async function deleteDataset(id: number): Promise<void> {
  await client.delete(`/datasets/${id}`)
}
export async function listDocuments(id: number, params: { page?: number; page_size?: number } = {}): Promise<PageResp<Document>> {
  const resp = await client.get<PageResp<Document>>(`/datasets/${id}/documents`, { params })
  return resp.data
}
export async function uploadDocument(id: number, file: File): Promise<Document> {
  return upload<Document>(`/datasets/${id}/documents`, file)
}
export async function getDocument(id: number, docId: number): Promise<Document> {
  const resp = await client.get<Document>(`/datasets/${id}/documents/${docId}`)
  return resp.data
}
export async function deleteDocument(id: number, docId: number): Promise<void> {
  await client.delete(`/datasets/${id}/documents/${docId}`)
}
export async function reindexDocument(id: number, docId: number): Promise<Document> {
  const resp = await client.post<Document>(`/datasets/${id}/documents/${docId}/reindex`)
  return resp.data
}
export async function listChunks(id: number, docId: number, params: { limit?: number; cursor?: string } = {}): Promise<KeysetResp<DocumentChunk>> {
  const resp = await client.get<KeysetResp<DocumentChunk>>(`/datasets/${id}/documents/${docId}/chunks`, { params })
  return resp.data
}
export async function updateChunk(chunkId: number, patch: { content?: string; metadata?: Record<string, unknown> }): Promise<DocumentChunk> {
  const resp = await client.patch<DocumentChunk>(`/document-chunks/${chunkId}`, patch)
  return resp.data
}
export async function retrievalTest(id: number, req: { query: string; top_k?: number }): Promise<{ hits: RetrievalHit[] }> {
  const resp = await client.post<{ hits: RetrievalHit[] }>(`/datasets/${id}/retrieval-test`, req)
  return resp.data
}
