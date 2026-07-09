import { fetchEventSource } from '@microsoft/fetch-event-source'
import { useAuthStore } from '../stores/auth'

export interface StreamHandlers {
  onMessage?: (data: { delta: string; message_id?: number }) => void
  onUsage?: (data: { prompt: number; completion: number }) => void
  onToolCall?: (data: { tool_id: number; name: string; args: unknown; result?: unknown }) => void
  onRetrieval?: (data: { hits: { chunk_id: number; document_id: number; content: string; score: number }[] }) => void
  onDone?: (data: { message_id?: number; tokens?: { prompt: number; completion: number } }) => void
  onError?: (data: { code: string; message: string }) => void
}

const API_BASE = import.meta.env.VITE_API_BASE_URL || '/api'

/**
 * 发起 SSE POST 请求。返回 AbortController，调用 .abort() 中断。
 * MSW 拦截时同样走 fetch，被 handler 捕获。
 */
export function streamPost(
  path: string,
  body: unknown,
  handlers: StreamHandlers,
): AbortController {
  const ctrl = new AbortController()
  const auth = useAuthStore()
  void fetchEventSource(`${API_BASE}${path}`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      ...(auth.token ? { Authorization: `Bearer ${auth.token}` } : {}),
    },
    body: JSON.stringify(body),
    signal: ctrl.signal,
    openWhenHidden: true,
    onmessage(ev) {
      const data = ev.data ? JSON.parse(ev.data) : {}
      switch (ev.event) {
        case 'message': handlers.onMessage?.(data); break
        case 'usage': handlers.onUsage?.(data); break
        case 'tool_call': handlers.onToolCall?.(data); break
        case 'retrieval': handlers.onRetrieval?.(data); break
        case 'done': handlers.onDone?.(data); break
        case 'error': handlers.onError?.(data); break
      }
    },
    onerror(err) {
      handlers.onError?.({ code: 'network_error', message: err instanceof Error ? err.message : 'stream error' })
      throw err // 停止重连
    },
  })
  return ctrl
}

// RawHandlers 透传所有事件(event 名 + data)给 handler,供自定义事件流(如 workflow run)。
export interface RawHandlers {
  onEvent?: (event: string, data: Record<string, unknown>) => void
  onError?: (err: Error) => void
}

/**
 * streamPostRaw:透传所有 SSE 事件(event + data),不自定义分发。
 * 供事件名非标准(如 workflow 的 run_start/step_start/step_end)的场景。
 */
export function streamPostRaw(path: string, body: unknown, handlers: RawHandlers): AbortController {
  const ctrl = new AbortController()
  const auth = useAuthStore()
  void fetchEventSource(`${API_BASE}${path}`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      ...(auth.token ? { Authorization: `Bearer ${auth.token}` } : {}),
    },
    body: JSON.stringify(body),
    signal: ctrl.signal,
    openWhenHidden: true,
    onmessage(ev) {
      let data: Record<string, unknown> = {}
      if (ev.data) {
        try { data = JSON.parse(ev.data) } catch { data = { raw: ev.data } }
      }
      handlers.onEvent?.(ev.event || 'message', data)
    },
    onerror(err) {
      handlers.onError?.(err instanceof Error ? err : new Error('stream error'))
      throw err
    },
  })
  return ctrl
}
