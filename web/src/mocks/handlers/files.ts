import { http, HttpResponse } from 'msw'
import { created, noContent } from './_util'

export const filesHandlers = [
  http.post('/api/files', async ({ request }) => {
    const fd = await request.formData()
    const file = fd.get('file') as File
    return created({ id: 'file_' + Date.now(), filename: file.name, mime_type: file.type, size_bytes: file.size, sha256: 'abc', owner_id: 1, purpose: fd.get('purpose') ?? 'message_attachment', created_at: new Date().toISOString() })
  }),
  http.get('/api/files/:id', () => created({ id: 'file_1', filename: 'f.txt', mime_type: 'text/plain', size_bytes: 10, sha256: 'abc', owner_id: 1, purpose: 'message_attachment', created_at: new Date().toISOString() })),
  http.get('/api/files/:id/download', () => new HttpResponse('file content', { headers: { 'Content-Type': 'application/octet-stream' } })),
  http.delete('/api/files/:id', () => noContent()),
]
