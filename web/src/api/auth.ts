// 鉴权 API 封装。页面通过此模块调用，而不是直接传 raw endpoint。
import client from './client'

export interface LoginReq {
  username: string
  password: string
}

export interface User {
  id: number
  username: string
  role: 'admin' | 'user'
  disabled: boolean
  created_at: string
}

export interface LoginResp {
  access_token: string
  token_type: string
  expires_in: number
  user: User
}

export interface ChangePasswordReq {
  old_password: string
  new_password: string
}

export async function login(req: LoginReq): Promise<LoginResp> {
  const resp = await client.post<LoginResp>('/auth/login', req)
  return resp.data
}

export async function logout(): Promise<void> {
  await client.post('/auth/logout')
}

export async function me(): Promise<User> {
  const resp = await client.get<User>('/me')
  return resp.data
}

export async function updateMe(patch: { username?: string }): Promise<User> {
  const resp = await client.patch<User>('/me', patch)
  return resp.data
}

export async function changePassword(req: ChangePasswordReq): Promise<void> {
  await client.post('/auth/change-password', req)
}
