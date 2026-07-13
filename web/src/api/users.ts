import client from './client'

export type Role = 'admin' | 'user'
export interface User {
  id: number; username: string; role: Role; created_at: string
}
export interface CreateUserReq { username: string; password: string; role: Role }
interface UserListResp { items: User[] }

// PageResp 通用分页响应类型(被其他 api 文件复用)。
export interface PageResp<T> { items: T[]; total: number; page: number; page_size: number }

export async function listUsers(): Promise<UserListResp> {
  const resp = await client.get<UserListResp>('/users')
  return resp.data
}
export async function createUser(req: CreateUserReq): Promise<User> {
  const resp = await client.post<User>('/users', req)
  return resp.data
}
export async function resetPassword(id: number, password: string): Promise<void> {
  await client.post(`/users/${id}/reset-password`, { password })
}
