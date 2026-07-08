import client, { upload } from './client'

// 对齐后端 rag DTO(docs/dev/stage0-api-contracts.md §7 + backend/internal/rag/dto.go)。
// 阶段0:无分页、无 PATCH、无 reindex/chunks/retrieval-test 端点(后端未提供)。

export interface Dataset {
  id: number
  name: string
  description: string
  embedding_model_id: number
  embedding_model: string      // join 出的 model_name(展示用)
  embedding_dim: number
  document_count: number
  owner_id: number
  created_at: string
}

export interface CreateDatasetReq {
  name: string
  description?: string
  embedding_model_id: number   // 引用 provider_models.id(须 capability=embedding + enabled)
}

// DocumentStatus 对齐后端 chk_documents_status(§7)。
export type DocumentStatus = 'pending' | 'indexing' | 'indexed' | 'failed'

export interface Document {
  id: number
  dataset_id?: number          // 列表响应后端未回填,可选
  filename: string
  size_bytes: number
  status: DocumentStatus
  chunk_count: number
  error_msg?: string
  created_at: string
}

interface ListResp<T> { items: T[] }

export async function listDatasets(): Promise<ListResp<Dataset>> {
  const resp = await client.get<ListResp<Dataset>>('/datasets')
  return resp.data
}
export async function createDataset(req: CreateDatasetReq): Promise<Dataset> {
  const resp = await client.post<Dataset>('/datasets', req)
  return resp.data
}
export async function getDataset(id: number): Promise<Dataset> {
  const resp = await client.get<Dataset>(`/datasets/${id}`)
  return resp.data
}
export async function deleteDataset(id: number): Promise<void> {
  await client.delete(`/datasets/${id}`)
}
export async function updateDataset(id: number, patch: { name?: string; description?: string }): Promise<Dataset> {
  const resp = await client.patch<Dataset>(`/datasets/${id}`, patch)
  return resp.data
}
export async function listDocuments(id: number): Promise<ListResp<Document>> {
  const resp = await client.get<ListResp<Document>>(`/datasets/${id}/documents`)
  return resp.data
}
export async function uploadDocument(id: number, file: File): Promise<Document> {
  return upload<Document>(`/datasets/${id}/documents`, file)
}
export async function deleteDocument(id: number, docId: number): Promise<void> {
  await client.delete(`/datasets/${id}/documents/${docId}`)
}
// 检索调试(MVP-RAG-004)
export interface RetrievalHit {
  document_id: number; dataset_id: number; content: string; score: number; filename: string
}
export async function retrievalTest(id: number, query: string): Promise<RetrievalHit[]> {
  const resp = await client.post<{ hits: RetrievalHit[] }>(`/datasets/${id}/retrieval-test`, { query })
  return resp.data.hits ?? []
}
