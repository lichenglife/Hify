# 前端 MVP 页面导航壳 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 用 MSW mock 数据铺设 Hify 全 MVP 模块的前端页面、侧栏菜单、表格与统一样式,供内部评审,且 `api/*.ts` 契约与后端零摩擦对接。

**Architecture:** 方案 A —— MSW per-domain + `MainLayout` 侧栏壳 + 懒加载路由模块。前端三层分层(layouts/views/components/composables),所有请求走 `api/client.ts`,mock 与真实后端靠 `VITE_USE_MOCK` 开关切换、函数签名零改动。TS 类型与函数签名严格对齐 `docs/dev/frontend-api-contract.md`。

**Tech Stack:** Vue 3.5 + Vite 8 + TypeScript 6 + Pinia 3 + Vue Router 4 + Element Plus 2 + UnoCSS + Axios + MSW 2 + `@microsoft/fetch-event-source` + `markdown-it` + `highlight.js` + `dayjs` + `sass` + `@iconify/vue`。

## Global Constraints

(摘自 spec / `docs/frontend-spec.md` / `.claude/coding-standard.md`,每个任务隐含遵守)

- 包管理 `pnpm`;Node 已具备。
- Vue 用 `<script setup lang="ts">`;接口调用统一封装在 `web/src/api/`,页面禁止 `import axios`。
- 组件禁止直接读 store(壳组件 `MainLayout`/`UserMenu` 例外);列表数据不进 store,放页面 `ref`。
- TS 接口字段保持 snake_case 与后端契约一致;每个导出函数有显式参数与返回类型;禁 `any`(用 `unknown` + 类型守卫)。
- 颜色/阴影/圆角必须来自 `styles/tokens.css` 的 CSS 变量;禁裸色值/裸阴影/裸圆角;布局间距用 UnoCSS 原子类。
- 路由 meta 配齐 `requiresAuth` / `requiresAdmin` / `title`。
- 分页双形态:管理列表 page-based、时序大表 keyset(见契约 §1.3)。
- 新增依赖须记入 `CLAUDE.md` §3.3 与 `docs/frontend-spec.md` §1。
- 验收门:`pnpm build` 通过(`vue-tsc` 严格);阶段 0 不强制单测,以可视化验收为主(`frontend-spec` §10)。本计划每个任务的"验证"= `pnpm build` 通过 + 文中给出的手动检查点。
- 每个 `feat(web)` 任务结束 commit;commit 规范见 `.claude/commit-standard.md`。
- 涉及 LLM 调用真实后端时走装饰器栈 —— 本计划纯前端 mock,不触发,但 `api/` 不得封装任何绕过后端的本地 LLM 逻辑。

## File Structure

```
web/
├─ vite.config.ts                 Modify:加 UnoCSS + @ 别名
├─ uno.config.ts                  Create:UnoCSS 配置
├─ .env.development               Create:VITE_USE_MOCK=true
├─ package.json                   Modify:新增依赖
├─ tsconfig.app.json              Modify:加 paths 别名
└─ src/
   ├─ main.ts                     Modify:启动 MSW + 引入样式
   ├─ App.vue                     (不变)
   ├─ styles/
   │  ├─ tokens.css               Create:设计 token
   │  ├─ reset.css                Create:基础重置
   │  └─ element-overrides.scss   Create:EP 主题映射
   ├─ api/
   │  ├─ client.ts                Modify:支持 multipart
   │  ├─ errors.ts                (不变)
   │  ├─ auth.ts                  Modify:补 logout/changePassword/updateMe
   │  ├─ users.ts                 Create
   │  ├─ providers.ts             Create
   │  ├─ apiKeys.ts               Create
   │  ├─ apps.ts                  Create
   │  ├─ conversations.ts         Create
   │  ├─ datasets.ts              Create
   │  ├─ mcpTools.ts              Create
   │  ├─ workflows.ts             Create
   │  ├─ files.ts                 Create
   │  ├─ system.ts                Create
   │  └─ sse.ts                   Create:fetch-event-source 封装
   ├─ composables/
   │  ├─ useStreamChat.ts         Create
   │  └─ usePagination.ts         Create
   ├─ utils/
   │  └─ format.ts                Create:dayjs 日期/字节格式化
   ├─ stores/
   │  ├─ auth.ts                  (不变)
   │  └─ app.ts                   Modify:加 sidebarCollapsed
   ├─ router/index.ts             Modify:11 路由 + 守卫
   ├─ layouts/MainLayout.vue      Create
   ├─ components/
   │  ├─ PageContainer.vue        Create
   │  ├─ StatCard.vue             Create
   │  ├─ RoleTag.vue              Create
   │  └─ MarkdownView.vue         Create
   ├─ mocks/
   │  ├─ browser.ts               Create
   │  ├─ handlers.ts              Create:聚合
   │  ├─ handlers/{auth,users,providers,apiKeys,apps,conversations,datasets,mcpTools,workflows,logs,system,files}.ts
   │  └─ fixtures/{auth,users,providers,apiKeys,apps,conversations,datasets,mcpTools,workflows,logs,system}.ts
   └─ views/
      ├─ auth/Login.vue           Modify:token 样式
      ├─ dashboard/Index.vue
      ├─ apps/{List,Edit}.vue
      ├─ chat/Index.vue
      ├─ workflows/{List,Canvas}.vue
      ├─ datasets/{List,Detail}.vue
      ├─ providers/Index.vue
      ├─ mcpTools/Index.vue
      ├─ logs/Index.vue
      ├─ apiKeys/Index.vue
      ├─ users/Index.vue
      └─ settings/Index.vue
```

每个文件单一职责:api 域文件只放类型+请求函数;components 只接收 props/emit;layouts 只管骨架;views 组装数据与交互。

---

## Phase 0 — Foundation

### Task 1: 依赖、构建配置与设计 token

**Files:**
- Modify: `web/package.json`
- Modify: `web/vite.config.ts`
- Create: `web/uno.config.ts`
- Modify: `web/tsconfig.app.json`
- Create: `web/.env.development`
- Create: `web/src/styles/tokens.css`
- Create: `web/src/styles/reset.css`
- Create: `web/src/styles/element-overrides.scss`
- Modify: `web/src/main.ts`
- Modify: `CLAUDE.md`(§3.3 依赖登记)
- Modify: `docs/frontend-spec.md`(§1 已列,仅核对;无需改)

**Interfaces:**
- Produces: `styles/tokens.css` 的 `--hf-*` 变量(后续所有样式消费)、`@` → `src` 别名、UnoCSS 原子类可用、`VITE_USE_MOCK` 环境变量。

- [ ] **Step 1: 安装依赖**

Run:
```bash
cd web
pnpm add axios element-plus @element-plus/icons-vue pinia vue vue-router \
  @iconify/vue @microsoft/fetch-event-source markdown-it highlight.js dayjs
pnpm add -D unocss sass msw
```
Expected: 依赖写入 `package.json`。`msw` 装好(`pnpm msw init` 后面会用到)。

- [ ] **Step 2: 写 `uno.config.ts`**

```ts
// web/uno.config.ts
import { defineConfig, presetUno, presetAttributify } from 'unocss'

export default defineConfig({
  presets: [presetUno(), presetAttributify()],
  // 设计 token 由 styles/tokens.css 提供 CSS 变量;UnoCSS 只管布局/间距/原子类。
  theme: {
    colors: {
      primary: 'var(--hf-color-primary)',
      'primary-hover': 'var(--hf-color-primary-hover)',
    },
  },
})
```

- [ ] **Step 3: 改 `vite.config.ts`**

```ts
// web/vite.config.ts
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import UnoCSS from 'unocss/vite'
import { fileURLToPath, URL } from 'node:url'

export default defineConfig({
  plugins: [vue(), UnoCSS()],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  server: {
    proxy: {
      '/api': { target: 'http://localhost:8080', changeOrigin: true },
    },
  },
})
```

- [ ] **Step 4: 改 `tsconfig.app.json` 加 paths**

在 `compilerOptions` 内 `"types": ["vite/client"]` 后追加:
```jsonc
    "baseUrl": ".",
    "paths": { "@/*": ["src/*"] }
```

- [ ] **Step 5: 写 `.env.development`**

```bash
# web/.env.development
VITE_USE_MOCK=true
```

- [ ] **Step 6: 写 `src/styles/tokens.css`**

```css
/* web/src/styles/tokens.css */
:root {
  --hf-color-primary: #4f6bed;
  --hf-color-primary-hover: #3d56d4;
  --hf-color-primary-light: #eef1fe;

  --hf-color-text-primary: #1d2129;
  --hf-color-text-regular: #4e5969;
  --hf-color-text-secondary: #86909c;
  --hf-color-text-disabled: #c9cdd4;

  --hf-bg-page: #f7f8fa;
  --hf-bg-surface: #ffffff;
  --hf-bg-hover: #f2f3f5;

  --hf-border-default: #e5e6eb;
  --hf-border-light: #f2f3f5;

  --hf-color-success: #00b42a;
  --hf-color-warning: #ff7d00;
  --hf-color-danger: #f53f3f;
  --hf-color-info: #86909c;

  --hf-radius-sm: 4px;
  --hf-radius-md: 8px;
  --hf-radius-lg: 12px;

  --hf-shadow-dropdown: 0 4px 10px rgba(0, 0, 0, 0.08);
  --hf-shadow-drawer: -6px 0 16px rgba(0, 0, 0, 0.08);

  --hf-gap-page: 16px;
  --hf-gap-section: 12px;
}
```

- [ ] **Step 7: 写 `src/styles/reset.css`**

```css
/* web/src/styles/reset.css */
* { box-sizing: border-box; }
html, body, #app { height: 100%; margin: 0; }
body {
  font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'PingFang SC', 'Microsoft YaHei', sans-serif;
  color: var(--hf-color-text-primary);
  background: var(--hf-bg-page);
}
```

- [ ] **Step 8: 写 `src/styles/element-overrides.scss`**

```scss
/* web/src/styles/element-overrides.scss */
:root {
  --el-color-primary: var(--hf-color-primary);
  --el-color-primary-light-3: var(--hf-color-primary-hover);
  --el-color-primary-light-9: var(--hf-color-primary-light);
  --el-border-radius-base: var(--hf-radius-sm);
  --el-text-color-primary: var(--hf-color-text-primary);
  --el-text-color-regular: var(--hf-color-text-regular);
  --el-border-color: var(--hf-border-default);
  --el-fill-color-blank: var(--hf-bg-surface);
}
```

- [ ] **Step 9: 改 `src/main.ts` 引入样式 + UnoCSS + MSW 占位**

```ts
// web/src/main.ts
import { createApp } from 'vue'
import { createPinia } from 'pinia'
import ElementPlus from 'element-plus'
import 'element-plus/dist/index.css'
import 'virtual:uno.css'
import './styles/reset.css'
import './styles/tokens.css'
import './styles/element-overrides.scss'
import App from './App.vue'
import router from './router'

async function bootstrap() {
  if (import.meta.env.VITE_USE_MOCK === 'true' && import.meta.env.DEV) {
    const { worker } = await import('./mocks/browser')
    await worker.start({ onUnhandledRequest: 'bypass' })
  }
  const app = createApp(App)
  app.use(createPinia())
  app.use(router)
  app.use(ElementPlus)
  app.mount('#app')
}

bootstrap()
```

> `./mocks/browser` 在 Task 2 创建;本任务先不验证 dev 启动,Task 2 完成后再联调。

- [ ] **Step 10: 登记 `CLAUDE.md` §3.3 依赖**

在 `CLAUDE.md` §3.3 表格末尾确认已有 `@element-plus/icons-vue` 行;新增行(若缺失):
```
| CSS 引擎 | UnoCSS | 原子类布局/间距,颜色走 token |
| Mock | MSW | dev Service Worker 拦截 |
| SSE | @microsoft/fetch-event-source | POST+header+中断 |
| Markdown | markdown-it + highlight.js | 对话渲染 |
| 日期 | dayjs | 日志/时间 |
```

- [ ] **Step 11: 验证**

Run:
```bash
cd web && pnpm install && pnpm build
```
Expected: `vue-tsc` 通过(此时 `mocks/browser` 不存在,但因 `import.meta.env.DEV` 在 build 时为 false,MSW import 被 tree-shake,不报错)。若 build 因 main.ts 动态 import 报错,先在 Task 2 完成后再验。

> 注:`pnpm build` 会执行 `vue-tsc -b`;动态 import 不存在的模块在 build(生产)态被 DCE,但类型检查可能仍解析。若报错,本任务先回退 main.ts 的 MSW 段落到 Task 2 一并验证。

- [ ] **Step 12: Commit**

```bash
git add web/package.json web/pnpm-lock.yaml web/vite.config.ts web/uno.config.ts \
  web/tsconfig.app.json web/.env.development web/src/styles web/src/main.ts CLAUDE.md
git commit -m "chore(web): 引入 UnoCSS/MSW/SSE/markdown 依赖与设计 token

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"
```

---

### Task 2: MSW 基础设施

**Files:**
- Create: `web/src/mocks/browser.ts`
- Create: `web/src/mocks/handlers.ts`
- Create: `web/public/mockServiceWorker.js`(MSW 生成)

**Interfaces:**
- Produces: `worker`(MSW Worker 实例,`main.ts` 消费)、`handlers` 数组(各域 handler 聚合点)。

- [ ] **Step 1: 生成 MSW worker 脚本**

Run:
```bash
cd web && pnpm exec msw init public/ --save
```
Expected: 生成 `web/public/mockServiceWorker.js`,并在 package.json 加 `"msw": {"workerDirectory": "public"}`。

- [ ] **Step 2: 写 `src/mocks/browser.ts`**

```ts
// web/src/mocks/browser.ts
import { setupWorker } from 'msw/browser'
import { handlers } from './handlers'

export const worker = setupWorker(...handlers)
```

- [ ] **Step 3: 写 `src/mocks/handlers.ts`(空聚合,后续 Task 9 填充)**

```ts
// web/src/mocks/handlers.ts
import type { HttpHandler } from 'msw'
import { authHandlers } from './handlers/auth'
import { usersHandlers } from './handlers/users'
import { providersHandlers } from './handlers/providers'
import { apiKeysHandlers } from './handlers/apiKeys'
import { appsHandlers } from './handlers/apps'
import { conversationsHandlers } from './handlers/conversations'
import { datasetsHandlers } from './handlers/datasets'
import { mcpToolsHandlers } from './handlers/mcpTools'
import { workflowsHandlers } from './handlers/workflows'
import { logsHandlers } from './handlers/logs'
import { systemHandlers } from './handlers/system'
import { filesHandlers } from './handlers/files'

export const handlers: HttpHandler[] = [
  ...authHandlers,
  ...usersHandlers,
  ...providersHandlers,
  ...apiKeysHandlers,
  ...appsHandlers,
  ...conversationsHandlers,
  ...datasetsHandlers,
  ...mcpToolsHandlers,
  ...workflowsHandlers,
  ...logsHandlers,
  ...systemHandlers,
  ...filesHandlers,
]
```

> 依赖的各 `handlers/*.ts` 在 Task 9 创建。本任务先建占位以让 `pnpm build` 通过 —— 见 Step 4。

- [ ] **Step 4: 占位 handler 模块(让聚合可编译)**

为每个域建最小占位文件,内容统一:
```ts
// web/src/mocks/handlers/auth.ts (及其余 11 个,同样模板)
import type { HttpHandler } from 'msw'
export const authHandlers: HttpHandler[] = []
```
对 `users/providers/apiKeys/apps/conversations/datasets/mcpTools/workflows/logs/system/files` 各建一份,导出对应名 `xxxHandlers`。

- [ ] **Step 5: 验证**

Run:
```bash
cd web && pnpm build
```
Expected: 通过。再 `pnpm dev`,浏览器控制台应见 `[MSW] Mocking enabled.`(因 handlers 为空,请求 bypass 到 vite proxy,登录会 404 —— 正常,后续 Task 8/9 填)。

- [ ] **Step 6: Commit**

```bash
git add web/public/mockServiceWorker.js web/src/mocks web/package.json
git commit -m "feat(web): MSW 基础设施与 handler 聚合骨架

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"
```

---

### Task 3: API 层(client 扩展 + sse + 全域 api/*.ts)

**Files:**
- Modify: `web/src/api/client.ts`
- Modify: `web/src/api/auth.ts`
- Create: `web/src/api/sse.ts`
- Create: `web/src/api/{users,providers,apiKeys,apps,conversations,datasets,mcpTools,workflows,files,system}.ts`

**Interfaces:**
- Consumes: `docs/dev/frontend-api-contract.md`(类型与签名权威源)
- Produces: 所有 `api/*.ts` 导出的类型与函数(后续 views/composables/mocks 全部消费)。`StreamHandlers` 类型供 `useStreamChat` 与各 SSE 函数共用。

- [ ] **Step 1: 扩展 `client.ts` 支持 multipart**

在 `web/src/api/client.ts` 末尾 `export default client` 前插入一个便捷上传方法,并放宽单次请求的 Content-Type 由 FormData 自动设置:

```ts
// 追加到 web/src/api/client.ts
// 文件上传:让 axios 自动设置 multipart boundary,不强制 JSON。
export async function upload<T>(url: string, file: File, extra?: Record<string, string>): Promise<T> {
  const form = new FormData()
  form.append('file', file)
  if (extra) for (const [k, v] of Object.entries(extra)) form.append(k, v)
  const resp = await client.post<T>(url, form, {
    headers: { 'Content-Type': 'multipart/form-data' },
  })
  return resp.data
}
```

- [ ] **Step 2: 补全 `auth.ts`**

替换 `web/src/api/auth.ts` 全文:

```ts
// web/src/api/auth.ts
import client from './client'

export interface LoginReq { username: string; password: string }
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
export interface ChangePasswordReq { old_password: string; new_password: string }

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
```

> `stores/auth.ts` 的 `CurrentUser` 类型保持兼容(它已内联 `{id,username,role,created_at}`)。把 `stores/auth.ts` 的 `CurrentUser` 改为 `import type { User } from '../api/auth'` 并 `export type CurrentUser = User`,消除重复定义。注意 `User` 含 `disabled`,Login 页用的字段不受影响。

- [ ] **Step 3: 写 `sse.ts`(fetch-event-source 封装)**

```ts
// web/src/api/sse.ts
import { fetchEventSource } from '@microsoft/fetch-event-source'
import { useAuthStore } from '../stores/auth'

export interface StreamHandlers {
  onMessage?: (data: { delta: string; message_id?: string }) => void
  onUsage?: (data: { prompt: number; completion: number }) => void
  onToolCall?: (data: { tool_id: number; name: string; args: unknown; result?: unknown }) => void
  onRetrieval?: (data: { hits: { chunk_id: number; document_id: number; content: string; score: number }[] }) => void
  onDone?: (data: { message_id?: string; tokens?: { prompt: number; completion: number } }) => void
  onError?: (data: { code: string; message: string }) => void
}

const API_BASE = import.meta.env.VITE_API_BASE_URL || '/api'

/**
 * 发起 SSE POST 请求。返回 AbortController,调用 .abort() 中断。
 * MSW 拦截时同样走 fetch,被 handler 捕获。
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
```

- [ ] **Step 4: 写 `users.ts`**

```ts
// web/src/api/users.ts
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
```

- [ ] **Step 5: 写 `providers.ts`**

```ts
// web/src/api/providers.ts
import client from './client'
import type { PageResp } from './users'

export type ProviderKind = 'openai-compatible' | 'anthropic' | 'gemini' | 'ollama'
export type ModelKind = 'llm' | 'embedding'

export interface ModelProvider {
  id: number; name: string; kind: ProviderKind; base_url: string
  api_key_hint: string; enabled: boolean; model_count: number; created_at: string
}
export interface ProviderModel {
  id: number; provider_id: number; name: string; kind: ModelKind
  context_window?: number; embedding_dim?: number | null
  enabled: boolean; is_default: boolean
}
export interface CreateProviderReq { name: string; kind: ProviderKind; base_url: string; api_key: string }
export interface UpdateProviderReq { base_url?: string; api_key?: string; enabled?: boolean }
export interface CreateProviderModelReq {
  name: string; kind: ModelKind; context_window?: number; embedding_dim?: number; is_default?: boolean
}
export interface ProviderTestResult {
  ok: boolean; latency_ms?: number; error?: { code: string; message: string }
}

export async function listProviders(): Promise<PageResp<ModelProvider>> {
  const resp = await client.get<PageResp<ModelProvider>>('/model-providers')
  return resp.data
}
export async function createProvider(req: CreateProviderReq): Promise<ModelProvider> {
  const resp = await client.post<ModelProvider>('/model-providers', req)
  return resp.data
}
export async function getProvider(id: number): Promise<ModelProvider & { models: ProviderModel[] }> {
  const resp = await client.get<ModelProvider & { models: ProviderModel[] }>(`/model-providers/${id}`)
  return resp.data
}
export async function updateProvider(id: number, patch: UpdateProviderReq): Promise<ModelProvider> {
  const resp = await client.patch<ModelProvider>(`/model-providers/${id}`, patch)
  return resp.data
}
export async function deleteProvider(id: number): Promise<void> {
  await client.delete(`/model-providers/${id}`)
}
export async function testProvider(id: number): Promise<ProviderTestResult> {
  const resp = await client.post<ProviderTestResult>(`/model-providers/${id}/test`)
  return resp.data
}
export async function listProviderModels(id: number): Promise<ProviderModel[]> {
  const resp = await client.get<{ items: ProviderModel[] }>(`/model-providers/${id}/models`)
  return resp.data.items
}
export async function createProviderModel(id: number, req: CreateProviderModelReq): Promise<ProviderModel> {
  const resp = await client.post<ProviderModel>(`/model-providers/${id}/models`, req)
  return resp.data
}
export async function updateProviderModel(
  id: number, modelId: number,
  patch: Partial<Pick<ProviderModel, 'enabled' | 'is_default' | 'context_window'>>,
): Promise<ProviderModel> {
  const resp = await client.patch<ProviderModel>(`/model-providers/${id}/models/${modelId}`, patch)
  return resp.data
}
export async function deleteProviderModel(id: number, modelId: number): Promise<void> {
  await client.delete(`/model-providers/${id}/models/${modelId}`)
}
```

- [ ] **Step 6: 写 `apiKeys.ts`**

```ts
// web/src/api/apiKeys.ts
import client from './client'
import type { PageResp } from './users'

export interface ApiKey {
  id: number; name: string; prefix: string; enabled: boolean
  user_id: number; expires_at: string | null; created_at: string
}
export interface CreateApiKeyReq { name: string; scope?: { app_ids?: number[] }; expires_at?: string }
export interface CreateApiKeyResp extends ApiKey { secret: string }

export async function listApiKeys(params: { user_id?: number } = {}): Promise<PageResp<ApiKey>> {
  const resp = await client.get<PageResp<ApiKey>>('/api-keys', { params })
  return resp.data
}
export async function createApiKey(req: CreateApiKeyReq): Promise<CreateApiKeyResp> {
  const resp = await client.post<CreateApiKeyResp>('/api-keys', req)
  return resp.data
}
export async function deleteApiKey(id: number): Promise<void> {
  await client.delete(`/api-keys/${id}`)
}
```

- [ ] **Step 7: 写 `apps.ts`**

```ts
// web/src/api/apps.ts
import client from './client'
import type { PageResp } from './users'
import type { StreamHandlers } from './sse'
import { streamPost } from './sse'
import type { McpTool } from './mcpTools'

export type AppType = 'chat' | 'agent' | 'workflow'
export interface App {
  id: number; name: string; type: AppType; description: string
  owner_id: number; provider_model_id: number | null
  system_prompt: string; config: Record<string, unknown>
  published: boolean; created_at: string; provider_model_name?: string
}
export interface CreateAppReq {
  name: string; type: AppType; description?: string; provider_model_id?: number
  system_prompt?: string; config?: Record<string, unknown>
}
export type UpdateAppReq = Partial<CreateAppReq>
export interface AgentConfig {
  max_iterations: number; tool_ids: number[]; dataset_ids: number[]
  temperature?: number; top_p?: number
}
export interface AppPreviewReq {
  messages: { role: 'user' | 'assistant' | 'system'; content: string }[]
  system_prompt_override?: string; config_override?: Record<string, unknown>; dataset_ids?: number[]
}

export async function listApps(params: { page?: number; page_size?: number; type?: AppType; q?: string } = {}): Promise<PageResp<App>> {
  const resp = await client.get<PageResp<App>>('/apps', { params })
  return resp.data
}
export async function createApp(req: CreateAppReq): Promise<App> {
  const resp = await client.post<App>('/apps', req)
  return resp.data
}
export async function getApp(id: number): Promise<App> {
  const resp = await client.get<App>(`/apps/${id}`)
  return resp.data
}
export async function updateApp(id: number, patch: UpdateAppReq): Promise<App> {
  const resp = await client.patch<App>(`/apps/${id}`, patch)
  return resp.data
}
export async function deleteApp(id: number): Promise<void> {
  await client.delete(`/apps/${id}`)
}
export async function publishApp(id: number): Promise<App> {
  const resp = await client.post<App>(`/apps/${id}/publish`)
  return resp.data
}
export async function copyApp(id: number, req: { name: string }): Promise<App> {
  const resp = await client.post<App>(`/apps/${id}/copy`, req)
  return resp.data
}
export async function getAgentConfig(id: number): Promise<AgentConfig> {
  const resp = await client.get<AgentConfig>(`/apps/${id}/agent-config`)
  return resp.data
}
export async function putAgentConfig(id: number, cfg: AgentConfig): Promise<AgentConfig> {
  const resp = await client.put<AgentConfig>(`/apps/${id}/agent-config`, cfg)
  return resp.data
}
export async function getAppTools(id: number): Promise<McpTool[]> {
  const resp = await client.get<{ items: McpTool[] }>(`/apps/${id}/tools`)
  return resp.data.items
}
export async function putAppTools(id: number, req: { tool_ids: number[] }): Promise<void> {
  await client.put(`/apps/${id}/tools`, req)
}
export function previewStream(id: number, req: AppPreviewReq, handlers: StreamHandlers): AbortController {
  return streamPost(`/apps/${id}/preview/stream`, req, handlers)
}
```

- [ ] **Step 8: 写 `conversations.ts`**

```ts
// web/src/api/conversations.ts
import client from './client'
import type { StreamHandlers } from './sse'
import { streamPost } from './sse'

export interface KeysetResp<T> { items: T[]; next_cursor: string | null; has_more: boolean }

export interface Conversation {
  id: number; app_id: number; user_id: number; title: string | null; pinned: boolean
  message_count: number; last_message_at: string | null; created_at: string
}
export interface Message {
  id: string; conversation_id: number; app_id: number; user_id: number
  role: 'user' | 'assistant' | 'system' | 'tool'; content: string
  tokens?: { prompt: number; completion: number }
  latency_ms?: number; cost?: number; error_code?: string | null; created_at: string
}
export interface ChatStreamReq {
  content: string; files?: string[]; dataset_ids_override?: number[]; client_message_id?: string
}

export async function listConversations(params: { app_id?: number; limit?: number; cursor?: string } = {}): Promise<KeysetResp<Conversation>> {
  const resp = await client.get<KeysetResp<Conversation>>('/conversations', { params })
  return resp.data
}
export async function createConversation(appId: number, req: { title?: string } = {}): Promise<Conversation> {
  const resp = await client.post<Conversation>(`/apps/${appId}/conversations`, req)
  return resp.data
}
export async function getConversation(id: number): Promise<Conversation> {
  const resp = await client.get<Conversation>(`/conversations/${id}`)
  return resp.data
}
export async function updateConversation(id: number, patch: { title?: string; pinned?: boolean }): Promise<Conversation> {
  const resp = await client.patch<Conversation>(`/conversations/${id}`, patch)
  return resp.data
}
export async function deleteConversation(id: number): Promise<void> {
  await client.delete(`/conversations/${id}`)
}
export async function listMessages(id: number, params: { limit?: number; cursor?: string } = {}): Promise<KeysetResp<Message>> {
  const resp = await client.get<KeysetResp<Message>>(`/conversations/${id}/messages`, { params })
  return resp.data
}
export function chatStream(id: number, req: ChatStreamReq, handlers: StreamHandlers): AbortController {
  return streamPost(`/conversations/${id}/chat/stream`, req, handlers)
}
export function regenerateStream(id: number, handlers: StreamHandlers): AbortController {
  return streamPost(`/conversations/${id}/regenerate/stream`, {}, handlers)
}
export async function stopConversation(id: number): Promise<void> {
  await client.post(`/conversations/${id}/stop`)
}
```

> `PageResp` 定义在 `users.ts`;`KeysetResp` 定义在此并供 `datasets`/`workflows` 复用(从对应文件 re-export 或直接 import)。`datasets.ts` 与 `workflows.ts` 用 `import type { KeysetResp } from './conversations'`。

- [ ] **Step 9: 写 `datasets.ts`**

```ts
// web/src/api/datasets.ts
import client from './client'
import { upload } from './client'
import type { PageResp } from './users'
import type { KeysetResp } from './conversations'

export interface Dataset {
  id: number; name: string; description: string
  embedding_model: string; embedding_dim: number
  owner_id: number; created_at: string; document_count?: number
}
export interface DatasetDetail extends Dataset {
  document_count: number; chunk_count: number; size_bytes: number
}
export interface CreateDatasetReq {
  name: string; description?: string; embedding_model: string; embedding_dim: number
}
export type DocumentStatus = 'pending' | 'parsing' | 'chunking' | 'embedding' | 'indexed' | 'failed'
export interface Document {
  id: number; dataset_id: number; filename: string; mime_type: string; size_bytes: number
  status: DocumentStatus; chunk_count: number; error_message: string | null; created_at: string
}
export interface DocumentChunk {
  id: number; document_id: number; dataset_id: number; content: string
  token_count: number; metadata: Record<string, unknown>; created_at: string
}
export interface RetrievalHit { chunk_id: number; document_id: number; content: string; score: number }

export async function listDatasets(params: { page?: number; page_size?: number; q?: string } = {}): Promise<PageResp<Dataset>> {
  const resp = await client.get<PageResp<Dataset>>('/datasets', { params })
  return resp.data
}
export async function createDataset(req: CreateDatasetReq): Promise<Dataset> {
  const resp = await client.post<Dataset>('/datasets', req)
  return resp.data
}
export async function getDataset(id: number): Promise<DatasetDetail> {
  const resp = await client.get<DatasetDetail>(`/datasets/${id}`)
  return resp.data
}
export async function updateDataset(id: number, patch: { name?: string; description?: string }): Promise<Dataset> {
  const resp = await client.patch<Dataset>(`/datasets/${id}`, patch)
  return resp.data
}
export async function deleteDataset(id: number): Promise<void> {
  await client.delete(`/datasets/${id}`)
}
export async function listDocuments(id: number, params: { page?: number; page_size?: number } = {}): Promise<PageResp<Document>> {
  const resp = await client.get<PageResp<Document>>(`/datasets/${id}/documents`, { params })
  return resp.data
}
export async function uploadDocument(id: number, file: File): Promise<Document> {
  return upload<Document>(`/datasets/${id}/documents`, file)
}
export async function getDocument(id: number, docId: number): Promise<Document> {
  const resp = await client.get<Document>(`/datasets/${id}/documents/${docId}`)
  return resp.data
}
export async function deleteDocument(id: number, docId: number): Promise<void> {
  await client.delete(`/datasets/${id}/documents/${docId}`)
}
export async function reindexDocument(id: number, docId: number): Promise<Document> {
  const resp = await client.post<Document>(`/datasets/${id}/documents/${docId}/reindex`)
  return resp.data
}
export async function listChunks(id: number, docId: number, params: { limit?: number; cursor?: string } = {}): Promise<KeysetResp<DocumentChunk>> {
  const resp = await client.get<KeysetResp<DocumentChunk>>(`/datasets/${id}/documents/${docId}/chunks`, { params })
  return resp.data
}
export async function updateChunk(chunkId: number, patch: { content?: string; metadata?: Record<string, unknown> }): Promise<DocumentChunk> {
  const resp = await client.patch<DocumentChunk>(`/document-chunks/${chunkId}`, patch)
  return resp.data
}
export async function retrievalTest(id: number, req: { query: string; top_k?: number }): Promise<{ hits: RetrievalHit[] }> {
  const resp = await client.post<{ hits: RetrievalHit[] }>(`/datasets/${id}/retrieval-test`, req)
  return resp.data
}
```

- [ ] **Step 10: 写 `mcpTools.ts`**

```ts
// web/src/api/mcpTools.ts
import client from './client'
import type { PageResp } from './users'

export type ToolKind = 'builtin' | 'mcp' | 'openapi'
export interface McpTool {
  id: number; name: string; description: string; kind: ToolKind; enabled: boolean
  schema: Record<string, unknown>; auth_config?: Record<string, unknown>; created_at: string
}
export interface CreateMcpToolReq {
  name: string; description?: string; kind: ToolKind
  schema: Record<string, unknown>; auth_config?: Record<string, unknown>
}

export async function listMcpTools(params: { page?: number; page_size?: number } = {}): Promise<PageResp<McpTool>> {
  const resp = await client.get<PageResp<McpTool>>('/mcp-tools', { params })
  return resp.data
}
export async function createMcpTool(req: CreateMcpToolReq): Promise<McpTool> {
  const resp = await client.post<McpTool>('/mcp-tools', req)
  return resp.data
}
export async function getMcpTool(id: number): Promise<McpTool> {
  const resp = await client.get<McpTool>(`/mcp-tools/${id}`)
  return resp.data
}
export async function updateMcpTool(id: number, patch: Partial<CreateMcpToolReq> & { enabled?: boolean }): Promise<McpTool> {
  const resp = await client.patch<McpTool>(`/mcp-tools/${id}`, patch)
  return resp.data
}
export async function deleteMcpTool(id: number): Promise<void> {
  await client.delete(`/mcp-tools/${id}`)
}
export async function invokeMcpTool(id: number, req: { args: Record<string, unknown> }): Promise<{ result: unknown }> {
  const resp = await client.post<{ result: unknown }>(`/mcp-tools/${id}/invoke`, req)
  return resp.data
}
```

- [ ] **Step 11: 写 `workflows.ts`**

```ts
// web/src/api/workflows.ts
import client from './client'
import type { PageResp } from './users'
import type { KeysetResp } from './conversations'
import type { StreamHandlers } from './sse'
import { streamPost } from './sse'

export type NodeType = 'start' | 'end' | 'llm' | 'retrieval' | 'http' | 'if_else' | 'code' | 'variable_assigner'
export interface WorkflowNode { id: string; type: NodeType; data: Record<string, unknown> }
export interface WorkflowEdge { id: string; source: string; target: string; source_handle?: string; target_handle?: string }
export interface WorkflowDSL { nodes: WorkflowNode[]; edges: WorkflowEdge[] }

export interface Workflow {
  id: number; app_id: number; name: string; description: string
  latest_version: number; active_version: number | null; created_at: string
}
export interface WorkflowDetail extends Workflow { dsl: WorkflowDSL }
export interface CreateWorkflowReq { app_id: number; name: string; description?: string; dsl?: WorkflowDSL }
export interface WorkflowVersion {
  workflow_id: number; version: number; status: 'draft' | 'active' | 'archived'
  dsl: WorkflowDSL; created_by: number; created_at: string
}
export interface WorkflowRun {
  id: string; workflow_id: number; version: number
  status: 'running' | 'succeeded' | 'failed' | 'canceled'
  inputs: Record<string, unknown>; outputs: Record<string, unknown> | null
  error?: { code: string; message: string } | null
  started_at: string; finished_at: string | null; duration_ms: number
}
export interface WorkflowRunStep {
  run_id: string; node_id: string; node_type: NodeType
  status: 'pending' | 'running' | 'succeeded' | 'failed' | 'skipped'
  inputs: Record<string, unknown>; outputs: Record<string, unknown>
  error?: { code: string; message: string } | null
  started_at: string; finished_at: string | null
}
export interface WorkflowRunReq { inputs: Record<string, unknown>; version?: number }

export async function listWorkflows(params: { page?: number; page_size?: number } = {}): Promise<PageResp<Workflow>> {
  const resp = await client.get<PageResp<Workflow>>('/workflows', { params })
  return resp.data
}
export async function createWorkflow(req: CreateWorkflowReq): Promise<WorkflowDetail> {
  const resp = await client.post<WorkflowDetail>('/workflows', req)
  return resp.data
}
export async function getWorkflow(id: number): Promise<WorkflowDetail> {
  const resp = await client.get<WorkflowDetail>(`/workflows/${id}`)
  return resp.data
}
export async function updateWorkflow(id: number, patch: Partial<CreateWorkflowReq>): Promise<WorkflowDetail> {
  const resp = await client.patch<WorkflowDetail>(`/workflows/${id}`, patch)
  return resp.data
}
export async function deleteWorkflow(id: number): Promise<void> {
  await client.delete(`/workflows/${id}`)
}
export async function listWorkflowVersions(id: number): Promise<WorkflowVersion[]> {
  const resp = await client.get<{ items: WorkflowVersion[] }>(`/workflows/${id}/versions`)
  return resp.data.items
}
export async function getWorkflowVersion(id: number, version: number): Promise<WorkflowVersion> {
  const resp = await client.get<WorkflowVersion>(`/workflows/${id}/versions/${version}`)
  return resp.data
}
export async function publishWorkflowVersion(id: number, version: number): Promise<WorkflowVersion> {
  const resp = await client.post<WorkflowVersion>(`/workflows/${id}/versions/${version}/publish`)
  return resp.data
}
export async function runWorkflow(id: number, req: WorkflowRunReq): Promise<WorkflowRun> {
  const resp = await client.post<WorkflowRun>(`/workflows/${id}/runs`, req)
  return resp.data
}
export function runWorkflowStream(id: number, req: WorkflowRunReq, handlers: StreamHandlers): AbortController {
  return streamPost(`/workflows/${id}/runs/stream`, req, handlers)
}
export async function listWorkflowRuns(params: { workflow_id?: number; limit?: number; cursor?: string } = {}): Promise<KeysetResp<WorkflowRun>> {
  const resp = await client.get<KeysetResp<WorkflowRun>>('/workflow-runs', { params })
  return resp.data
}
export async function getWorkflowRun(runId: string): Promise<WorkflowRun & { steps: WorkflowRunStep[] }> {
  const resp = await client.get<WorkflowRun & { steps: WorkflowRunStep[] }>(`/workflow-runs/${runId}`)
  return resp.data
}
export async function getWorkflowRunSteps(runId: string): Promise<WorkflowRunStep[]> {
  const resp = await client.get<{ items: WorkflowRunStep[] }>(`/workflow-runs/${runId}/steps`)
  return resp.data.items
}
export async function cancelWorkflowRun(runId: string): Promise<void> {
  await client.post(`/workflow-runs/${runId}/cancel`)
}
```

- [ ] **Step 12: 写 `files.ts`**

```ts
// web/src/api/files.ts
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
```

- [ ] **Step 13: 写 `system.ts`**

```ts
// web/src/api/system.ts
import client from './client'

export interface SystemInfo { version: string; build_time: string; commit: string }
export interface SystemMetrics {
  apps: number; datasets: number; conversations_today: number
  tokens_today: number; active_providers: number
}

export async function getSystemInfo(): Promise<SystemInfo> {
  const resp = await client.get<SystemInfo>('/system/info')
  return resp.data
}
export async function getSystemMetrics(): Promise<SystemMetrics> {
  const resp = await client.get<SystemMetrics>('/system/metrics')
  return resp.data
}
```

- [ ] **Step 14: 验证**

Run:
```bash
cd web && pnpm build
```
Expected: `vue-tsc` 通过。常见报错:`apps.ts` import `McpTool`、`datasets.ts`/`workflows.ts` import `KeysetResp` —— 确保对应文件已创建且导出。

- [ ] **Step 15: Commit**

```bash
git add web/src/api
git commit -m "feat(web): API 层全域类型与函数签名(对齐 frontend-api-contract)

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"
```

---

### Task 4: composables、utils 与 stores 扩展

**Files:**
- Create: `web/src/utils/format.ts`
- Create: `web/src/composables/useStreamChat.ts`
- Create: `web/src/composables/usePagination.ts`
- Modify: `web/src/stores/app.ts`

**Interfaces:**
- Consumes: `api/sse.ts` 的 `StreamHandlers`、`api/conversations.ts` 的 `chatStream`
- Produces: `formatDateTime`/`formatBytes`、`useStreamChat`(聊天页消费)、`usePagination`(列表页消费)、`app.sidebarCollapsed`(MainLayout 消费)。

- [ ] **Step 1: 写 `utils/format.ts`**

```ts
// web/src/utils/format.ts
import dayjs from 'dayjs'

export function formatDateTime(s: string | null | undefined): string {
  if (!s) return '-'
  return dayjs(s).format('YYYY-MM-DD HH:mm')
}

export function formatBytes(n: number | null | undefined): string {
  if (n == null) return '-'
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  if (n < 1024 * 1024 * 1024) return `${(n / 1024 / 1024).toFixed(1)} MB`
  return `${(n / 1024 / 1024 / 1024).toFixed(1)} GB`
}
```

- [ ] **Step 2: 写 `composables/useStreamChat.ts`**

```ts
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
```

- [ ] **Step 3: 写 `composables/usePagination.ts`**

```ts
// web/src/composables/usePagination.ts
import { reactive } from 'vue'

// page-based 分页(管理列表)。
export function usePagination(defaultSize = 20) {
  const pager = reactive({ page: 1, page_size: defaultSize, total: 0 })
  function setTotal(n: number) { pager.total = n }
  function reset() { pager.page = 1 }
  return { pager, setTotal, reset }
}
```

- [ ] **Step 4: 扩展 `stores/app.ts`**

替换 `web/src/stores/app.ts` 全文:

```ts
// web/src/stores/app.ts
import { defineStore } from 'pinia'
import { ref } from 'vue'

const COLLAPSE_KEY = 'hify.sidebarCollapsed'

export const useAppStore = defineStore('app', () => {
  const initialized = ref(false)
  const sidebarCollapsed = ref(localStorage.getItem(COLLAPSE_KEY) === 'true')

  function markInitialized() { initialized.value = true }
  function toggleSidebar() {
    sidebarCollapsed.value = !sidebarCollapsed.value
    localStorage.setItem(COLLAPSE_KEY, String(sidebarCollapsed.value))
  }

  return { initialized, sidebarCollapsed, markInitialized, toggleSidebar }
})
```

- [ ] **Step 5: 验证**

Run: `cd web && pnpm build`
Expected: 通过。

- [ ] **Step 6: Commit**

```bash
git add web/src/utils web/src/composables web/src/stores/app.ts
git commit -m "feat(web): composables(useStreamChat/usePagination)、format utils、app store 侧栏态

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"
```

---

### Task 5: 路由表与守卫

**Files:**
- Modify: `web/src/router/index.ts`

**Interfaces:**
- Produces: 11 模块路由(带 `requiresAuth`/`requiresAdmin`/`title`),守卫按 frontend-spec §6.2(admin 越权跳 `/dashboard` + 提示)。

- [ ] **Step 1: 替换 `router/index.ts` 全文**

```ts
// web/src/router/index.ts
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
```

> 各 view 文件在 Phase 2 创建;本任务后 `pnpm build` 会因 view 文件缺失而失败 —— **本任务不单独验证 build**,与 Task 6/7 一并在 Phase 2 第一页落地后验证。若想立即通过 build,可临时建各 view 为空 `<template><div/></template>` 占位,但更推荐直接进 Task 6。

- [ ] **Step 2: Commit(随 Task 6 一起)**

---

### Task 6: MainLayout + 通用组件

**Files:**
- Create: `web/src/layouts/MainLayout.vue`
- Create: `web/src/components/PageContainer.vue`
- Create: `web/src/components/StatCard.vue`
- Create: `web/src/components/RoleTag.vue`
- Create: `web/src/components/MarkdownView.vue`

**Interfaces:**
- Consumes: `stores/auth`、`stores/app`、`router`
- Produces: `MainLayout`(router 根布局)、`PageContainer`(props: `title`/slot `actions` + 默认)、`StatCard`(props: `title`/`value`/`icon`)、`RoleTag`(props: `role`)、`MarkdownView`(props: `content`)。

- [ ] **Step 1: 写 `MainLayout.vue`**

```vue
<!-- web/src/layouts/MainLayout.vue -->
<template>
  <el-container class="main-layout">
    <el-aside :width="collapsed ? '64px' : '220px'" class="sidebar">
      <div class="logo">
        <span class="logo-mark">H</span>
        <span v-if="!collapsed" class="logo-text">Hify</span>
      </div>
      <el-menu
        :default-active="activeMenu"
        :collapse="collapsed"
        :collapse-transition="false"
        router
        class="side-menu"
      >
        <el-menu-item-group title="工作台">
          <el-menu-item index="/dashboard"><el-icon><Odometer /></el-icon><template #title>仪表盘</template></el-menu-item>
        </el-menu-item-group>
        <el-menu-item-group title="应用">
          <el-menu-item index="/apps"><el-icon><Grid /></el-icon><template #title>应用管理</template></el-menu-item>
          <el-menu-item index="/chat"><el-icon><ChatDotRound /></el-icon><template #title>聊天</template></el-menu-item>
          <el-menu-item index="/workflows"><el-icon><Share /></el-icon><template #title>工作流</template></el-menu-item>
        </el-menu-item-group>
        <el-menu-item-group title="知识">
          <el-menu-item index="/datasets"><el-icon><Files /></el-icon><template #title>知识库</template></el-menu-item>
        </el-menu-item-group>
        <el-menu-item-group v-if="auth.isAdmin" title="管理">
          <el-menu-item index="/providers"><el-icon><Connection /></el-icon><template #title>模型配置</template></el-menu-item>
          <el-menu-item index="/mcp-tools"><el-icon><Tools /></el-icon><template #title>MCP 工具</template></el-menu-item>
          <el-menu-item index="/logs"><el-icon><Document /></el-icon><template #title>会话日志</template></el-menu-item>
          <el-menu-item index="/users"><el-icon><User /></el-icon><template #title>用户管理</template></el-menu-item>
        </el-menu-item-group>
        <el-menu-item-group title="设置">
          <el-menu-item index="/api-keys"><el-icon><Key /></el-icon><template #title>API Key</template></el-menu-item>
          <el-menu-item index="/settings"><el-icon><Setting /></el-icon><template #title>个人设置</template></el-menu-item>
        </el-menu-item-group>
      </el-menu>
    </el-aside>

    <el-container>
      <el-header class="topbar">
        <el-icon class="collapse-btn" @click="app.toggleSidebar()"><Fold v-if="!collapsed" /><Expand v-else /></el-icon>
        <div class="spacer" />
        <el-dropdown>
          <span class="user-menu">
            <span>{{ auth.user?.username }}</span>
            <RoleTag v-if="auth.user" :role="auth.user.role" />
            <el-icon><ArrowDown /></el-icon>
          </span>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item @click="router.push('/settings')">个人设置</el-dropdown-item>
              <el-dropdown-item divided @click="onLogout">退出登录</el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
      </el-header>
      <el-main class="content"><router-view /></el-main>
    </el-container>
  </el-container>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import { useAppStore } from '../stores/app'
import RoleTag from '../components/RoleTag.vue'
import {
  Odometer, Grid, ChatDotRound, Share, Files, Connection, Tools, Document, User,
  Key, Setting, Fold, Expand, ArrowDown,
} from '@element-plus/icons-vue'

const auth = useAuthStore()
const app = useAppStore()
const router = useRouter()
const route = useRoute()
const collapsed = computed(() => app.sidebarCollapsed)
const activeMenu = computed(() => '/' + (route.path.split('/')[1] ?? ''))

function onLogout() { auth.clear(); router.replace({ name: 'login' }) }
</script>

<style scoped>
.main-layout { height: 100vh; }
.sidebar { background: var(--hf-bg-surface); border-right: 1px solid var(--hf-border-default); transition: width 0.2s; overflow: hidden; }
.logo { height: 56px; display: flex; align-items: center; gap: 8px; padding: 0 16px; border-bottom: 1px solid var(--hf-border-light); }
.logo-mark { width: 28px; height: 28px; border-radius: var(--hf-radius-md); background: var(--hf-color-primary); color: #fff; display: flex; align-items: center; justify-content: center; font-weight: 700; }
.logo-text { font-weight: 600; font-size: 18px; color: var(--hf-color-text-primary); }
.side-menu { border-right: none; }
.topbar { height: 56px; display: flex; align-items: center; background: var(--hf-bg-surface); border-bottom: 1px solid var(--hf-border-default); padding: 0 16px; }
.collapse-btn { cursor: pointer; font-size: 18px; color: var(--hf-color-text-regular); }
.spacer { flex: 1; }
.user-menu { display: flex; align-items: center; gap: 8px; cursor: pointer; color: var(--hf-color-text-regular); }
.content { background: var(--hf-bg-page); padding: var(--hf-gap-page); overflow: auto; }
</style>
```

- [ ] **Step 2: 写 `PageContainer.vue`**

```vue
<!-- web/src/components/PageContainer.vue -->
<template>
  <div class="page-container">
    <div class="page-header">
      <h2 class="page-title">{{ title }}</h2>
      <div class="page-actions"><slot name="actions" /></div>
    </div>
    <div class="page-body"><slot /></div>
  </div>
</template>

<script setup lang="ts">
defineProps<{ title: string }>()
</script>

<style scoped>
.page-container { display: flex; flex-direction: column; gap: var(--hf-gap-section); }
.page-header { display: flex; align-items: center; justify-content: space-between; }
.page-title { margin: 0; font-size: 20px; color: var(--hf-color-text-primary); }
</style>
```

- [ ] **Step 3: 写 `StatCard.vue`**

```vue
<!-- web/src/components/StatCard.vue -->
<template>
  <el-card shadow="never" class="stat-card">
    <div class="stat-inner">
      <el-icon class="stat-icon"><component :is="icon" /></el-icon>
      <div>
        <div class="stat-value">{{ value }}</div>
        <div class="stat-title">{{ title }}</div>
      </div>
    </div>
  </el-card>
</template>

<script setup lang="ts">
import type { Component } from 'vue'
defineProps<{ title: string; value: string | number; icon: Component }>()
</script>

<style scoped>
.stat-card { border: 1px solid var(--hf-border-default); }
.stat-inner { display: flex; align-items: center; gap: 16px; }
.stat-icon { font-size: 32px; color: var(--hf-color-primary); }
.stat-value { font-size: 24px; font-weight: 700; color: var(--hf-color-text-primary); }
.stat-title { font-size: 13px; color: var(--hf-color-text-secondary); }
</style>
```

- [ ] **Step 4: 写 `RoleTag.vue`**

```vue
<!-- web/src/components/RoleTag.vue -->
<template>
  <el-tag :type="role === 'admin' ? 'danger' : 'info'" size="small" effect="light">
    {{ role === 'admin' ? '管理员' : '用户' }}
  </el-tag>
</template>

<script setup lang="ts">
defineProps<{ role: 'admin' | 'user' }>()
</script>
```

- [ ] **Step 5: 写 `MarkdownView.vue`**

```vue
<!-- web/src/components/MarkdownView.vue -->
<template>
  <div class="markdown-view" v-html="html" />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import MarkdownIt from 'markdown-it'
import hljs from 'highlight.js'
import 'highlight.js/styles/github.css'

const props = defineProps<{ content: string }>()

const md = new MarkdownIt({
  html: false, linkify: true, breaks: true,
  highlight(str, lang) {
    if (lang && hljs.getLanguage(lang)) {
      try { return `<pre><code class="hljs">${hljs.highlight(str, { language: lang }).value}</code></pre>` } catch { /* fallthrough */ }
    }
    return `<pre><code class="hljs">${md.utils.escapeHtml(str)}</code></pre>`
  },
})

const html = computed(() => md.render(props.content || ''))
</script>

<style scoped>
.markdown-view :deep(p) { margin: 8px 0; line-height: 1.7; }
.markdown-view :deep(pre) { background: var(--hf-bg-hover); border-radius: var(--hf-radius-sm); padding: 12px; overflow: auto; }
.markdown-view :deep(code) { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; }
</style>
```

- [ ] **Step 6: 验证(与 Task 5 联合)**

若 Phase 2 各 view 尚未创建,`pnpm build` 会报路由懒加载模块缺失。本任务先验证布局组件自身无类型错误:
Run: `cd web && pnpm exec vue-tsc --noEmit -p tsconfig.app.json 2>&1 | grep -v "Cannot find module '../views" | head`
Expected: 除 view 缺失外无其他类型错误。

- [ ] **Step 7: Commit(随 Phase 2 第一页一起,或此处单独)**

```bash
git add web/src/layouts web/src/components web/src/router/index.ts
git commit -m "feat(web): MainLayout 侧栏壳 + PageContainer/StatCard/RoleTag/MarkdownView 组件

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"
```

---

### Task 7: 登录页 token 样式化

**Files:**
- Modify: `web/src/views/auth/Login.vue`

- [ ] **Step 1: 把登录页裸色值替换为 token**

修改 `web/src/views/auth/Login.vue` 的 `<style scoped>`:
```css
.login-page { min-height: 100vh; display: flex; align-items: center; justify-content: center; background: var(--hf-bg-page); }
.login-card { width: 380px; border: 1px solid var(--hf-border-default); }
.login-card h1 { margin: 0; text-align: center; color: var(--hf-color-text-primary); }
.login-alert { margin: 0 0 16px 0; }
```

- [ ] **Step 2: 验证**

Run: `cd web && pnpm build`(待 Phase 2 view 就绪后整体验证)

- [ ] **Step 3: Commit(随 Phase 2)**

---

## Phase 1 — Mock fixtures 与 handlers

### Task 8: 静态 fixtures

**Files:**
- Create: `web/src/mocks/fixtures/{auth,users,providers,apiKeys,apps,conversations,datasets,mcpTools,workflows,logs,system}.ts`

**Interfaces:**
- Produces: 各域导出的 fixtures 数组/对象,handler 与 dashboard 共享。字段严格对齐 `api/*.ts` 类型。

- [ ] **Step 1: `fixtures/auth.ts`**

```ts
// web/src/mocks/fixtures/auth.ts
import type { User } from '../../api/auth'

export const adminUser: User = {
  id: 1, username: 'admin', role: 'admin', disabled: false, created_at: '2026-06-15T01:00:00Z',
}
export const normalUser: User = {
  id: 2, username: 'alice', role: 'user', disabled: false, created_at: '2026-06-20T03:00:00Z',
}

export function loginRespFor(username: string) {
  const user = username === 'alice' ? normalUser : adminUser
  return {
    access_token: `mock.${user.id}.${user.username}`,
    token_type: 'Bearer',
    expires_in: 86400,
    user,
  }
}
```

- [ ] **Step 2: `fixtures/users.ts`**

```ts
// web/src/mocks/fixtures/users.ts
import type { User } from '../../api/users'
export const users: User[] = [
  { id: 1, username: 'admin', role: 'admin', disabled: false, created_at: '2026-06-15T01:00:00Z' },
  { id: 2, username: 'alice', role: 'user', disabled: false, created_at: '2026-06-20T03:00:00Z' },
  { id: 3, username: 'bob', role: 'user', disabled: false, created_at: '2026-06-25T08:30:00Z' },
  { id: 4, username: 'carol', role: 'user', disabled: true, created_at: '2026-06-28T10:00:00Z' },
]
```

- [ ] **Step 3: `fixtures/providers.ts`**

```ts
// web/src/mocks/fixtures/providers.ts
import type { ModelProvider, ProviderModel } from '../../api/providers'

export const providers: ModelProvider[] = [
  { id: 1, name: 'OpenAI 生产', kind: 'openai-compatible', base_url: 'https://api.openai.com/v1', api_key_hint: 'sk-***a1b2', enabled: true, model_count: 2, created_at: '2026-06-16T02:00:00Z' },
  { id: 2, name: 'DeepSeek', kind: 'openai-compatible', base_url: 'https://api.deepseek.com/v1', api_key_hint: 'sk-***c3d4', enabled: true, model_count: 1, created_at: '2026-06-18T05:00:00Z' },
  { id: 3, name: '通义千问', kind: 'openai-compatible', base_url: 'https://dashscope.aliyuncs.com/compatible-mode/v1', api_key_hint: 'sk-***e5f6', enabled: false, model_count: 1, created_at: '2026-06-22T07:00:00Z' },
]

export const providerModels: ProviderModel[] = [
  { id: 11, provider_id: 1, name: 'gpt-4o-mini', kind: 'llm', context_window: 128000, enabled: true, is_default: true },
  { id: 12, provider_id: 1, name: 'text-embedding-3-small', kind: 'embedding', embedding_dim: 1536, enabled: true, is_default: true },
  { id: 21, provider_id: 2, name: 'deepseek-chat', kind: 'llm', context_window: 64000, enabled: true, is_default: true },
  { id: 31, provider_id: 3, name: 'qwen-plus', kind: 'llm', context_window: 128000, enabled: false, is_default: false },
]
```

- [ ] **Step 4: `fixtures/apiKeys.ts`**

```ts
// web/src/mocks/fixtures/apiKeys.ts
import type { ApiKey } from '../../api/apiKeys'
export const apiKeys: ApiKey[] = [
  { id: 1, name: '内部集成-生产', prefix: 'hify_a1b2', enabled: true, user_id: 1, expires_at: null, created_at: '2026-06-19T02:00:00Z' },
  { id: 2, name: '报表系统', prefix: 'hify_c3d4', enabled: true, user_id: 1, expires_at: '2026-12-31T00:00:00Z', created_at: '2026-06-21T06:00:00Z' },
  { id: 3, name: '测试用', prefix: 'hify_e5f6', enabled: false, user_id: 2, expires_at: null, created_at: '2026-06-26T09:00:00Z' },
]
```

- [ ] **Step 5: `fixtures/apps.ts`**

```ts
// web/src/mocks/fixtures/apps.ts
import type { App } from '../../api/apps'
import type { AgentConfig } from '../../api/apps'

export const apps: App[] = [
  { id: 1, name: '通用助手', type: 'chat', description: '日常问答', owner_id: 1, provider_model_id: 11, system_prompt: '你是一个有用的助手', config: {}, published: true, created_at: '2026-06-17T01:00:00Z', provider_model_name: 'gpt-4o-mini' },
  { id: 2, name: '客服 Agent', type: 'agent', description: '带工具的客服', owner_id: 1, provider_model_id: 21, system_prompt: '你是客服,可调用工具查询订单', config: {}, published: false, created_at: '2026-06-24T03:00:00Z', provider_model_name: 'deepseek-chat' },
  { id: 3, name: '文档问答', type: 'chat', description: '基于知识库', owner_id: 2, provider_model_id: 11, system_prompt: '基于知识库回答', config: {}, published: true, created_at: '2026-06-27T05:00:00Z', provider_model_name: 'gpt-4o-mini' },
  { id: 4, name: '入职流程', type: 'workflow', description: '自动化入职', owner_id: 1, provider_model_id: null, system_prompt: '', config: {}, published: false, created_at: '2026-06-29T07:00:00Z' },
]

export const agentConfigs: Record<number, AgentConfig> = {
  2: { max_iterations: 6, tool_ids: [1], dataset_ids: [1], temperature: 0.7, top_p: 0.9 },
}
```

- [ ] **Step 6: `fixtures/conversations.ts`**

```ts
// web/src/mocks/fixtures/conversations.ts
import type { Conversation, Message } from '../../api/conversations'

export const conversations: Conversation[] = [
  { id: 101, app_id: 1, user_id: 1, title: '关于 Hify', pinned: true, message_count: 2, last_message_at: '2026-07-01T01:00:00Z', created_at: '2026-07-01T00:50:00Z' },
  { id: 102, app_id: 1, user_id: 1, title: null, pinned: false, message_count: 1, last_message_at: '2026-07-01T01:30:00Z', created_at: '2026-07-01T01:25:00Z' },
]

export const messages: Record<number, Message[]> = {
  101: [
    { id: 'm1', conversation_id: 101, app_id: 1, user_id: 1, role: 'user', content: 'Hify 是什么?', tokens: { prompt: 8, completion: 0 }, created_at: '2026-07-01T00:55:00Z' },
    { id: 'm2', conversation_id: 101, app_id: 1, user_id: 1, role: 'assistant', content: 'Hify 是一个面向团队内部的、可本地部署的 AI Agent 开发平台。', tokens: { prompt: 12, completion: 30 }, latency_ms: 820, created_at: '2026-07-01T01:00:00Z' },
  ],
  102: [],
}

export const cannedReply = 'Hify 是一个面向团队内部的、可本地部署的简化版 AI Agent 开发平台,对标 Dify 但只保留团队真正需要的核心能力:聊天助手、Agent、工作流、知识库 RAG。'
```

- [ ] **Step 7: `fixtures/datasets.ts`**

```ts
// web/src/mocks/fixtures/datasets.ts
import type { Dataset, Document, DocumentChunk, RetrievalHit } from '../../api/datasets'

export const datasets: Dataset[] = [
  { id: 1, name: '产品手册', description: 'Hify 产品文档', embedding_model: 'text-embedding-3-small', embedding_dim: 1536, owner_id: 1, created_at: '2026-06-18T01:00:00Z', document_count: 2 },
  { id: 2, name: 'FAQ', description: '常见问题', embedding_model: 'text-embedding-3-small', embedding_dim: 1536, owner_id: 2, created_at: '2026-06-23T03:00:00Z', document_count: 1 },
]

export const documents: Record<number, Document[]> = {
  1: [
    { id: 11, dataset_id: 1, filename: 'intro.md', mime_type: 'text/markdown', size_bytes: 2345, status: 'indexed', chunk_count: 5, error_message: null, created_at: '2026-06-18T01:05:00Z' },
    { id: 12, dataset_id: 1, filename: 'api.md', mime_type: 'text/markdown', size_bytes: 8721, status: 'indexed', chunk_count: 12, error_message: null, created_at: '2026-06-18T01:10:00Z' },
  ],
  2: [
    { id: 21, dataset_id: 2, filename: 'faq.txt', mime_type: 'text/plain', size_bytes: 1024, status: 'failed', chunk_count: 0, error_message: 'embedding 服务不可用', created_at: '2026-06-23T03:10:00Z' },
  ],
}

export const chunks: Record<number, DocumentChunk[]> = {
  11: [
    { id: 111, document_id: 11, dataset_id: 1, content: 'Hify 是团队内部 AI Agent 平台。', token_count: 12, metadata: { page: 1 }, created_at: '2026-06-18T01:05:10Z' },
  ],
}

export const retrievalHits: RetrievalHit[] = [
  { chunk_id: 111, document_id: 11, content: 'Hify 是团队内部 AI Agent 平台。', score: 0.92 },
]
```

- [ ] **Step 8: `fixtures/mcpTools.ts`**

```ts
// web/src/mocks/fixtures/mcpTools.ts
import type { McpTool } from '../../api/mcpTools'
export const mcpTools: McpTool[] = [
  { id: 1, name: 'query_order', description: '查询订单状态', kind: 'builtin', enabled: true, schema: { type: 'object', properties: { order_id: { type: 'string' } }, required: ['order_id'] }, created_at: '2026-06-25T01:00:00Z' },
  { id: 2, name: 'web_search', description: '联网搜索', kind: 'mcp', enabled: true, schema: { type: 'object', properties: { q: { type: 'string' } }, required: ['q'] }, created_at: '2026-06-26T02:00:00Z' },
  { id: 3, name: 'send_email', description: '发送邮件', kind: 'openapi', enabled: false, schema: { type: 'object', properties: { to: { type: 'string' }, subject: { type: 'string' } }, required: ['to', 'subject'] }, created_at: '2026-06-27T03:00:00Z' },
]
```

- [ ] **Step 9: `fixtures/workflows.ts`**

```ts
// web/src/mocks/fixtures/workflows.ts
import type { Workflow, WorkflowDSL } from '../../api/workflows'

export const workflows: Workflow[] = [
  { id: 1, app_id: 4, name: '入职流程', description: '自动创建账号与发送欢迎邮件', latest_version: 3, active_version: 2, created_at: '2026-06-29T07:00:00Z' },
]

export const workflowDsl: WorkflowDSL = {
  nodes: [
    { id: 'n1', type: 'start', data: { inputs: ['name', 'email'] } },
    { id: 'n2', type: 'llm', data: { prompt: '为新员工 {{name}} 写欢迎语' } },
    { id: 'n3', type: 'end', data: {} },
  ],
  edges: [
    { id: 'e1', source: 'n1', target: 'n2' },
    { id: 'e2', source: 'n2', target: 'n3' },
  ],
}
```

- [ ] **Step 10: `fixtures/logs.ts`**

```ts
// web/src/mocks/fixtures/logs.ts
import type { Message } from '../../api/conversations'
export const logs: Message[] = [
  { id: 'log1', conversation_id: 101, app_id: 1, user_id: 1, role: 'user', content: 'Hify 是什么?', tokens: { prompt: 8, completion: 0 }, latency_ms: 0, created_at: '2026-07-01T00:55:00Z' },
  { id: 'log2', conversation_id: 101, app_id: 1, user_id: 1, role: 'assistant', content: 'Hify 是团队内部 AI Agent 平台...', tokens: { prompt: 12, completion: 30 }, latency_ms: 820, cost: 0.001, created_at: '2026-07-01T01:00:00Z' },
  { id: 'log3', conversation_id: 102, app_id: 1, user_id: 2, role: 'assistant', content: '', tokens: { prompt: 10, completion: 0 }, latency_ms: 5000, error_code: 'llm_timeout', created_at: '2026-07-01T01:30:00Z' },
]
```

- [ ] **Step 11: `fixtures/system.ts`**

```ts
// web/src/mocks/fixtures/system.ts
export const systemInfo = { version: '0.2.0-mvp', build_time: '2026-07-01T00:00:00Z', commit: 'fa1ca2e' }
export const systemMetrics = { apps: 4, datasets: 2, conversations_today: 6, tokens_today: 1840, active_providers: 2 }
```

- [ ] **Step 12: 验证**

Run: `cd web && pnpm build`
Expected: 通过(纯数据模块)。

- [ ] **Step 13: Commit**

```bash
git add web/src/mocks/fixtures
git commit -m "feat(web): MSW 静态 fixtures(对齐 api 类型)

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"
```

---

### Task 9: MSW handlers(含 SSE 模拟)

**Files:**
- Modify: `web/src/mocks/handlers/{auth,users,providers,apiKeys,apps,conversations,datasets,mcpTools,workflows,logs,system,files}.ts`

**Interfaces:**
- Consumes: `fixtures/*`、`api/*` 类型
- Produces: 拦截全部 MVP 接口;增删改仅返回 fixture(不持久);SSE 用 `HttpResponse` + `ReadableStream` 逐字。

- [ ] **Step 1: 通用工具 `handlers/_util.ts`**

```ts
// web/src/mocks/handlers/_util.ts
import { HttpResponse } from 'msw'

export function page<T>(items: T[], page = 1, page_size = 20) {
  const start = (page - 1) * page_size
  return { items: items.slice(start, start + page_size), total: items.length, page, page_size }
}

export function keyset<T>(items: T[], limit = 50, cursor?: string) {
  // 简化:cursor 为上一批最后 index 的字符串
  const start = cursor ? Number(cursor) : 0
  const batch = items.slice(start, start + limit)
  const next = start + limit < items.length ? String(start + limit) : null
  return { items: batch, next_cursor: next, has_more: next !== null }
}

export function ok(body: unknown) { return HttpResponse.json(body) }
export function created(body: unknown) { return HttpResponse.json(body, { status: 201 }) }
export function noContent() { return new HttpResponse(null, { status: 204 }) }
export function err(code: string, message: string, status: number) {
  return HttpResponse.json({ error: { code, message } }, { status })
}

// SSE:把文本按字逐个吐出 message 事件,最后 done。
export function sseStream(opts: {
  text: string
  messageId?: string
  onToken?: () => void
}): Response {
  const encoder = new TextEncoder()
  const stream = new ReadableStream({
    async start(controller) {
      const chunks = opts.text.split('')
      for (const ch of chunks) {
        controller.enqueue(encoder.encode(`event: message\ndata: ${JSON.stringify({ delta: ch })}\n\n`))
        await new Promise((r) => setTimeout(r, 25))
      }
      controller.enqueue(encoder.encode(`event: done\ndata: ${JSON.stringify({ message_id: opts.messageId ?? 'm_new', tokens: { prompt: 10, completion: chunks.length } })}\n\n`))
      controller.close()
    },
  })
  return new HttpResponse(stream, { headers: { 'Content-Type': 'text/event-stream', 'Cache-Control': 'no-cache', 'Connection': 'keep-alive' } })
}
```

- [ ] **Step 2: `handlers/auth.ts`**

```ts
// web/src/mocks/handlers/auth.ts
import { http } from 'msw'
import { loginRespFor, adminUser, normalUser } from '../fixtures/auth'
import { ok, err } from './_util'

export const authHandlers = [
  http.post('/api/auth/login', async ({ request }) => {
    const body = await request.json() as { username: string; password: string }
    if (!body.username || !body.password) return err('validation_failed', '字段缺失', 400)
    if (body.password.length < 6) return err('validation_failed', '密码长度 6-128', 400)
    if (!['admin', 'alice'].includes(body.username)) return err('invalid_credentials', '用户名或密码错误', 401)
    return ok(loginRespFor(body.username))
  }),
  http.post('/api/auth/logout', () => new HttpResponse(null, { status: 204 })),
  http.get('/api/me', ({ request }) => {
    const token = request.headers.get('Authorization') ?? ''
    const id = token.includes('admin') ? 1 : token.includes('alice') ? 2 : 1
    return ok(id === 2 ? normalUser : adminUser)
  }),
  http.patch('/api/me', async ({ request }) => {
    const body = await request.json() as { username?: string }
    return ok({ ...adminUser, username: body.username ?? adminUser.username })
  }),
  http.post('/api/auth/change-password', () => new HttpResponse(null, { status: 204 })),
]
```

- [ ] **Step 3: `handlers/users.ts`**

```ts
// web/src/mocks/handlers/users.ts
import { http } from 'msw'
import { users } from '../fixtures/users'
import { page, ok, created, noContent, err } from './_util'

export const usersHandlers = [
  http.get('/api/users', ({ request }) => {
    const url = new URL(request.url)
    return ok(page(users, Number(url.searchParams.get('page') ?? 1), Number(url.searchParams.get('page_size') ?? 20)))
  }),
  http.post('/api/users', async ({ request }) => {
    const body = await request.json() as { username: string; password: string; role: 'admin' | 'user' }
    if (users.some((u) => u.username === body.username)) return err('conflict', '用户名已存在', 409)
    const u = { id: Date.now(), username: body.username, role: body.role, disabled: false, created_at: new Date().toISOString() }
    return created(u)
  }),
  http.patch('/api/users/:id', async ({ params, request }) => {
    const body = await request.json() as Partial<{ role: 'admin' | 'user'; disabled: boolean }>
    const u = users.find((x) => x.id === Number(params.id))!
    return ok({ ...u, ...body })
  }),
  http.delete('/api/users/:id', () => noContent()),
  http.post('/api/users/:id/reset-password', () => noContent()),
]
```

- [ ] **Step 4: `handlers/providers.ts`**

```ts
// web/src/mocks/handlers/providers.ts
import { http } from 'msw'
import { providers, providerModels } from '../fixtures/providers'
import { page, ok, created, noContent, err } from './_util'

export const providersHandlers = [
  http.get('/api/model-providers', () => ok(page(providers, 1, 50))),
  http.post('/api/model-providers', async ({ request }) => {
    const body = await request.json() as { name: string }
    if (providers.some((p) => p.name === body.name)) return err('conflict', '名称已存在', 409)
    return created({ id: Date.now(), name: body.name, kind: 'openai-compatible', base_url: '', api_key_hint: 'sk-***new1', enabled: true, model_count: 0, created_at: new Date().toISOString() })
  }),
  http.get('/api/model-providers/:id', ({ params }) => {
    const p = providers.find((x) => x.id === Number(params.id))
    if (!p) return err('provider_not_found', 'not found', 404)
    return ok({ ...p, models: providerModels.filter((m) => m.provider_id === p.id) })
  }),
  http.patch('/api/model-providers/:id', async ({ params, request }) => {
    const body = await request.json() as Partial<{ base_url: string; api_key: string; enabled: boolean }>
    const p = providers.find((x) => x.id === Number(params.id))!
    return ok({ ...p, ...body, api_key_hint: body.api_key ? 'sk-***upd9' : p.api_key_hint })
  }),
  http.delete('/api/model-providers/:id', () => noContent()),
  http.post('/api/model-providers/:id/test', async () => {
    await new Promise((r) => setTimeout(r, 500))
    return ok({ ok: true, latency_ms: 412 })
  }),
  http.get('/api/model-providers/:id/models', ({ params }) => ok({ items: providerModels.filter((m) => m.provider_id === Number(params.id)) })),
  http.post('/api/model-providers/:id/models', async ({ request }) => {
    const body = await request.json() as { name: string; kind: 'llm' | 'embedding' }
    return created({ id: Date.now(), provider_id: 1, name: body.name, kind: body.kind, enabled: true, is_default: false })
  }),
  http.patch('/api/model-providers/:id/models/:modelId', async ({ params, request }) => {
    const body = await request.json() as Partial<{ enabled: boolean; is_default: boolean; context_window: number }>
    const m = providerModels.find((x) => x.id === Number(params.modelId))!
    return ok({ ...m, ...body })
  }),
  http.delete('/api/model-providers/:id/models/:modelId', () => noContent()),
]
```

- [ ] **Step 5: `handlers/apiKeys.ts`**

```ts
// web/src/mocks/handlers/apiKeys.ts
import { http } from 'msw'
import { apiKeys } from '../fixtures/apiKeys'
import { page, ok, created, noContent } from './_util'

export const apiKeysHandlers = [
  http.get('/api/api-keys', () => ok(page(apiKeys, 1, 50))),
  http.post('/api/api-keys', async ({ request }) => {
    const body = await request.json() as { name: string }
    const k = { id: Date.now(), name: body.name, prefix: 'hify_new1', enabled: true, user_id: 1, expires_at: null, created_at: new Date().toISOString(), secret: 'hify_live_' + Math.random().toString(36).slice(2, 18) }
    return created(k)
  }),
  http.delete('/api/api-keys/:id', () => noContent()),
]
```

- [ ] **Step 6: `handlers/apps.ts`**

```ts
// web/src/mocks/handlers/apps.ts
import { http } from 'msw'
import { apps, agentConfigs } from '../fixtures/apps'
import { page, ok, created, noContent, err } from './_util'

export const appsHandlers = [
  http.get('/api/apps', ({ request }) => {
    const url = new URL(request.url)
    const t = url.searchParams.get('type')
    let list = apps
    if (t) list = apps.filter((a) => a.type === t)
    return ok(page(list, Number(url.searchParams.get('page') ?? 1), 20))
  }),
  http.post('/api/apps', async ({ request }) => {
    const body = await request.json() as { name: string; type: 'chat' | 'agent' | 'workflow' }
    return created({ id: Date.now(), name: body.name, type: body.type, description: '', owner_id: 1, provider_model_id: null, system_prompt: '', config: {}, published: false, created_at: new Date().toISOString() })
  }),
  http.get('/api/apps/:id', ({ params }) => {
    const a = apps.find((x) => x.id === Number(params.id))
    return a ? ok(a) : err('app_not_found', 'not found', 404)
  }),
  http.patch('/api/apps/:id', async ({ params, request }) => {
    const body = await request.json() as Record<string, unknown>
    const a = apps.find((x) => x.id === Number(params.id))!
    return ok({ ...a, ...body })
  }),
  http.delete('/api/apps/:id', () => noContent()),
  http.post('/api/apps/:id/publish', ({ params }) => ok({ ...apps.find((a) => a.id === Number(params.id))!, published: true })),
  http.post('/api/apps/:id/copy', async ({ request }) => {
    const body = await request.json() as { name: string }
    return created({ ...apps[0], id: Date.now(), name: body.name, published: false })
  }),
  http.get('/api/apps/:id/agent-config', ({ params }) => ok(agentConfigs[Number(params.id)] ?? { max_iterations: 6, tool_ids: [], dataset_ids: [], temperature: 0.7, top_p: 0.9 })),
  http.put('/api/apps/:id/agent-config', async ({ request }) => ok(await request.json())),
  http.get('/api/apps/:id/tools', () => ok({ items: [] })),
  http.put('/api/apps/:id/tools', () => new HttpResponse(null, { status: 200 })),
]
```

- [ ] **Step 7: `handlers/conversations.ts`(含 SSE)**

```ts
// web/src/mocks/handlers/conversations.ts
import { http } from 'msw'
import { conversations, messages, cannedReply } from '../fixtures/conversations'
import { keyset, ok, created, noContent, sseStream } from './_util'

export const conversationsHandlers = [
  http.get('/api/conversations', ({ request }) => {
    const url = new URL(request.url)
    let list = conversations
    if (url.searchParams.get('app_id')) list = conversations.filter((c) => c.app_id === Number(url.searchParams.get('app_id')))
    return ok(keyset(list, 50, url.searchParams.get('cursor') ?? undefined))
  }),
  http.post('/api/apps/:id/conversations', async ({ params, request }) => {
    const body = await request.json() as { title?: string }
    return created({ id: Date.now(), app_id: Number(params.id), user_id: 1, title: body.title ?? null, pinned: false, message_count: 0, last_message_at: null, created_at: new Date().toISOString() })
  }),
  http.get('/api/conversations/:id', ({ params }) => ok(conversations.find((c) => c.id === Number(params.id))!)),
  http.patch('/api/conversations/:id', async ({ params, request }) => {
    const body = await request.json() as Partial<{ title: string; pinned: boolean }>
    return ok({ ...conversations.find((c) => c.id === Number(params.id))!, ...body })
  }),
  http.delete('/api/conversations/:id', () => noContent()),
  http.get('/api/conversations/:id/messages', ({ params, request }) => {
    const url = new URL(request.url)
    const list = messages[Number(params.id)] ?? []
    return ok(keyset(list, Number(url.searchParams.get('limit') ?? 50), url.searchParams.get('cursor') ?? undefined))
  }),
  http.post('/api/conversations/:id/chat/stream', () => sseStream({ text: cannedReply, messageId: 'm_new' })),
  http.post('/api/conversations/:id/regenerate/stream', () => sseStream({ text: cannedReply, messageId: 'm_new' })),
  http.post('/api/conversations/:id/stop', () => noContent()),
]
```

- [ ] **Step 8: `handlers/datasets.ts`**

```ts
// web/src/mocks/handlers/datasets.ts
import { http } from 'msw'
import { datasets, documents, chunks, retrievalHits } from '../fixtures/datasets'
import { page, ok, created, noContent, err, keyset } from './_util'

export const datasetsHandlers = [
  http.get('/api/datasets', ({ request }) => {
    const url = new URL(request.url)
    return ok(page(datasets, Number(url.searchParams.get('page') ?? 1), 20))
  }),
  http.post('/api/datasets', async ({ request }) => {
    const body = await request.json() as { name: string; embedding_model: string; embedding_dim: number }
    return created({ id: Date.now(), name: body.name, description: '', embedding_model: body.embedding_model, embedding_dim: body.embedding_dim, owner_id: 1, created_at: new Date().toISOString(), document_count: 0 })
  }),
  http.get('/api/datasets/:id', ({ params }) => {
    const d = datasets.find((x) => x.id === Number(params.id))
    if (!d) return err('dataset_not_found', 'not found', 404)
    return ok({ ...d, document_count: d.document_count ?? 0, chunk_count: 17, size_bytes: 12000 })
  }),
  http.patch('/api/datasets/:id', async ({ params, request }) => {
    const body = await request.json() as Partial<{ name: string; description: string }>
    return ok({ ...datasets.find((x) => x.id === Number(params.id))!, ...body })
  }),
  http.delete('/api/datasets/:id', () => noContent()),
  http.get('/api/datasets/:id/documents', ({ params, request }) => {
    const url = new URL(request.url)
    return ok(page(documents[Number(params.id)] ?? [], Number(url.searchParams.get('page') ?? 1), 20))
  }),
  http.post('/api/datasets/:id/documents', async ({ params, request }) => {
    const fd = await request.formData()
    const file = fd.get('file') as File
    return created({ id: Date.now(), dataset_id: Number(params.id), filename: file.name, mime_type: file.type, size_bytes: file.size, status: 'indexed', chunk_count: 3, error_message: null, created_at: new Date().toISOString() })
  }),
  http.get('/api/datasets/:id/documents/:docId', ({ params }) => ok((documents[Number(params.id)] ?? []).find((d) => d.id === Number(params.docId))!)),
  http.delete('/api/datasets/:id/documents/:docId', () => noContent()),
  http.post('/api/datasets/:id/documents/:docId/reindex', ({ params }) => ok({ ...(documents[Number(params.id)] ?? [])[0], status: 'indexed' })),
  http.get('/api/datasets/:id/documents/:docId/chunks', ({ params, request }) => {
    const url = new URL(request.url)
    return ok(keyset(chunks[Number(params.docId)] ?? [], 50, url.searchParams.get('cursor') ?? undefined))
  }),
  http.patch('/api/document-chunks/:id', async ({ request }) => ok({ id: Number(params), content: (await request.json() as { content: string }).content, document_id: 0, dataset_id: 0, token_count: 0, metadata: {}, created_at: new Date().toISOString() })),
  http.post('/api/datasets/:id/retrieval-test', () => ok({ hits: retrievalHits })),
]
```

> 上面 `http.patch('/api/document-chunks/:id', ...)` 里 `params` 来自 msw 回调 —— 修正签名:`async ({ params, request }) =>`。实现时按 msw 签名写对。

- [ ] **Step 9: `handlers/mcpTools.ts`**

```ts
// web/src/mocks/handlers/mcpTools.ts
import { http } from 'msw'
import { mcpTools } from '../fixtures/mcpTools'
import { page, ok, created, noContent } from './_util'

export const mcpToolsHandlers = [
  http.get('/api/mcp-tools', () => ok(page(mcpTools, 1, 50))),
  http.post('/api/mcp-tools', async ({ request }) => {
    const body = await request.json() as { name: string; kind: 'builtin' | 'mcp' | 'openapi'; schema: Record<string, unknown> }
    return created({ id: Date.now(), name: body.name, description: '', kind: body.kind, enabled: true, schema: body.schema, created_at: new Date().toISOString() })
  }),
  http.get('/api/mcp-tools/:id', ({ params }) => ok(mcpTools.find((t) => t.id === Number(params.id))!)),
  http.patch('/api/mcp-tools/:id', async ({ params, request }) => {
    const body = await request.json() as Partial<{ enabled: boolean }>
    return ok({ ...mcpTools.find((t) => t.id === Number(params.id))!, ...body })
  }),
  http.delete('/api/mcp-tools/:id', () => noContent()),
  http.post('/api/mcp-tools/:id/invoke', async ({ request }) => {
    const body = await request.json() as { args: Record<string, unknown> }
    return ok({ result: { ok: true, args: body.args } })
  }),
]
```

- [ ] **Step 10: `handlers/workflows.ts`**

```ts
// web/src/mocks/handlers/workflows.ts
import { http } from 'msw'
import { workflows, workflowDsl } from '../fixtures/workflows'
import { page, ok, created, noContent, sseStream } from './_util'

export const workflowsHandlers = [
  http.get('/api/workflows', () => ok(page(workflows, 1, 50))),
  http.post('/api/workflows', async ({ request }) => {
    const body = await request.json() as { name: string }
    return created({ id: Date.now(), app_id: 4, name: body.name, description: '', latest_version: 1, active_version: null, created_at: new Date().toISOString(), dsl: workflowDsl })
  }),
  http.get('/api/workflows/:id', ({ params }) => ok({ ...workflows[0], id: Number(params.id), dsl: workflowDsl })),
  http.patch('/api/workflows/:id', () => ok({ ...workflows[0], dsl: workflowDsl })),
  http.delete('/api/workflows/:id', () => noContent()),
  http.get('/api/workflows/:id/versions', () => ok({ items: [{ workflow_id: 1, version: 1, status: 'archived', dsl: workflowDsl, created_by: 1, created_at: '2026-06-29T07:00:00Z' }, { workflow_id: 1, version: 2, status: 'active', dsl: workflowDsl, created_by: 1, created_at: '2026-06-30T07:00:00Z' }, { workflow_id: 1, version: 3, status: 'draft', dsl: workflowDsl, created_by: 1, created_at: '2026-07-01T00:00:00Z' }] })),
  http.get('/api/workflows/:id/versions/:version', () => ok({ workflow_id: 1, version: 2, status: 'active', dsl: workflowDsl, created_by: 1, created_at: '2026-06-30T07:00:00Z' })),
  http.post('/api/workflows/:id/versions/:version/publish', ({ params }) => ok({ workflow_id: 1, version: Number(params.version), status: 'active', dsl: workflowDsl, created_by: 1, created_at: new Date().toISOString() })),
  http.post('/api/workflows/:id/runs', () => ok({ id: 'run_' + Date.now(), workflow_id: 1, version: 2, status: 'succeeded', inputs: {}, outputs: { result: 'ok' }, error: null, started_at: new Date().toISOString(), finished_at: new Date().toISOString(), duration_ms: 1200 })),
  http.post('/api/workflows/:id/runs/stream', () => sseStream({ text: '工作流执行完成' })),
  http.get('/api/workflow-runs', () => ok({ items: [], next_cursor: null, has_more: false })),
  http.get('/api/workflow-runs/:runId', () => ok({ id: 'run_1', workflow_id: 1, version: 2, status: 'succeeded', inputs: {}, outputs: {}, error: null, started_at: new Date().toISOString(), finished_at: null, duration_ms: 0, steps: [] })),
  http.get('/api/workflow-runs/:runId/steps', () => ok({ items: [] })),
  http.post('/api/workflow-runs/:runId/cancel', () => noContent()),
]
```

- [ ] **Step 11: `handlers/logs.ts` + `handlers/system.ts` + `handlers/files.ts`**

```ts
// web/src/mocks/handlers/logs.ts
import { http } from 'msw'
import { logs } from '../fixtures/logs'
import { keyset, ok } from './_util'
export const logsHandlers = [
  http.get('/api/messages', ({ request }) => {
    const url = new URL(request.url)
    return ok(keyset(logs, 50, url.searchParams.get('cursor') ?? undefined))
  }),
]
```

```ts
// web/src/mocks/handlers/system.ts
import { http } from 'msw'
import { systemInfo, systemMetrics } from '../fixtures/system'
import { ok } from './_util'
export const systemHandlers = [
  http.get('/api/system/info', () => ok(systemInfo)),
  http.get('/api/system/metrics', () => ok(systemMetrics)),
]
```

```ts
// web/src/mocks/handlers/files.ts
import { http } from 'msw'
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
```

> `files.ts` 用到 `HttpResponse`,顶部需 `import { HttpResponse } from 'msw'`。

- [ ] **Step 12: 验证**

Run:
```bash
cd web && pnpm build && pnpm dev
```
Expected: build 通过;dev 启动后浏览器 `http://localhost:5173/login`,输入 `admin`/`admin123`(密码 ≥6 位即可,handler 不校验具体值)登录成功,跳转 `/dashboard`(此时 dashboard view 未建会 404 路由 —— 进 Phase 2)。

- [ ] **Step 13: Commit**

```bash
git add web/src/mocks/handlers
git commit -m "feat(web): MSW handlers 全域拦截 + SSE 逐字模拟

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"
```

---

## Phase 2 — 模块页面

> 所有页面遵循统一模式:`PageContainer` 外壳 + `el-table` + `el-dialog`/`el-drawer` + `usePagination` + `formatDateTime` + `ApiError` 类型守卫 + `ElMessage` 反馈。错误处理模板(每个写操作):
> ```ts
> try { await xxx(); ElMessage.success('已保存') } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '操作失败') } finally { loading.value = false }
> ```

### Task 10: 仪表盘

**Files:** Create: `web/src/views/dashboard/Index.vue`

- [ ] **Step 1: 写页面**

```vue
<!-- web/src/views/dashboard/Index.vue -->
<template>
  <PageContainer title="仪表盘">
    <template #actions><el-button :loading="loading" @click="load">刷新</el-button></template>
    <el-row :gutter="12">
      <el-col :span="6"><StatCard title="应用总数" :value="metrics?.apps ?? '-'" :icon="Grid" /></el-col>
      <el-col :span="6"><StatCard title="知识库" :value="metrics?.datasets ?? '-'" :icon="Files" /></el-col>
      <el-col :span="6"><StatCard title="今日会话" :value="metrics?.conversations_today ?? '-'" :icon="ChatDotRound" /></el-col>
      <el-col :span="6"><StatCard title="今日 Token" :value="metrics?.tokens_today ?? '-'" :icon="Connection" /></el-col>
    </el-row>
    <el-card shadow="never" class="card">
      <template #header>最近会话</template>
      <el-table :data="conversations" v-loading="loading" size="default">
        <el-table-column prop="id" label="ID" width="80" />
        <el-table-column prop="title" label="标题">
          <template #default="{ row }">{{ row.title || '未命名会话' }}</template>
        </el-table-column>
        <el-table-column prop="message_count" label="消息数" width="100" />
        <el-table-column label="最后消息" width="180">
          <template #default="{ row }">{{ formatDateTime(row.last_message_at) }}</template>
        </el-table-column>
        <el-table-column label="创建时间" width="180">
          <template #default="{ row }">{{ formatDateTime(row.created_at) }}</template>
        </el-table-column>
      </el-table>
    </el-card>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import PageContainer from '@/components/PageContainer.vue'
import StatCard from '@/components/StatCard.vue'
import { getSystemMetrics, type SystemMetrics } from '@/api/system'
import { listConversations, type Conversation } from '@/api/conversations'
import { formatDateTime } from '@/utils/format'
import { Grid, Files, ChatDotRound, Connection } from '@element-plus/icons-vue'

const loading = ref(false)
const metrics = ref<SystemMetrics | null>(null)
const conversations = ref<Conversation[]>([])

async function load() {
  loading.value = true
  try {
    const [m, c] = await Promise.all([getSystemMetrics(), listConversations({ limit: 10 })])
    metrics.value = m
    conversations.value = c.items
  } catch { /* ElMessage 已由 client 不处理;此处静默,仪表盘可空 */ } finally { loading.value = false }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
</style>
```

- [ ] **Step 2: 验证** — `pnpm dev`,登录后 `/dashboard` 见 4 卡片 + 会话表。`pnpm build` 通过。
- [ ] **Step 3: Commit** — `git add web/src/views/dashboard && git commit -m "feat(web): 仪表盘页(统计卡+最近会话)" -m "Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"`

---

### Task 11: 模型配置

**Files:** Create: `web/src/views/providers/Index.vue`

- [ ] **Step 1: 写页面(列表 + 创建/编辑抽屉 + 子模型表 + 测试连接)**

```vue
<!-- web/src/views/providers/Index.vue -->
<template>
  <PageContainer title="模型配置">
    <template #actions><el-button type="primary" @click="openCreate">新建供应商</el-button></template>
    <el-card shadow="never" class="card">
      <el-table :data="providers" v-loading="loading" size="default">
        <el-table-column prop="name" label="名称" />
        <el-table-column label="协议" width="160">
          <template #default="{ row }"><el-tag size="small">{{ row.kind }}</el-tag></template>
        </el-table-column>
        <el-table-column prop="base_url" label="Base URL" show-overflow-tooltip />
        <el-table-column label="API Key" width="140">
          <template #default="{ row }"><code>{{ row.api_key_hint }}</code></template>
        </el-table-column>
        <el-table-column prop="model_count" label="模型数" width="90" />
        <el-table-column label="状态" width="90">
          <template #default="{ row }"><el-tag :type="row.enabled ? 'success' : 'info'" size="small">{{ row.enabled ? '启用' : '停用' }}</el-tag></template>
        </el-table-column>
        <el-table-column label="操作" width="260" fixed="right">
          <template #default="{ row }">
            <el-button size="small" @click="openDetail(row.id)">模型</el-button>
            <el-button size="small" :loading="testingId === row.id" @click="onTest(row.id)">测试</el-button>
            <el-button size="small" @click="openEdit(row)">编辑</el-button>
            <el-button size="small" type="danger" @click="onDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-drawer v-model="formVisible" :title="form.id ? '编辑供应商' : '新建供应商'" size="420px">
      <el-form :model="form" label-width="100px">
        <el-form-item label="名称"><el-input v-model="form.name" :disabled="!!form.id" /></el-form-item>
        <el-form-item label="协议">
          <el-select v-model="form.kind" :disabled="!!form.id" style="width:100%">
            <el-option v-for="k in kinds" :key="k" :label="k" :value="k" />
          </el-select>
        </el-form-item>
        <el-form-item label="Base URL"><el-input v-model="form.base_url" /></el-form-item>
        <el-form-item label="API Key">
          <el-input v-model="form.api_key" type="password" show-password :placeholder="form.id ? '留空则不修改' : '输入 API Key'" />
        </el-form-item>
        <el-form-item label="启用"><el-switch v-model="form.enabled" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="formVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="onSave">保存</el-button>
      </template>
    </el-drawer>

    <el-drawer v-model="detailVisible" title="供应商模型" size="640px">
      <el-table :data="models" size="default">
        <el-table-column prop="name" label="模型名" />
        <el-table-column label="类型" width="110">
          <template #default="{ row }"><el-tag size="small" :type="row.kind === 'llm' ? 'primary' : 'success'">{{ row.kind }}</el-tag></template>
        </el-table-column>
        <el-table-column prop="context_window" label="上下文" width="100" />
        <el-table-column prop="embedding_dim" label="维度" width="90" />
        <el-table-column label="默认" width="80">
          <template #default="{ row }"><el-tag v-if="row.is_default" type="warning" size="small">默认</el-tag></template>
        </el-table-column>
        <el-table-column label="操作" width="120">
          <template #default="{ row }">
            <el-button size="small" type="danger" @click="onDeleteModel(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
      <div class="add-model">
        <el-input v-model="newModel.name" placeholder="模型名" style="width:160px" />
        <el-select v-model="newModel.kind" style="width:120px"><el-option label="llm" value="llm" /><el-option label="embedding" value="embedding" /></el-select>
        <el-input-number v-model="newModel.embedding_dim" :min="0" placeholder="维度" controls-position="right" style="width:130px" />
        <el-button type="primary" @click="onAddModel">添加</el-button>
      </div>
    </el-drawer>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import {
  listProviders, createProvider, updateProvider, deleteProvider, testProvider,
  getProvider, createProviderModel, deleteProviderModel,
  type ModelProvider, type ProviderModel, type ProviderKind,
} from '@/api/providers'
import { ApiError } from '@/api/errors'

const kinds: ProviderKind[] = ['openai-compatible', 'anthropic', 'gemini', 'ollama']
const loading = ref(false); const saving = ref(false); const testingId = ref<number | null>(null)
const providers = ref<ModelProvider[]>([])
const formVisible = ref(false); const detailVisible = ref(false)
const models = ref<ProviderModel[]>([])
const form = reactive({ id: null as number | null, name: '', kind: 'openai-compatible' as ProviderKind, base_url: '', api_key: '', enabled: true })
const newModel = reactive({ name: '', kind: 'llm' as 'llm' | 'embedding', embedding_dim: 0 })

async function load() {
  loading.value = true
  try { providers.value = (await listProviders()).items } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
function openCreate() {
  Object.assign(form, { id: null, name: '', kind: 'openai-compatible', base_url: '', api_key: '', enabled: true })
  formVisible.value = true
}
function openEdit(row: ModelProvider) {
  Object.assign(form, { id: row.id, name: row.name, kind: row.kind, base_url: row.base_url, api_key: '', enabled: row.enabled })
  formVisible.value = true
}
async function onSave() {
  saving.value = true
  try {
    if (form.id) {
      const patch: Record<string, unknown> = { base_url: form.base_url, enabled: form.enabled }
      if (form.api_key) patch.api_key = form.api_key
      await updateProvider(form.id, patch)
    } else {
      await createProvider({ name: form.name, kind: form.kind, base_url: form.base_url, api_key: form.api_key })
    }
    ElMessage.success('已保存'); formVisible.value = false; await load()
  } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '保存失败') } finally { saving.value = false }
}
async function onTest(id: number) {
  testingId.value = id
  try { const r = await testProvider(id); r.ok ? ElMessage.success(`连接成功 ${r.latency_ms}ms`) : ElMessage.error(r.error?.message ?? '连接失败') }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '测试失败') } finally { testingId.value = null }
}
async function onDelete(row: ModelProvider) {
  await ElMessageBox.confirm(`删除供应商「${row.name}」?`, '确认', { type: 'warning' }).catch(() => null)
    .then(async (v) => { if (!v) return; try { await deleteProvider(row.id); ElMessage.success('已删除'); await load() } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '删除失败') } })
}
async function openDetail(id: number) {
  const p = await getProvider(id); models.value = p.models; detailVisible.value = true
}
async function onAddModel() {
  try { await createProviderModel(1, { name: newModel.name, kind: newModel.kind, embedding_dim: newModel.embedding_dim || undefined }); ElMessage.success('已添加'); models.value = (await getProvider(1)).models; newModel.name = '' }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '添加失败') }
}
async function onDeleteModel(m: ProviderModel) {
  try { await deleteProviderModel(m.provider_id, m.id); ElMessage.success('已删除'); models.value = (await getProvider(m.provider_id)).models }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '删除失败') }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
.add-model { display: flex; gap: 8px; align-items: center; margin-top: 16px; flex-wrap: wrap; }
</style>
```

- [ ] **Step 2: 验证** — `pnpm dev`,admin 登录访问 `/providers`,见列表 + 新建 + 测试 + 模型抽屉。`pnpm build` 通过。
- [ ] **Step 3: Commit** — `git add web/src/views/providers && git commit -m "feat(web): 模型配置页(供应商+子模型+测试连接)" -m "Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"`

---

### Task 12: 知识库列表与详情

**Files:** Create: `web/src/views/datasets/List.vue`, `web/src/views/datasets/Detail.vue`

- [ ] **Step 1: `List.vue`**

```vue
<!-- web/src/views/datasets/List.vue -->
<template>
  <PageContainer title="知识库">
    <template #actions><el-button type="primary" @click="dialogVisible = true">新建知识库</el-button></template>
    <el-card shadow="never" class="card">
      <el-table :data="datasets" v-loading="loading" size="default" @row-click="(r: Dataset) => router.push(`/datasets/${r.id}`)">
        <el-table-column prop="name" label="名称" />
        <el-table-column prop="embedding_model" label="Embedding 模型" width="220" />
        <el-table-column prop="embedding_dim" label="维度" width="90" />
        <el-table-column prop="document_count" label="文档数" width="90" />
        <el-table-column label="创建时间" width="180">
          <template #default="{ row }">{{ formatDateTime(row.created_at) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="100" fixed="right">
          <template #default="{ row }"><el-button size="small" type="danger" @click.stop="onDelete(row)">删除</el-button></template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="dialogVisible" title="新建知识库" width="460px">
      <el-form :model="form" label-width="120px">
        <el-form-item label="名称"><el-input v-model="form.name" /></el-form-item>
        <el-form-item label="描述"><el-input v-model="form.description" type="textarea" /></el-form-item>
        <el-form-item label="Embedding 模型">
          <el-select v-model="form.embedding_model" style="width:100%">
            <el-option label="text-embedding-3-small (1536)" value="text-embedding-3-small" />
            <el-option label="text-embedding-3-large (3072)" value="text-embedding-3-large" />
          </el-select>
        </el-form-item>
        <el-form-item label="维度"><el-input-number v-model="form.embedding_dim" :min="1" controls-position="right" :disabled="true" /></el-form-item>
        <el-alert type="warning" :closable="false" show-icon>embedding 模型与维度创建后不可修改,切换需重建知识库。</el-alert>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="onCreate">创建</el-button>
      </template>
    </el-dialog>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import { listDatasets, createDataset, deleteDataset, type Dataset } from '@/api/datasets'
import { ApiError } from '@/api/errors'
import { formatDateTime } from '@/utils/format'

const router = useRouter()
const loading = ref(false); const saving = ref(false); const dialogVisible = ref(false)
const datasets = ref<Dataset[]>([])
const form = reactive({ name: '', description: '', embedding_model: 'text-embedding-3-small', embedding_dim: 1536 })
const dimMap: Record<string, number> = { 'text-embedding-3-small': 1536, 'text-embedding-3-large': 3072 }
watch(() => form.embedding_model, (v) => { form.embedding_dim = dimMap[v] ?? 1536 })

async function load() {
  loading.value = true
  try { datasets.value = (await listDatasets()).items } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
async function onCreate() {
  saving.value = true
  try { await createDataset({ name: form.name, description: form.description, embedding_model: form.embedding_model, embedding_dim: form.embedding_dim }); ElMessage.success('已创建'); dialogVisible.value = false; await load() }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '创建失败') } finally { saving.value = false }
}
async function onDelete(row: Dataset) {
  const v = await ElMessageBox.confirm(`删除知识库「${row.name}」?`, '确认', { type: 'warning' }).catch(() => null)
  if (!v) return
  try { await deleteDataset(row.id); ElMessage.success('已删除'); await load() } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '删除失败') }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); cursor: pointer; }
</style>
```

- [ ] **Step 2: `Detail.vue`(文档表 + 上传 + 检索调试)**

```vue
<!-- web/src/views/datasets/Detail.vue -->
<template>
  <PageContainer :title="detail?.name ?? '知识库详情'">
    <template #actions><el-button @click="router.push('/datasets')">返回</el-button></template>
    <el-descriptions :column="3" border size="small" class="card">
      <el-descriptions-item label="Embedding 模型">{{ detail?.embedding_model }}</el-descriptions-item>
      <el-descriptions-item label="维度">{{ detail?.embedding_dim }}</el-descriptions-item>
      <el-descriptions-item label="文档数">{{ detail?.document_count }}</el-descriptions-item>
      <el-descriptions-item label="分段数">{{ detail?.chunk_count }}</el-descriptions-item>
      <el-descriptions-item label="总大小">{{ formatBytes(detail?.size_bytes) }}</el-descriptions-item>
    </el-descriptions>

    <el-card shadow="never" class="card">
      <template #header>
        <div class="doc-header">
          <span>文档</span>
          <el-upload :show-file-list="false" :before-upload="onUpload" accept=".md,.txt">
            <el-button type="primary" :loading="uploading">上传 Markdown/TXT</el-button>
          </el-upload>
        </div>
      </template>
      <el-table :data="documents" v-loading="loading" size="default">
        <el-table-column prop="filename" label="文件名" />
        <el-table-column label="大小" width="110"><template #default="{ row }">{{ formatBytes(row.size_bytes) }}</template></el-table-column>
        <el-table-column label="状态" width="120">
          <template #default="{ row }">
            <el-tag :type="docTagType(row.status)" size="small">{{ row.status }}</el-tag>
            <span v-if="row.error_message" class="err">{{ row.error_message }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="chunk_count" label="分段" width="90" />
        <el-table-column label="操作" width="160" fixed="right">
          <template #default="{ row }">
            <el-button size="small" @click="onReindex(row)">重建</el-button>
            <el-button size="small" type="danger" @click="onDeleteDoc(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-card shadow="never" class="card">
      <template #header>检索调试</template>
      <div class="retrieval">
        <el-input v-model="query" placeholder="输入查询" @keyup.enter="onRetrieve" style="width:360px" />
        <el-button type="primary" :loading="retrieving" @click="onRetrieve">检索</el-button>
      </div>
      <el-table :data="hits" size="default" v-if="hits.length">
        <el-table-column prop="content" label="内容" show-overflow-tooltip />
        <el-table-column prop="score" label="分数" width="120" />
        <el-table-column prop="document_id" label="文档 ID" width="100" />
      </el-table>
    </el-card>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, ref, computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import { getDataset, listDocuments, uploadDocument, deleteDocument, reindexDocument, retrievalTest, type DatasetDetail, type Document, type RetrievalHit } from '@/api/datasets'
import { ApiError } from '@/api/errors'
import { formatBytes } from '@/utils/format'

const route = useRoute(); const router = useRouter()
const id = computed(() => Number(route.params.id))
const loading = ref(false); const uploading = ref(false); const retrieving = ref(false)
const detail = ref<DatasetDetail | null>(null)
const documents = ref<Document[]>([])
const query = ref(''); const hits = ref<RetrievalHit[]>([])

function docTagType(s: string): 'success' | 'danger' | 'info' | 'warning' {
  if (s === 'indexed') return 'success'; if (s === 'failed') return 'danger'; if (s === 'pending') return 'info'; return 'warning'
}
async function load() {
  loading.value = true
  try { detail.value = await getDataset(id.value); documents.value = (await listDocuments(id.value)).items }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
async function onUpload(file: File) {
  uploading.value = true
  try { await uploadDocument(id.value, file); ElMessage.success('已上传'); await load() }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '上传失败') } finally { uploading.value = false }
  return false
}
async function onReindex(row: Document) {
  try { await reindexDocument(id.value, row.id); ElMessage.success('已触发重建'); await load() } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') }
}
async function onDeleteDoc(row: Document) {
  const v = await ElMessageBox.confirm(`删除文档「${row.filename}」?`, '确认', { type: 'warning' }).catch(() => null)
  if (!v) return
  try { await deleteDocument(id.value, row.id); ElMessage.success('已删除'); await load() } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') }
}
async function onRetrieve() {
  retrieving.value = true
  try { hits.value = (await retrievalTest(id.value, { query: query.value, top_k: 5 })).hits }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '检索失败') } finally { retrieving.value = false }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); margin-bottom: var(--hf-gap-section); }
.doc-header { display: flex; justify-content: space-between; align-items: center; }
.retrieval { display: flex; gap: 8px; margin-bottom: 12px; }
.err { color: var(--hf-color-danger); margin-left: 8px; font-size: 12px; }
</style>
```

- [ ] **Step 3: 验证** — `/datasets` 列表可点进详情,上传 .md 见新行,检索有命中。`pnpm build` 通过。
- [ ] **Step 4: Commit** — `git add web/src/views/datasets && git commit -m "feat(web): 知识库列表+详情(上传/重建/检索调试)" -m "Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"`

---

### Task 13: 应用管理列表与编辑

**Files:** Create: `web/src/views/apps/List.vue`, `web/src/views/apps/Edit.vue`

- [ ] **Step 1: `List.vue`**

```vue
<!-- web/src/views/apps/List.vue -->
<template>
  <PageContainer title="应用管理">
    <template #actions><el-button type="primary" @click="dialogVisible = true">新建应用</el-button></template>
    <el-card shadow="never" class="card">
      <el-table :data="apps" v-loading="loading" size="default">
        <el-table-column prop="name" label="名称">
          <template #default="{ row }"><el-link type="primary" @click="router.push(`/apps/${row.id}`)">{{ row.name }}</el-link></template>
        </el-table-column>
        <el-table-column label="类型" width="110">
          <template #default="{ row }"><el-tag size="small" :type="typeTag(row.type)">{{ row.type }}</el-tag></template>
        </el-table-column>
        <el-table-column prop="provider_model_name" label="模型" width="160" />
        <el-table-column label="发布状态" width="100">
          <template #default="{ row }"><el-tag :type="row.published ? 'success' : 'info'" size="small">{{ row.published ? '已发布' : '草稿' }}</el-tag></template>
        </el-table-column>
        <el-table-column label="创建时间" width="180"><template #default="{ row }">{{ formatDateTime(row.created_at) }}</template></el-table-column>
        <el-table-column label="操作" width="200" fixed="right">
          <template #default="{ row }">
            <el-button size="small" @click="router.push(`/apps/${row.id}`)">编辑</el-button>
            <el-button size="small" @click="onPublish(row)">{{ row.published ? '取消' : '发布' }}</el-button>
            <el-button size="small" type="danger" @click="onDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="dialogVisible" title="新建应用" width="440px">
      <el-form :model="form" label-width="80px">
        <el-form-item label="名称"><el-input v-model="form.name" /></el-form-item>
        <el-form-item label="类型">
          <el-select v-model="form.type" style="width:100%"><el-option label="聊天助手" value="chat" /><el-option label="Agent" value="agent" /><el-option label="工作流" value="workflow" /></el-select>
        </el-form-item>
        <el-form-item label="描述"><el-input v-model="form.description" type="textarea" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="onCreate">创建</el-button>
      </template>
    </el-dialog>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import { listApps, createApp, deleteApp, publishApp, type App, type AppType } from '@/api/apps'
import { ApiError } from '@/api/errors'
import { formatDateTime } from '@/utils/format'

const router = useRouter()
const loading = ref(false); const saving = ref(false); const dialogVisible = ref(false)
const apps = ref<App[]>([])
const form = reactive({ name: '', type: 'chat' as AppType, description: '' })
function typeTag(t: AppType): 'primary' | 'success' | 'warning' { return t === 'chat' ? 'primary' : t === 'agent' ? 'success' : 'warning' }
async function load() {
  loading.value = true
  try { apps.value = (await listApps()).items } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
async function onCreate() {
  saving.value = true
  try { const a = await createApp({ name: form.name, type: form.type, description: form.description }); ElMessage.success('已创建'); dialogVisible.value = false; router.push(`/apps/${a.id}`) }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '创建失败') } finally { saving.value = false }
}
async function onPublish(row: App) {
  try { await publishApp(row.id); ElMessage.success(row.published ? '已取消' : '已发布'); await load() } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') }
}
async function onDelete(row: App) {
  const v = await ElMessageBox.confirm(`删除应用「${row.name}」?`, '确认', { type: 'warning' }).catch(() => null)
  if (!v) return
  try { await deleteApp(row.id); ElMessage.success('已删除'); await load() } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
</style>
```

- [ ] **Step 2: `Edit.vue`(Tab: 基础信息 / Prompt 调试 / 知识库绑定 / Agent 配置 / 预览)**

```vue
<!-- web/src/views/apps/Edit.vue -->
<template>
  <PageContainer :title="app?.name ?? '应用编辑'">
    <template #actions><el-button @click="router.push('/apps')">返回</el-button></template>
    <el-card shadow="never" class="card" v-loading="loading">
      <el-tabs v-model="tab">
        <el-tab-pane label="基础信息" name="basic">
          <el-form :model="form" label-width="100px" style="max-width:560px">
            <el-form-item label="名称"><el-input v-model="form.name" /></el-form-item>
            <el-form-item label="描述"><el-input v-model="form.description" type="textarea" /></el-form-item>
            <el-form-item label="模型">
              <el-select v-model="form.provider_model_id" style="width:100%" placeholder="选择模型">
                <el-option v-for="m in modelOptions" :key="m.id" :label="m.name" :value="m.id" />
              </el-select>
            </el-form-item>
            <el-form-item><el-button type="primary" :loading="saving" @click="onSaveBasic">保存</el-button></el-form-item>
          </el-form>
        </el-tab-pane>

        <el-tab-pane label="Prompt 调试" name="prompt">
          <el-input v-model="systemPrompt" type="textarea" :rows="6" placeholder="System Prompt" />
          <div class="row">
            <el-input v-model="userInput" placeholder="输入用户消息" @keyup.enter="onPreview" style="flex:1" />
            <el-button type="primary" :loading="streaming" @click="onPreview">调试</el-button>
          </div>
          <div class="preview">{{ previewText || '调试输出将显示在此' }}</div>
        </el-tab-pane>

        <el-tab-pane label="知识库绑定" name="datasets">
          <el-select v-model="boundDatasets" multiple filterable style="width:100%;max-width:560px" placeholder="选择知识库">
            <el-option v-for="d in datasetOptions" :key="d.id" :label="d.name" :value="d.id" />
          </el-select>
          <div class="row"><el-button type="primary" @click="ElMessage.success('已保存(mock)')">保存绑定</el-button></div>
        </el-tab-pane>

        <el-tab-pane v-if="app?.type === 'agent'" label="Agent 配置" name="agent">
          <el-form :model="agentForm" label-width="120px" style="max-width:560px">
            <el-form-item label="最大迭代轮数"><el-input-number v-model="agentForm.max_iterations" :min="1" :max="20" controls-position="right" /></el-form-item>
            <el-form-item label="Temperature"><el-input-number v-model="agentForm.temperature" :min="0" :max="2" :step="0.1" controls-position="right" /></el-form-item>
            <el-form-item label="绑定工具">
              <el-select v-model="agentForm.tool_ids" multiple style="width:100%">
                <el-option v-for="t in toolOptions" :key="t.id" :label="t.name" :value="t.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="绑定知识库">
              <el-select v-model="agentForm.dataset_ids" multiple style="width:100%">
                <el-option v-for="d in datasetOptions" :key="d.id" :label="d.name" :value="d.id" />
              </el-select>
            </el-form-item>
            <el-form-item><el-button type="primary" :loading="saving" @click="onSaveAgent">保存</el-button></el-form-item>
          </el-form>
        </el-tab-pane>
      </el-tabs>
    </el-card>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref, computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import { getApp, updateApp, getAgentConfig, putAgentConfig, previewStream, type App, type AgentConfig } from '@/api/apps'
import { listProviderModels, type ProviderModel } from '@/api/providers'
import { listMcpTools, type McpTool } from '@/api/mcpTools'
import { listDatasets, type Dataset } from '@/api/datasets'
import { ApiError } from '@/api/errors'
import { useStreamChat } from '@/composables/useStreamChat'

const route = useRoute(); const router = useRouter()
const id = computed(() => Number(route.params.id))
const loading = ref(false); const saving = ref(false)
const tab = ref('basic')
const app = ref<App | null>(null)
const form = reactive({ name: '', description: '', provider_model_id: null as number | null })
const systemPrompt = ref(''); const userInput = ref(''); const previewText = ref('')
const modelOptions = ref<ProviderModel[]>([]); const toolOptions = ref<McpTool[]>([]); const datasetOptions = ref<Dataset[]>([])
const boundDatasets = ref<number[]>([])
const agentForm = reactive<AgentConfig>({ max_iterations: 6, tool_ids: [], dataset_ids: [], temperature: 0.7, top_p: 0.9 })
const { streaming } = useStreamChat()

async function load() {
  loading.value = true
  try {
    const [a, pm, tools, ds] = await Promise.all([getApp(id.value), listProviderModels(1), listMcpTools(), listDatasets()])
    app.value = a; Object.assign(form, { name: a.name, description: a.description, provider_model_id: a.provider_model_id })
    systemPrompt.value = a.system_prompt
    modelOptions.value = pm; toolOptions.value = tools.items; datasetOptions.value = ds.items
    if (a.type === 'agent') { const cfg = await getAgentConfig(id.value); Object.assign(agentForm, cfg); boundDatasets.value = cfg.dataset_ids }
  } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
async function onSaveBasic() {
  saving.value = true
  try { await updateApp(id.value, { name: form.name, description: form.description, provider_model_id: form.provider_model_id ?? undefined, system_prompt: systemPrompt.value }); ElMessage.success('已保存') }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '保存失败') } finally { saving.value = false }
}
function onPreview() {
  previewText.value = ''
  previewStream(id.value, { messages: [{ role: 'user', content: userInput.value }], system_prompt_override: systemPrompt.value }, {
    onMessage: (d) => { previewText.value += d.delta },
    onDone: () => ElMessage.success('调试完成'),
    onError: (e) => ElMessage.error(e.message),
  })
}
async function onSaveAgent() {
  saving.value = true
  try { await putAgentConfig(id.value, agentForm); ElMessage.success('已保存') }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '保存失败') } finally { saving.value = false }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
.row { display: flex; gap: 8px; margin: 12px 0; }
.preview { background: var(--hf-bg-hover); border-radius: var(--hf-radius-md); padding: 12px; min-height: 120px; white-space: pre-wrap; }
</style>
```

- [ ] **Step 3: 验证** — `/apps` 列表可点进编辑;chat 应用有 Prompt 调试 tab(逐字流式);agent 应用多出 Agent 配置 tab。`pnpm build` 通过。
- [ ] **Step 4: Commit** — `git add web/src/views/apps && git commit -m "feat(web): 应用管理列表+编辑(Prompt调试/知识库/Agent配置)" -m "Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"`

---

### Task 14: 聊天页

**Files:** Create: `web/src/views/chat/Index.vue`

- [ ] **Step 1: 写三栏聊天页(SSE 流式 + Markdown)**

```vue
<!-- web/src/views/chat/Index.vue -->
<template>
  <div class="chat-page">
    <div class="col-left">
      <div class="col-header"><span>会话</span><el-button size="small" type="primary" @click="onNewConv">新建</el-button></div>
      <el-select v-model="selectedAppId" placeholder="选择应用" size="small" style="width:100%;margin-bottom:8px" @change="loadConvs">
        <el-option v-for="a in apps" :key="a.id" :label="a.name" :value="a.id" />
      </el-select>
      <div class="conv-list">
        <div v-for="c in conversations" :key="c.id" class="conv-item" :class="{ active: c.id === currentConvId }" @click="onSelectConv(c.id)">
          <div class="conv-title">{{ c.title || '未命名会话' }}</div>
          <div class="conv-meta">{{ formatDateTime(c.last_message_at) }}</div>
        </div>
      </div>
    </div>

    <div class="col-center">
      <div class="msg-list" ref="msgList">
        <div v-for="m in currentMessages" :key="m.id" class="msg" :class="m.role">
          <div class="msg-role">{{ m.role }}</div>
          <MarkdownView v-if="m.role === 'assistant'" :content="m.content" />
          <div v-else class="msg-text">{{ m.content }}</div>
        </div>
        <div v-if="streaming" class="msg assistant"><div class="msg-role">assistant</div><MarkdownView :content="pendingText || '…'" /></div>
      </div>
      <div class="input-bar">
        <el-input v-model="input" type="textarea" :rows="2" placeholder="输入消息,Ctrl+Enter 发送" @keydown.ctrl.enter="onSend" resize="none" />
        <el-button type="primary" :loading="streaming" @click="onSend">发送</el-button>
        <el-button :disabled="!streaming" @click="stop">停止</el-button>
      </div>
    </div>

    <div class="col-right">
      <div class="col-header"><span>知识库</span></div>
      <el-select v-model="selectedDatasetIds" multiple filterable placeholder="选择知识库(RAG)" style="width:100%">
        <el-option v-for="d in datasets" :key="d.id" :label="d.name" :value="d.id" />
      </el-select>
      <el-alert type="info" :closable="false" show-icon style="margin-top:12px">选择知识库后,消息将先检索相关片段拼入 Prompt。</el-alert>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref, nextTick } from 'vue'
import { ElMessage } from 'element-plus'
import MarkdownView from '@/components/MarkdownView.vue'
import { listApps, type App } from '@/api/apps'
import { listConversations, createConversation, listMessages, type Conversation, type Message } from '@/api/conversations'
import { listDatasets, type Dataset } from '@/api/datasets'
import { useStreamChat } from '@/composables/useStreamChat'
import { ApiError } from '@/api/errors'
import { formatDateTime } from '@/utils/format'

const { streaming, send, stop } = useStreamChat()
const apps = ref<App[]>([]); const datasets = ref<Dataset[]>([])
const conversations = ref<Conversation[]>([]); const currentMessages = ref<Message[]>([])
const selectedAppId = ref<number | null>(null); const currentConvId = ref<number | null>(null)
const selectedDatasetIds = ref<number[]>([])
const input = ref(''); const pendingText = ref(''); const msgList = ref<HTMLElement | null>(null)

async function load() {
  apps.value = (await listApps({ type: 'chat' })).items
  datasets.value = (await listDatasets()).items
  if (apps.value.length) { selectedAppId.value = apps.value[0].id; await loadConvs() }
}
async function loadConvs() {
  if (!selectedAppId.value) return
  conversations.value = (await listConversations({ app_id: selectedAppId.value })).items
  if (conversations.value.length) await onSelectConv(conversations.value[0].id)
}
async function onSelectConv(id: number) {
  currentConvId.value = id
  currentMessages.value = (await listMessages(id)).items
  await scrollBottom()
}
async function onNewConv() {
  if (!selectedAppId.value) return
  const c = await createConversation(selectedAppId.value)
  conversations.value.unshift(c); await onSelectConv(c.id)
}
async function onSend() {
  if (!currentConvId.value || !input.value.trim()) return
  const content = input.value; input.value = ''
  currentMessages.value.push({ id: 'tmp_' + Date.now(), conversation_id: currentConvId.value, app_id: selectedAppId.value ?? 0, user_id: 1, role: 'user', content, created_at: new Date().toISOString() })
  pendingText.value = ''
  send(currentConvId.value, { content, dataset_ids_override: selectedDatasetIds.value.length ? selectedDatasetIds.value : undefined }, {
    onMessage: (d) => { pendingText.value += d.delta; void scrollBottom() },
    onDone: () => { currentMessages.value.push({ id: 'm_' + Date.now(), conversation_id: currentConvId.value!, app_id: selectedAppId.value ?? 0, user_id: 1, role: 'assistant', content: pendingText.value, created_at: new Date().toISOString() }); pendingText.value = '' },
    onError: (e) => ElMessage.error(e.message),
  })
}
async function scrollBottom() { await nextTick(); if (msgList.value) msgList.value.scrollTop = msgList.value.scrollHeight }
onMounted(load)
</script>

<style scoped>
.chat-page { display: flex; gap: 1px; height: calc(100vh - 56px - 32px); background: var(--hf-border-default); }
.col-left, .col-right { width: 240px; background: var(--hf-bg-surface); padding: 12px; overflow: auto; }
.col-center { flex: 1; background: var(--hf-bg-surface); display: flex; flex-direction: column; min-width: 0; }
.col-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 8px; font-weight: 600; }
.conv-item { padding: 8px; border-radius: var(--hf-radius-sm); cursor: pointer; transition: background-color 0.15s; }
.conv-item:hover { background: var(--hf-bg-hover); }
.conv-item.active { background: var(--hf-color-primary-light); }
.conv-title { font-size: 14px; color: var(--hf-color-text-primary); }
.conv-meta { font-size: 12px; color: var(--hf-color-text-secondary); margin-top: 2px; }
.msg-list { flex: 1; overflow: auto; padding: 16px; }
.msg { margin-bottom: 16px; max-width: 80%; }
.msg.user { margin-left: auto; }
.msg-role { font-size: 12px; color: var(--hf-color-text-secondary); margin-bottom: 4px; }
.msg-text { background: var(--hf-color-primary-light); padding: 10px 14px; border-radius: var(--hf-radius-md); }
.input-bar { display: flex; gap: 8px; align-items: flex-end; padding: 12px; border-top: 1px solid var(--hf-border-default); }
</style>
```

- [ ] **Step 2: 验证** — `/chat` 选应用 → 新建会话 → 发消息 → 逐字流式 + Markdown 渲染。`pnpm build` 通过。
- [ ] **Step 3: Commit** — `git add web/src/views/chat && git commit -m "feat(web): 聊天页(会话列表+SSE流式+Markdown+知识库选择)" -m "Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"`

---

### Task 15: MCP 工具

**Files:** Create: `web/src/views/mcpTools/Index.vue`

- [ ] **Step 1: 写页面(列表 + 注册抽屉 + 调试调用)**

```vue
<!-- web/src/views/mcpTools/Index.vue -->
<template>
  <PageContainer title="MCP 工具">
    <template #actions><el-button type="primary" @click="openCreate">注册工具</el-button></template>
    <el-card shadow="never" class="card">
      <el-table :data="tools" v-loading="loading" size="default">
        <el-table-column prop="name" label="名称" />
        <el-table-column prop="description" label="描述" />
        <el-table-column label="类型" width="110"><template #default="{ row }"><el-tag size="small">{{ row.kind }}</el-tag></template></el-table-column>
        <el-table-column label="状态" width="90"><template #default="{ row }"><el-tag :type="row.enabled ? 'success' : 'info'" size="small">{{ row.enabled ? '启用' : '停用' }}</el-tag></template></el-table-column>
        <el-table-column label="操作" width="220" fixed="right">
          <template #default="{ row }">
            <el-button size="small" @click="openInvoke(row)">调用</el-button>
            <el-button size="small" @click="onToggle(row)">{{ row.enabled ? '停用' : '启用' }}</el-button>
            <el-button size="small" type="danger" @click="onDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-drawer v-model="formVisible" title="注册工具" size="480px">
      <el-form :model="form" label-width="100px">
        <el-form-item label="名称"><el-input v-model="form.name" /></el-form-item>
        <el-form-item label="描述"><el-input v-model="form.description" type="textarea" /></el-form-item>
        <el-form-item label="类型"><el-select v-model="form.kind" style="width:100%"><el-option label="builtin" value="builtin" /><el-option label="mcp" value="mcp" /><el-option label="openapi" value="openapi" /></el-select></el-form-item>
        <el-form-item label="参数 Schema"><el-input v-model="schemaText" type="textarea" :rows="8" placeholder='{"type":"object","properties":{}}' /></el-form-item>
      </el-form>
      <template #footer><el-button @click="formVisible = false">取消</el-button><el-button type="primary" :loading="saving" @click="onCreate">注册</el-button></template>
    </el-drawer>

    <el-dialog v-model="invokeVisible" title="调试调用" width="480px">
      <el-input v-model="argsText" type="textarea" :rows="6" placeholder='{"order_id":"123"}' />
      <pre v-if="invokeResult" class="result">{{ invokeResult }}</pre>
      <template #footer><el-button type="primary" :loading="invoking" @click="onInvoke">调用</el-button></template>
    </el-dialog>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import { listMcpTools, createMcpTool, updateMcpTool, deleteMcpTool, invokeMcpTool, type McpTool, type ToolKind } from '@/api/mcpTools'
import { ApiError } from '@/api/errors'

const loading = ref(false); const saving = ref(false); const invoking = ref(false)
const tools = ref<McpTool[]>([])
const formVisible = ref(false); const invokeVisible = ref(false)
const form = reactive({ name: '', description: '', kind: 'builtin' as ToolKind })
const schemaText = ref('{\n  "type": "object",\n  "properties": {}\n}')
const currentTool = ref<McpTool | null>(null)
const argsText = ref('{}'); const invokeResult = ref('')

async function load() {
  loading.value = true
  try { tools.value = (await listMcpTools()).items } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
function openCreate() { Object.assign(form, { name: '', description: '', kind: 'builtin' }); schemaText.value = '{\n  "type": "object",\n  "properties": {}\n}'; formVisible.value = true }
async function onCreate() {
  saving.value = true
  try {
    const schema = JSON.parse(schemaText.value)
    await createMcpTool({ name: form.name, description: form.description, kind: form.kind, schema })
    ElMessage.success('已注册'); formVisible.value = false; await load()
  } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '注册失败(Schema 须合法 JSON)') } finally { saving.value = false }
}
async function onToggle(row: McpTool) { try { await updateMcpTool(row.id, { enabled: !row.enabled }); ElMessage.success('已更新'); await load() } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') } }
async function onDelete(row: McpTool) {
  const v = await ElMessageBox.confirm(`删除工具「${row.name}」?`, '确认', { type: 'warning' }).catch(() => null)
  if (!v) return
  try { await deleteMcpTool(row.id); ElMessage.success('已删除'); await load() } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') }
}
function openInvoke(row: McpTool) { currentTool.value = row; argsText.value = '{}'; invokeResult.value = ''; invokeVisible.value = true }
async function onInvoke() {
  if (!currentTool.value) return
  invoking.value = true
  try { const args = JSON.parse(argsText.value); const r = await invokeMcpTool(currentTool.value.id, { args }); invokeResult.value = JSON.stringify(r.result, null, 2) }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '调用失败') } finally { invoking.value = false }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
.result { background: var(--hf-bg-hover); border-radius: var(--hf-radius-md); padding: 12px; margin-top: 12px; max-height: 200px; overflow: auto; }
</style>
```

- [ ] **Step 2: 验证** — `/mcp-tools` 注册工具 + 调用调试有结果。`pnpm build` 通过。
- [ ] **Step 3: Commit** — `git add web/src/views/mcpTools && git commit -m "feat(web): MCP 工具管理(注册/启停/调试调用)" -m "Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"`

---

### Task 16: 会话日志

**Files:** Create: `web/src/views/logs/Index.vue`

- [ ] **Step 1: 写页面(过滤栏 + 表格 + 详情抽屉)**

```vue
<!-- web/src/views/logs/Index.vue -->
<template>
  <PageContainer title="会话日志">
    <template #actions><el-button :loading="loading" @click="load">刷新</el-button></template>
    <el-card shadow="never" class="card">
      <div class="filter">
        <el-select v-model="filter.app_id" placeholder="应用" clearable style="width:180px"><el-option v-for="a in apps" :key="a.id" :label="a.name" :value="a.id" /></el-select>
        <el-select v-model="filter.user_id" placeholder="用户" clearable style="width:160px"><el-option v-for="u in users" :key="u.id" :label="u.username" :value="u.id" /></el-select>
        <el-date-picker v-model="filter.range" type="datetimerange" range-separator="至" start-placeholder="开始" end-placeholder="结束" />
        <el-button type="primary" @click="load">查询</el-button>
      </div>
      <el-table :data="logs" v-loading="loading" size="default">
        <el-table-column label="时间" width="180"><template #default="{ row }">{{ formatDateTime(row.created_at) }}</template></el-table-column>
        <el-table-column label="应用" width="140"><template #default="{ row }">{{ appName(row.app_id) }}</template></el-table-column>
        <el-table-column label="用户" width="120"><template #default="{ row }">{{ userName(row.user_id) }}</template></el-table-column>
        <el-table-column label="角色" width="90"><template #default="{ row }">{{ row.role }}</template></el-table-column>
        <el-table-column label="内容" show-overflow-tooltip><template #default="{ row }">{{ row.content || '(空)' }}</template></el-table-column>
        <el-table-column label="Token" width="100"><template #default="{ row }">{{ row.tokens ? `${row.tokens.prompt}/${row.tokens.completion}` : '-' }}</template></el-table-column>
        <el-table-column label="耗时" width="90"><template #default="{ row }">{{ row.latency_ms ? `${row.latency_ms}ms` : '-' }}</template></el-table-column>
        <el-table-column label="状态" width="110"><template #default="{ row }"><el-tag v-if="row.error_code" type="danger" size="small">{{ row.error_code }}</el-tag><el-tag v-else type="success" size="small">ok</el-tag></template></el-table-column>
        <el-table-column label="操作" width="80" fixed="right"><template #default="{ row }"><el-button size="small" @click="openDetail(row)">详情</el-button></template></el-table-column>
      </el-table>
    </el-card>

    <el-drawer v-model="detailVisible" title="消息详情" size="480px">
      <el-descriptions v-if="current" :column="1" border>
        <el-descriptions-item label="ID">{{ current.id }}</el-descriptions-item>
        <el-descriptions-item label="角色">{{ current.role }}</el-descriptions-item>
        <el-descriptions-item label="内容">{{ current.content }}</el-descriptions-item>
        <el-descriptions-item label="Token">{{ current.tokens ? JSON.stringify(current.tokens) : '-' }}</el-descriptions-item>
        <el-descriptions-item label="耗时">{{ current.latency_ms }}ms</el-descriptions-item>
        <el-descriptions-item label="成本">{{ current.cost ?? '-' }}</el-descriptions-item>
        <el-descriptions-item label="错误">{{ current.error_code ?? '-' }}</el-descriptions-item>
      </el-descriptions>
    </el-drawer>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import { listApps, type App } from '@/api/apps'
import { listUsers, type User } from '@/api/users'
import client from '@/api/client'
import type { KeysetResp, Message } from '@/api/conversations'
import { ApiError } from '@/api/errors'
import { formatDateTime } from '@/utils/format'

const loading = ref(false); const detailVisible = ref(false)
const logs = ref<Message[]>([]); const current = ref<Message | null>(null)
const apps = ref<App[]>([]); const users = ref<User[]>([])
const filter = reactive({ app_id: null as number | null, user_id: null as number | null, range: null as [Date, Date] | null })
function appName(id: number) { return apps.value.find((a) => a.id === id)?.name ?? id }
function userName(id: number) { return users.value.find((u) => u.id === id)?.username ?? id }
async function load() {
  loading.value = true
  try {
    const resp = await client.get<KeysetResp<Message>>('/messages', { params: { limit: 50 } })
    logs.value = resp.data.items
  } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
function openDetail(row: Message) { current.value = row; detailVisible.value = true }
onMounted(async () => { apps.value = (await listApps()).items; users.value = (await listUsers()).items; await load() })
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
.filter { display: flex; gap: 8px; margin-bottom: 12px; flex-wrap: wrap; }
</style>
```

> 注:日志页用 `client.get('/messages')` 直接取大表接口(filter 后端未实现,前端 mock 全量返回)。这符合 frontend-spec §4.1"列表走 api 模块"——此处因 `/messages` 无专用 api 函数,直接用 client;若要严格,可补 `api/logs.ts`。本任务保留 client 直用以减少文件,后续后端联调时按需抽离。

- [ ] **Step 2: 验证** — `/logs` 见日志表 + 详情抽屉 + 错误码 tag。`pnpm build` 通过。
- [ ] **Step 3: Commit** — `git add web/src/views/logs && git commit -m "feat(web): 会话日志页(过滤+详情+错误码)" -m "Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"`

---

### Task 17: API Key

**Files:** Create: `web/src/views/apiKeys/Index.vue`

- [ ] **Step 1: 写页面(列表 + 创建明文仅显示一次 + 撤销)**

```vue
<!-- web/src/views/apiKeys/Index.vue -->
<template>
  <PageContainer title="API Key">
    <template #actions><el-button type="primary" @click="dialogVisible = true">创建 API Key</el-button></template>
    <el-card shadow="never" class="card">
      <el-table :data="keys" v-loading="loading" size="default">
        <el-table-column prop="name" label="名称" />
        <el-table-column label="Key 前缀" width="160"><template #default="{ row }"><code>{{ row.prefix }}…</code></template></el-table-column>
        <el-table-column label="状态" width="90"><template #default="{ row }"><el-tag :type="row.enabled ? 'success' : 'info'" size="small">{{ row.enabled ? '启用' : '停用' }}</el-tag></template></el-table-column>
        <el-table-column label="过期时间" width="180"><template #default="{ row }">{{ formatDateTime(row.expires_at) }}</template></el-table-column>
        <el-table-column label="创建时间" width="180"><template #default="{ row }">{{ formatDateTime(row.created_at) }}</template></el-table-column>
        <el-table-column label="操作" width="100" fixed="right"><template #default="{ row }"><el-button size="small" type="danger" @click="onRevoke(row)">撤销</el-button></template></el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="dialogVisible" title="创建 API Key" width="440px">
      <el-form :model="form" label-width="100px">
        <el-form-item label="名称"><el-input v-model="form.name" /></el-form-item>
        <el-form-item label="过期时间"><el-date-picker v-model="form.expires_at" type="datetime" style="width:100%" /></el-form-item>
      </el-form>
      <template #footer><el-button @click="dialogVisible = false">取消</el-button><el-button type="primary" :loading="saving" @click="onCreate">创建</el-button></template>
    </el-dialog>

    <el-dialog v-model="secretVisible" title="API Key 明文(仅显示一次)" width="500px">
      <el-alert type="warning" :closable="false" show-icon>请立即复制保存,关闭后无法再次查看。</el-alert>
      <el-input :model-value="secret" readonly class="secret" />
      <template #footer><el-button type="primary" @click="secretVisible = false">我已保存</el-button></template>
    </el-dialog>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import { listApiKeys, createApiKey, deleteApiKey, type ApiKey } from '@/api/apiKeys'
import { ApiError } from '@/api/errors'
import { formatDateTime } from '@/utils/format'

const loading = ref(false); const saving = ref(false)
const keys = ref<ApiKey[]>([])
const dialogVisible = ref(false); const secretVisible = ref(false)
const secret = ref('')
const form = reactive({ name: '', expires_at: null as string | null })
async function load() {
  loading.value = true
  try { keys.value = (await listApiKeys()).items } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
async function onCreate() {
  saving.value = true
  try { const r = await createApiKey({ name: form.name, expires_at: form.expires_at ?? undefined }); secret.value = r.secret; dialogVisible.value = false; secretVisible.value = true; ElMessage.success('已创建'); await load() }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '创建失败') } finally { saving.value = false }
}
async function onRevoke(row: ApiKey) {
  const v = await ElMessageBox.confirm(`撤销「${row.name}」?`, '确认', { type: 'warning' }).catch(() => null)
  if (!v) return
  try { await deleteApiKey(row.id); ElMessage.success('已撤销'); await load() } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
.secret { margin-top: 12px; }
</style>
```

- [ ] **Step 2: 验证** — `/api-keys` 创建后弹明文一次,撤销确认。`pnpm build` 通过。
- [ ] **Step 3: Commit** — `git add web/src/views/apiKeys && git commit -m "feat(web): API Key 管理(明文仅显一次+撤销)" -m "Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"`

---

### Task 18: 用户管理

**Files:** Create: `web/src/views/users/Index.vue`

- [ ] **Step 1: 写页面(列表 + 创建 + 启停 + 重置密码)**

```vue
<!-- web/src/views/users/Index.vue -->
<template>
  <PageContainer title="用户管理">
    <template #actions><el-button type="primary" @click="dialogVisible = true">新建用户</el-button></template>
    <el-card shadow="never" class="card">
      <el-table :data="users" v-loading="loading" size="default">
        <el-table-column prop="username" label="用户名" />
        <el-table-column label="角色" width="120"><template #default="{ row }"><RoleTag :role="row.role" /></template></el-table-column>
        <el-table-column label="状态" width="100"><template #default="{ row }"><el-tag :type="row.disabled ? 'danger' : 'success'" size="small">{{ row.disabled ? '禁用' : '正常' }}</el-tag></template></el-table-column>
        <el-table-column label="创建时间" width="180"><template #default="{ row }">{{ formatDateTime(row.created_at) }}</template></el-table-column>
        <el-table-column label="操作" width="260" fixed="right">
          <template #default="{ row }">
            <el-button size="small" @click="onToggleRole(row)">{{ row.role === 'admin' ? '降为用户' : '升为管理员' }}</el-button>
            <el-button size="small" @click="onToggleDisable(row)">{{ row.disabled ? '启用' : '禁用' }}</el-button>
            <el-button size="small" @click="openReset(row)">重置密码</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="dialogVisible" title="新建用户" width="420px">
      <el-form :model="form" label-width="80px">
        <el-form-item label="用户名"><el-input v-model="form.username" /></el-form-item>
        <el-form-item label="密码"><el-input v-model="form.password" type="password" show-password /></el-form-item>
        <el-form-item label="角色"><el-select v-model="form.role" style="width:100%"><el-option label="管理员" value="admin" /><el-option label="普通用户" value="user" /></el-select></el-form-item>
      </el-form>
      <template #footer><el-button @click="dialogVisible = false">取消</el-button><el-button type="primary" :loading="saving" @click="onCreate">创建</el-button></template>
    </el-dialog>

    <el-dialog v-model="resetVisible" title="重置密码" width="400px">
      <el-input v-model="newPassword" type="password" show-password placeholder="新密码(≥6 位)" />
      <template #footer><el-button @click="resetVisible = false">取消</el-button><el-button type="primary" @click="onReset">确认</el-button></template>
    </el-dialog>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import RoleTag from '@/components/RoleTag.vue'
import { listUsers, createUser, updateUser, resetPassword, type User } from '@/api/users'
import { ApiError } from '@/api/errors'
import { formatDateTime } from '@/utils/format'

const loading = ref(false); const saving = ref(false)
const users = ref<User[]>([])
const dialogVisible = ref(false); const resetVisible = ref(false)
const form = reactive({ username: '', password: '', role: 'user' as 'admin' | 'user' })
const resetTarget = ref<User | null>(null); const newPassword = ref('')
async function load() {
  loading.value = true
  try { users.value = (await listUsers()).items } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
async function onCreate() {
  saving.value = true
  try { await createUser({ username: form.username, password: form.password, role: form.role }); ElMessage.success('已创建'); dialogVisible.value = false; await load() }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '创建失败') } finally { saving.value = false }
}
async function onToggleRole(row: User) { try { await updateUser(row.id, { role: row.role === 'admin' ? 'user' : 'admin' }); ElMessage.success('已更新'); await load() } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') } }
async function onToggleDisable(row: User) { try { await updateUser(row.id, { disabled: !row.disabled }); ElMessage.success('已更新'); await load() } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') } }
function openReset(row: User) { resetTarget.value = row; newPassword.value = ''; resetVisible.value = true }
async function onReset() {
  if (!resetTarget.value) return
  try { await resetPassword(resetTarget.value.id, { new_password: newPassword.value }); ElMessage.success('已重置'); resetVisible.value = false } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
</style>
```

- [ ] **Step 2: 验证** — `/users`(admin)见用户表 + 创建 + 角色切换 + 重置密码。普通用户访问被守卫拦回 `/dashboard`。`pnpm build` 通过。
- [ ] **Step 3: Commit** — `git add web/src/views/users && git commit -m "feat(web): 用户管理(创建/角色/启停/重置密码)" -m "Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"`

---

### Task 19: 个人设置

**Files:** Create: `web/src/views/settings/Index.vue`

- [ ] **Step 1: 写页面(改密码表单)**

```vue
<!-- web/src/views/settings/Index.vue -->
<template>
  <PageContainer title="个人设置">
    <el-card shadow="never" class="card" style="max-width:520px">
      <template #header>修改密码</template>
      <el-form :model="form" label-width="120px">
        <el-form-item label="当前密码"><el-input v-model="form.old_password" type="password" show-password /></el-form-item>
        <el-form-item label="新密码"><el-input v-model="form.new_password" type="password" show-password /></el-form-item>
        <el-form-item><el-button type="primary" :loading="saving" @click="onSave">修改密码</el-button></el-form-item>
      </el-form>
    </el-card>
    <el-card shadow="never" class="card" style="max-width:520px">
      <template #header>API Key</template>
      <el-button type="primary" @click="router.push('/api-keys')">管理我的 API Key</el-button>
    </el-card>
  </PageContainer>
</template>

<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import { changePassword } from '@/api/auth'
import { ApiError } from '@/api/errors'

const router = useRouter()
const saving = ref(false)
const form = reactive({ old_password: '', new_password: '' })
async function onSave() {
  saving.value = true
  try { await changePassword({ old_password: form.old_password, new_password: form.new_password }); ElMessage.success('已修改'); form.old_password = ''; form.new_password = '' }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '修改失败') } finally { saving.value = false }
}
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); margin-bottom: var(--hf-gap-section); }
</style>
```

- [ ] **Step 2: 验证** — `/settings` 改密码表单可提交。`pnpm build` 通过。
- [ ] **Step 3: Commit** — `git add web/src/views/settings && git commit -m "feat(web): 个人设置页(改密码+API Key 入口)" -m "Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"`

---

### Task 20: 工作流列表与画布占位

**Files:** Create: `web/src/views/workflows/List.vue`, `web/src/views/workflows/Canvas.vue`

- [ ] **Step 1: `List.vue`**

```vue
<!-- web/src/views/workflows/List.vue -->
<template>
  <PageContainer title="工作流">
    <template #actions><el-button type="primary" @click="ElMessage.info('画布编辑器开发中(红线7降级预案)')">新建工作流</el-button></template>
    <el-card shadow="never" class="card">
      <el-table :data="workflows" v-loading="loading" size="default">
        <el-table-column prop="name" label="名称" />
        <el-table-column prop="description" label="描述" />
        <el-table-column prop="latest_version" label="最新版本" width="100" />
        <el-table-column label="活跃版本" width="100"><template #default="{ row }">{{ row.active_version ?? '-' }}</template></el-table-column>
        <el-table-column label="创建时间" width="180"><template #default="{ row }">{{ formatDateTime(row.created_at) }}</template></el-table-column>
        <el-table-column label="操作" width="140" fixed="right">
          <template #default="{ row }">
            <el-button size="small" @click="router.push(`/workflows/${row.id}/canvas`)">打开画布</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import { listWorkflows, type Workflow } from '@/api/workflows'
import { ApiError } from '@/api/errors'
import { formatDateTime } from '@/utils/format'

const router = useRouter()
const loading = ref(false); const workflows = ref<Workflow[]>([])
async function load() {
  loading.value = true
  try { workflows.value = (await listWorkflows()).items } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
</style>
```

- [ ] **Step 2: `Canvas.vue`(占位,贴红线7降级说明)**

```vue
<!-- web/src/views/workflows/Canvas.vue -->
<template>
  <PageContainer title="工作流画布">
    <template #actions><el-button @click="router.push('/workflows')">返回列表</el-button></template>
    <el-result icon="info" title="画布编辑器开发中" sub-title="按 CLAUDE.md §7 红线 7:Workflow 画布 6 周里程碑内需跑通「开始→LLM→结束」最小闭环;逾期降级为 JSON/YAML 编辑器 + 节点列表 UI。">
      <template #extra>
        <el-button type="primary" @click="showJson = !showJson">{{ showJson ? '收起' : '查看' }} DSL(JSON)</el-button>
      </template>
    </el-result>
    <el-card v-if="showJson" shadow="never" class="card">
      <pre class="dsl">{{ dslText }}</pre>
    </el-card>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, ref, computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import { getWorkflow, type WorkflowDetail } from '@/api/workflows'
import { ApiError } from '@/api/errors'

const route = useRoute(); const router = useRouter()
const showJson = ref(false); const wf = ref<WorkflowDetail | null>(null)
const dslText = computed(() => wf.value ? JSON.stringify(wf.value.dsl, null, 2) : '')
async function load() {
  try { wf.value = await getWorkflow(Number(route.params.id)) } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
.dsl { background: var(--hf-bg-hover); border-radius: var(--hf-radius-md); padding: 12px; overflow: auto; font-family: ui-monospace, monospace; }
</style>
```

- [ ] **Step 3: 验证** — `/workflows` 列表 + 画布占位页 + DSL 查看。`pnpm build` 通过。
- [ ] **Step 4: Commit** — `git add web/src/views/workflows && git commit -m "feat(web): 工作流列表+画布占位(红线7降级)" -m "Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"`

---

## Phase 3 — 联调验收与文档同步

### Task 21: 全量构建、可视化验收与文档同步

**Files:**
- Modify: `CLAUDE.md`(§3.3 依赖核对)
- Modify: `docs/frontend-spec.md`(§1 核对;若有偏差补 changelog)
- Modify: `TASKS.md`(勾选 P0-WEB-004/005/006 相关前端项的状态备注)

- [ ] **Step 1: 全量构建**

Run:
```bash
cd web && pnpm install && pnpm build
```
Expected: `vue-tsc -b` 与 `vite build` 全部通过,无类型错误。

- [ ] **Step 2: 可视化冒烟(对照 spec §11 验收)**

Run: `cd web && pnpm dev`,浏览器 `http://localhost:5173`:
- [ ] 登录 `admin`/`admin123` → 跳 `/dashboard`,侧栏见完整菜单(含「管理」组)
- [ ] 仪表盘 4 卡片 + 最近会话表
- [ ] `/providers` 列表 + 新建抽屉 + 测试连接(412ms) + 模型抽屉
- [ ] `/datasets` 列表 → 点进详情 → 上传 .md 见新行 → 检索调试有命中
- [ ] `/apps` 列表 → 点进编辑 → chat 应用 Prompt 调试逐字流式;切到 agent 应用有 Agent 配置 tab
- [ ] `/chat` 选应用 → 新建会话 → 发消息 → 逐字流式 + Markdown 渲染
- [ ] `/mcp-tools` 注册工具 + 调用有结果
- [ ] `/logs` 日志表 + 详情抽屉 + 错误码 tag
- [ ] `/api-keys` 创建后明文弹一次 + 撤销
- [ ] `/users` 创建/角色切换/重置密码
- [ ] `/workflows` 列表 + 画布占位 + DSL
- [ ] `/settings` 改密码表单
- [ ] 登出 → 登录 `alice`/`alice123`(普通用户)→ 侧栏不见「管理」组;手动访问 `/providers` 被守卫拦回 `/dashboard` + 提示

- [ ] **Step 3: 文档同步**

- `CLAUDE.md` §3.3:核对新增依赖(UnoCSS/MSW/SSE/markdown/highlight/dayjs/sass/iconify)已登记;§8.2 skills 索引无需改。
- `docs/frontend-spec.md` §1:核对依赖表;changelog 加一行 `2026-07-01:落地全 MVP 模块导航壳 + MSW 静态 mock + UnoCSS/token,见 docs/superpowers/specs/2026-07-01-frontend-mvp-pages-design.md`。
- `TASKS.md`:在 P0-WEB-004/005/006 项备注「前端壳已落地(mock),待后端联调」。

- [ ] **Step 4: Commit**

```bash
git add CLAUDE.md docs/frontend-spec.md TASKS.md
git commit -m "docs: 同步前端 MVP 导航壳落地(依赖/规范/任务状态)

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"
```

- [ ] **Step 5: 最终验证**

Run: `cd web && pnpm build`
Expected: 通过。计划完成。

---

## Self-Review 结论

**Spec coverage**:spec §1-13 已逐段覆盖 —— 菜单树(Task 5/6)、14 页清单(Task 10-20)、token(Task 1)、布局(Task 6)、Mock 策略(Task 8/9)、目录骨架(全计划)、依赖(Task 1/21)、路由约定(Task 5)、验收(Task 21)、Agent/MCP 归属(Task 13/15)、契约层(Task 3 + 引用 frontend-api-contract.md)。无遗漏。

**类型一致性**:`PageResp` 定义于 `users.ts` 并被各域 re-import;`KeysetResp` 定义于 `conversations.ts` 被 `datasets`/`workflows`/`logs` 复用;`StreamHandlers` 定义于 `sse.ts` 被 `apps`/`conversations`/`workflows` 与 `useStreamChat` 复用;`McpTool` 由 `mcpTools.ts` 导出供 `apps.ts` import。各 handler 返回字段与 `api/*.ts` 类型对齐。

**已知小瑕疵(实现时修正)**:
- Task 9 Step 8 `handlers/datasets.ts` 的 `http.patch('/api/document-chunks/:id', ...)` 回调须写为 `async ({ params, request }) =>`,正文已注。
- Task 9 Step 11 `handlers/files.ts` 顶部须补 `import { HttpResponse } from 'msw'`。
- Task 16 日志页直接用 `client.get('/messages')`;若评审要求严格分层,可补 `api/logs.ts`(非阻塞)。

这些已在对应步骤标注,实现时照做即可。
