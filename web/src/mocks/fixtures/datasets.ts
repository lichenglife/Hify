// web/src/mocks/fixtures/datasets.ts
import type { Dataset, Document, DocumentChunk, RetrievalHit } from '../../api/datasets'

export const datasets: Dataset[] = [
  { id: 1, name: '产品手册', description: 'Hify 产品文档', embedding_model: 'text-embedding-3-small', embedding_dim: 1536, owner_id: 1, created_at: '2026-06-18T01:00:00Z', document_count: 2 },
  { id: 2, name: 'FAQ', description: '常见问题', embedding_model: 'text-embedding-3-small', embedding_dim: 1536, owner_id: 2, created_at: '2026-06-23T03:00:00Z', document_count: 1 },
]

export const documents: Record<number, Document[]> = {
  1: [
    { id: 11, dataset_id: 1, filename: 'intro.md', mime_type: 'text/markdown', size_bytes: 2345, status: 'indexed', chunk_count: 5, error_message: null, created_at: '2026-06-18T01:05:00Z' },
    { id: 12, dataset_id: 1, filename: 'api.md', mime_type: 'text/markdown', size_bytes: 8721, status: 'indexed', chunk_count: 12, error_message: null, created_at: '2026-06-18T01:10:00Z' },
  ],
  2: [
    { id: 21, dataset_id: 2, filename: 'faq.txt', mime_type: 'text/plain', size_bytes: 1024, status: 'failed', chunk_count: 0, error_message: 'embedding 服务不可用', created_at: '2026-06-23T03:10:00Z' },
  ],
}

export const chunks: Record<number, DocumentChunk[]> = {
  11: [
    { id: 111, document_id: 11, dataset_id: 1, content: 'Hify 是团队内部 AI Agent 平台。', token_count: 12, metadata: { page: 1 }, created_at: '2026-06-18T01:05:10Z' },
  ],
}

export const retrievalHits: RetrievalHit[] = [
  { chunk_id: 111, document_id: 11, content: 'Hify 是团队内部 AI Agent 平台。', score: 0.92 },
]
