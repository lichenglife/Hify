// 鉴权 store：管理 JWT 与当前用户。
// token 持久化到 localStorage；user 信息每次刷新由 GET /api/me 拉取。
import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import type { User } from '../api/auth'

const TOKEN_KEY = 'hify.token'

export type CurrentUser = User

export const useAuthStore = defineStore('auth', () => {
  const token = ref<string | null>(localStorage.getItem(TOKEN_KEY))
  const user = ref<CurrentUser | null>(null)

  const isAuthenticated = computed(() => Boolean(token.value))
  const isAdmin = computed(() => user.value?.role === 'admin')

  function setToken(next: string) {
    token.value = next
    localStorage.setItem(TOKEN_KEY, next)
  }

  function setUser(next: CurrentUser | null) {
    user.value = next
  }

  function clear() {
    token.value = null
    user.value = null
    localStorage.removeItem(TOKEN_KEY)
  }

  return { token, user, isAuthenticated, isAdmin, setToken, setUser, clear }
})