// Hify 前端 API client。
// 所有后端请求必须通过此 client，禁止页面直接 axios.get。
//
// 职责：
//   - 注入 JWT Authorization 头
//   - 解析后端错误 envelope，抛出 ApiError
//   - 401 自动清登录态并跳转登录页
import axios from 'axios'
import type { AxiosError, AxiosInstance } from 'axios'
import type { ApiErrorResponse } from './errors'
import { ApiError } from './errors'
import { useAuthStore } from '../stores/auth'

const client: AxiosInstance = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL || '/api',
  timeout: 15_000,
  headers: { 'Content-Type': 'application/json' },
})

// 请求拦截：附加 token。
client.interceptors.request.use((cfg) => {
  // Pinia store 必须延迟到拦截器调用时才取，避免循环初始化。
  const auth = useAuthStore()
  if (auth.token) {
    cfg.headers = cfg.headers ?? {}
    ;(cfg.headers as Record<string, string>).Authorization = `Bearer ${auth.token}`
  }
  return cfg
})

// 响应拦截：把后端 envelope 转成 ApiError；401 自动登出。
client.interceptors.response.use(
  (resp) => resp,
  (err: AxiosError<ApiErrorResponse>) => {
    const status = err.response?.status ?? 0
    const body = err.response?.data
    const envelope = body && typeof body === 'object' && 'error' in body ? body.error : undefined

    if (status === 401) {
      const auth = useAuthStore()
      auth.clear()
      if (typeof window !== 'undefined' && window.location.pathname !== '/login') {
        window.location.assign('/login')
      }
    }

    if (envelope) {
      return Promise.reject(
        new ApiError({
          code: envelope.code,
          message: envelope.message,
          status,
          requestId: envelope.request_id,
          fieldErrors: envelope.field_errors,
          details: envelope.details,
        }),
      )
    }

    // 后端未返回 envelope（网络错误、超时、502 等）。
    return Promise.reject(
      new ApiError({
        code: status === 0 ? 'network_error' : 'internal_error',
        message: err.message || '请求失败',
        status,
      }),
    )
  },
)

// 文件上传：让 axios 自动设置 multipart boundary，不强制 JSON。
export async function upload<T>(url: string, file: File, extra?: Record<string, string>): Promise<T> {
  const form = new FormData()
  form.append('file', file)
  if (extra) for (const [k, v] of Object.entries(extra)) form.append(k, v)
  // 上传含 parser 解析(PDF/Word)+ 批量 embedding,15s 默认超时不够,单独放宽到 5min。
  const resp = await client.post<T>(url, form, {
    headers: { 'Content-Type': 'multipart/form-data' },
    timeout: 300_000,
  })
  return resp.data
}

export default client