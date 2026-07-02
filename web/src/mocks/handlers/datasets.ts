import { http } from 'msw'
import { datasets, documents, chunks, retrievalHits } from '../fixtures/datasets'
import { page, ok, created, noContent, err, keyset } from './_util'

export const datasetsHandlers = [
  http.get('/api/datasets', ({ request }) => {
    const url = new URL(request.url)
    return ok(page(datasets, Number(url.searchParams.get('page') ?? 1), 20))
  }),
  http.post('/api/datasets', async ({ request }) => {
    const body = await request.json() as { name: string; embedding_model: string; embedding_dim: number }
    return created({ id: Date.now(), name: body.name, description: '', embedding_model: body.embedding_model, embedding_dim: body.embedding_dim, owner_id: 1, created_at: new Date().toISOString(), document_count: 0 })
  }),
  http.get('/api/datasets/:id', ({ params }) => {
    const d = datasets.find((x) => x.id === Number(params.id))
    if (!d) return err('dataset_not_found', 'not found', 404)
    return ok({ ...d, document_count: d.document_count ?? 0, chunk_count: 17, size_bytes: 12000 })
  }),
  http.patch('/api/datasets/:id', async ({ params, request }) => {
    const body = await request.json() as Partial<{ name: string; description: string }>
    return ok({ ...datasets.find((x) => x.id === Number(params.id))!, ...body })
  }),
  http.delete('/api/datasets/:id', () => noContent()),
  http.get('/api/datasets/:id/documents', ({ params, request }) => {
    const url = new URL(request.url)
    return ok(page(documents[Number(params.id)] ?? [], Number(url.searchParams.get('page') ?? 1), 20))
  }),
  http.post('/api/datasets/:id/documents', async ({ params, request }) => {
    const fd = await request.formData()
    const file = fd.get('file') as File
    return created({ id: Date.now(), dataset_id: Number(params.id), filename: file.name, mime_type: file.type, size_bytes: file.size, status: 'indexed', chunk_count: 3, error_message: null, created_at: new Date().toISOString() })
  }),
  http.get('/api/datasets/:id/documents/:docId', ({ params }) => ok((documents[Number(params.id)] ?? []).find((d) => d.id === Number(params.docId))!)),
  http.delete('/api/datasets/:id/documents/:docId', () => noContent()),
  http.post('/api/datasets/:id/documents/:docId/reindex', ({ params }) => ok({ ...(documents[Number(params.id)] ?? [])[0], status: 'indexed' })),
  http.get('/api/datasets/:id/documents/:docId/chunks', ({ params, request }) => {
    const url = new URL(request.url)
    return ok(keyset(chunks[Number(params.docId)] ?? [], 50, url.searchParams.get('cursor') ?? undefined))
  }),
  http.patch('/api/document-chunks/:id', async ({ params, request }) => {
    const body = await request.json() as { content?: string }
    return ok({ id: Number(params.id), content: body.content ?? '', document_id: 0, dataset_id: 0, token_count: 0, metadata: {}, created_at: new Date().toISOString() })
  }),
  http.post('/api/datasets/:id/retrieval-test', () => ok({ hits: retrievalHits })),
]
