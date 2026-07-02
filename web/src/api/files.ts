import client from './client'
import { upload } from './client'

export interface FileObject {
  id: string; filename: string; mime_type: string; size_bytes: number
  sha256: string; owner_id: number
  purpose: 'message_attachment' | 'workflow_input'; created_at: string
}

export async function uploadFile(file: File, purpose: FileObject['purpose']): Promise<FileObject> {
  return upload<FileObject>('/files', file, { purpose })
}
export async function getFile(id: string): Promise<FileObject> {
  const resp = await client.get<FileObject>(`/files/${id}`)
  return resp.data
}
export async function downloadFile(id: string): Promise<Blob> {
  const resp = await client.get(`/files/${id}/download`, { responseType: 'blob' })
  return resp.data
}
export async function deleteFile(id: string): Promise<void> {
  await client.delete(`/files/${id}`)
}
