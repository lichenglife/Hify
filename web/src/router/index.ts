import { createRouter, createWebHistory } from 'vue-router'
import type { RouteRecordRaw } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import { me } from '../api/auth'
import { ApiError } from '../api/errors'
import { ElMessage } from 'element-plus'

const routes: RouteRecordRaw[] = [
  { path: '/login', name: 'login', component: () => import('../views/auth/Login.vue'), meta: { public: true, title: '登录' } },
  {
    path: '/',
    component: () => import('../layouts/MainLayout.vue'),
    meta: { requiresAuth: true },
    children: [
      { path: '', redirect: '/dashboard' },
      { path: 'dashboard', name: 'dashboard', component: () => import('../views/dashboard/Index.vue'), meta: { title: '仪表盘' } },
      { path: 'apps', name: 'apps', component: () => import('../views/apps/List.vue'), meta: { title: '应用管理' } },
      { path: 'apps/:id', name: 'app-edit', component: () => import('../views/apps/Edit.vue'), meta: { title: '应用编辑' } },
      { path: 'chat', name: 'chat', component: () => import('../views/chat/Index.vue'), meta: { title: '聊天' } },
      { path: 'workflows', name: 'workflows', component: () => import('../views/workflows/List.vue'), meta: { title: '工作流' } },
      { path: 'workflows/:id/canvas', name: 'workflow-canvas', component: () => import('../views/workflows/Canvas.vue'), meta: { title: '工作流画布' } },
      { path: 'datasets', name: 'datasets', component: () => import('../views/datasets/List.vue'), meta: { title: '知识库' } },
      { path: 'datasets/:id', name: 'dataset-detail', component: () => import('../views/datasets/Detail.vue'), meta: { title: '知识库详情' } },
      { path: 'providers', name: 'providers', component: () => import('../views/providers/Index.vue'), meta: { requiresAdmin: true, title: '模型配置' } },
      { path: 'mcp-tools', name: 'mcp-tools', component: () => import('../views/mcpTools/Index.vue'), meta: { requiresAdmin: true, title: 'MCP 工具' } },
      { path: 'logs', name: 'logs', component: () => import('../views/logs/Index.vue'), meta: { requiresAdmin: true, title: '会话日志' } },
      { path: 'api-keys', name: 'api-keys', component: () => import('../views/apiKeys/Index.vue'), meta: { title: 'API Key' } },
      { path: 'users', name: 'users', component: () => import('../views/users/Index.vue'), meta: { requiresAdmin: true, title: '用户管理' } },
      { path: 'settings', name: 'settings', component: () => import('../views/settings/Index.vue'), meta: { title: '个人设置' } },
    ],
  },
]

const router = createRouter({ history: createWebHistory(import.meta.env.BASE_URL), routes })

router.beforeEach(async (to) => {
  const auth = useAuthStore()
  const isPublic = to.meta.public === true
  document.title = to.meta.title ? `${to.meta.title} · Hify` : 'Hify'

  if (auth.token && !auth.user) {
    try { auth.setUser(await me()) } catch (err) {
      if (err instanceof ApiError && err.status === 401) auth.clear()
    }
  }

  if (!isPublic && !auth.isAuthenticated) {
    return { name: 'login', query: { redirect: to.fullPath } }
  }
  if (to.name === 'login' && auth.isAuthenticated) return { name: 'dashboard' }
  if (to.meta.requiresAdmin && !auth.isAdmin) {
    ElMessage.warning('需要管理员权限')
    return { name: 'dashboard' }
  }
  return true
})

export default router
