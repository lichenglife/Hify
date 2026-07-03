import { http } from 'msw'
import { datasets, documents } from '../fixtures/datasets'
import { ok, created, noContent, err } from './_util'

// 对齐后端 rag 契约(§7):{items:[...]} 响应,无分页/PATCH/reindex/chunks/retrieval-test。
export const datasetsHandlers = [
  http.get('/api/datasets', () => ok({ items: datasets })),
  http.post('/api/datasets', async ({ request }) => {
    const body = await request.json() as { name: string; description?: string; embedding_model_id: number }
    return created({
      id: Date.now(), name: body.name, description: body.description ?? '',
      embedding_model_id: body.embedding_model_id, embedding_model: 'text-embedding-3-small', embedding_dim: 1536,
      document_count: 0, owner_id: 1, created_at: new Date().toISOString(),
    })
  }),
  http.get('/api/datasets/:id', ({ params }) => {
    const d = datasets.find((x) => x.id === Number(params.id))
    if (!d) return err('dataset_not_found', 'not found', 404)
    return ok(d)
  }),
  http.delete('/api/datasets/:id', () => noContent()),
  http.get('/api/datasets/:id/documents', ({ params }) => ok({ items: documents[Number(params.id)] ?? [] })),
  http.post('/api/datasets/:id/documents', async ({ request }) => {
    const fd = await request.formData()
    const file = fd.get('file') as File
    return created({
      id: Date.now(), filename: file.name, size_bytes: file.size,
      status: 'indexed', chunk_count: 3, created_at: new Date().toISOString(),
    })
  }),
  http.delete('/api/datasets/:id/documents/:docId', () => noContent()),
]
