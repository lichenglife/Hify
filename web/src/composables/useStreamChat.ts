// web/src/composables/useStreamChat.ts
import { ref, onScopeDispose } from 'vue'
import { chatStream, type ChatStreamReq } from '../api/conversations'
import type { StreamHandlers } from '../api/sse'

export function useStreamChat() {
  const streaming = ref(false)
  let ctrl: AbortController | null = null

  function send(conversationId: number, req: ChatStreamReq, handlers: StreamHandlers): void {
    stop()
    streaming.value = true
    ctrl = chatStream(conversationId, req, {
      ...handlers,
      onDone: (d) => { streaming.value = false; handlers.onDone?.(d) },
      onError: (e) => { streaming.value = false; handlers.onError?.(e) },
    })
  }

  function stop(): void {
    if (ctrl) { ctrl.abort(); ctrl = null }
    streaming.value = false
  }

  onScopeDispose(stop)
  return { streaming, send, stop }
}
