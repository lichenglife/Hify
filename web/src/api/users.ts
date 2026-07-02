import client from './client'

export type Role = 'admin' | 'user'
export interface User {
  id: number; username: string; role: Role; disabled: boolean; created_at: string
}
export interface CreateUserReq { username: string; password: string; role: Role }
export interface PageResp<T> { items: T[]; total: number; page: number; page_size: number }

export async function listUsers(params: { page?: number; page_size?: number; q?: string } = {}): Promise<PageResp<User>> {
  const resp = await client.get<PageResp<User>>('/users', { params })
  return resp.data
}
export async function createUser(req: CreateUserReq): Promise<User> {
  const resp = await client.post<User>('/users', req)
  return resp.data
}
export async function updateUser(id: number, patch: { role?: Role; disabled?: boolean }): Promise<User> {
  const resp = await client.patch<User>(`/users/${id}`, patch)
  return resp.data
}
export async function deleteUser(id: number): Promise<void> {
  await client.delete(`/users/${id}`)
}
export async function resetPassword(id: number, req: { new_password: string }): Promise<void> {
  await client.post(`/users/${id}/reset-password`, req)
}
