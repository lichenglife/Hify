// web/src/mocks/fixtures/datasets.ts
import type { Dataset, Document } from '../../api/datasets'

export const datasets: Dataset[] = [
  { id: 1, name: '产品手册', description: 'Hify 产品文档', embedding_model_id: 7, embedding_model: 'text-embedding-3-small', embedding_dim: 1536, document_count: 2, owner_id: 1, created_at: '2026-06-18T01:00:00Z' },
  { id: 2, name: 'FAQ', description: '常见问题', embedding_model_id: 7, embedding_model: 'text-embedding-3-small', embedding_dim: 1536, document_count: 1, owner_id: 2, created_at: '2026-06-23T03:00:00Z' },
]

export const documents: Record<number, Document[]> = {
  1: [
    { id: 11, filename: 'intro.md', size_bytes: 2345, status: 'indexed', chunk_count: 5, created_at: '2026-06-18T01:05:00Z' },
    { id: 12, filename: 'api.md', size_bytes: 8721, status: 'indexed', chunk_count: 12, created_at: '2026-06-18T01:10:00Z' },
  ],
  2: [
    { id: 21, filename: 'faq.txt', size_bytes: 1024, status: 'failed', chunk_count: 0, error_msg: 'embedding 服务不可用', created_at: '2026-06-23T03:10:00Z' },
  ],
}
