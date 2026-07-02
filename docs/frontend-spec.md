# Hify 前端开发规范

> 上位约束:`CLAUDE.md` §3.3、`.claude/directory-standard.md`、`.claude/coding-standard.md`、`.claude/api-standard.md`、`.claude/error-code-standard.md`。
> 本文聚焦"前端代码怎么写"——目录、命名、分层、类型、错误处理、样式、Mock 切换。

---

## 1. 技术栈基线

固定使用,不引入替代品(避免单人维护负担):

| 类别 | 选型 |
|---|---|
| 框架 | Vue 3 (3.5+) + `<script setup lang="ts">` |
| 构建 | Vite 8 |
| 路由 | Vue Router 4(`createWebHistory`) |
| 状态 | Pinia 3 |
| UI 库 | Element Plus 2.x |
| 图标 | `@element-plus/icons-vue`(EP 内部用)、`@iconify/vue`(业务侧自由图标) |
| CSS 引擎 | UnoCSS + scoped CSS。原子类用于布局/间距;颜色/阴影/圆角必须经设计 token |
| HTTP | Axios(走自封装 `api/client.ts`)、`@microsoft/fetch-event-source`(SSE) |
| Markdown | `markdown-it` + `highlight.js` |
| 日期 | `dayjs` |
| Mock | MSW(Mock Service Worker),开发态 Service Worker 拦截 |
| 包管理 | pnpm |

> 任何新增依赖必须先更新本文档与 `CLAUDE.md` §3.3 表格。

---

## 2. 目录结构(强制)

```
web/src/
├─ api/              # 后端接口封装。一个业务域一个文件。
├─ assets/           # 静态资源(svg/png/字体)
├─ components/       # 跨页面复用的"展示组件",PascalCase
├─ composables/      # use* 组合函数,camelCase
├─ layouts/          # 路由级布局壳
├─ mocks/            # MSW handlers + fixtures(dev 专用)
├─ router/           # 路由表 + 守卫
├─ stores/           # Pinia 全局状态(仅跨页共享 + 持久态)
├─ styles/           # 设计 token / reset / EP 主题覆盖
├─ utils/            # 与业务/框架无关的纯函数(date/format/...)
├─ views/            # 路由对应的页面,按业务域分目录
├─ App.vue
└─ main.ts
```

### 2.1 命名规范

| 对象 | 规则 | 例 |
|---|---|---|
| `views/` 子目录 | 业务域名,kebab-case 或单词 | `auth/`、`datasets/`、`chat/`、`providers/` |
| 页面组件文件 | PascalCase | `Login.vue`、`List.vue`、`Detail.vue`、`Index.vue` |
| `components/` 文件 | PascalCase | `PageHeader.vue`、`ChatBubble.vue` |
| `composables/` 文件 | use 前缀 + camelCase | `useApi.ts`、`useStreamChat.ts` |
| `api/` 文件 | 业务域复数 | `apps.ts`、`datasets.ts`、`providers.ts` |
| `stores/` 文件 | 业务域单数 | `auth.ts`、`app.ts` |
| TS 类型 | PascalCase | `interface Dataset`、`type ChatRole` |
| 函数/变量 | camelCase | `fetchDatasets`、`isAdmin` |
| 常量 | UPPER_SNAKE | `TOKEN_KEY` |
| CSS 类名 | kebab-case | `.chat-bubble` |

### 2.2 一个页面允许的 import

页面文件(`views/**/*.vue`)只允许 import:

1. `vue` / `vue-router` / `pinia`
2. `element-plus` 组件 + 图标
3. `@/api/*`
4. `@/components/*` 与 `@/composables/*`
5. `@/stores/*`(仅 `auth` 与 `app`)
6. `@/utils/*`

**禁止**:页面直接 `import axios`、直接 `import` MSW、跨页面 import 其他 `views/`。

---

## 3. 三层分层(强制)

```
layouts ───┐
           ↓
        views ───→ composables ──┐
           │                     ↓
           └──→ components ──→ utils
                    ↓
                  stores(仅 auth/app)
```

**规则**:

- **layouts**:管路由级骨架(侧栏 + 顶栏 + outlet),不写业务逻辑
- **views**:管业务流程(拉数据、组装组件、处理用户行为),是 store 的主要消费者
- **components**:展示组件,**通过 props 接收数据、通过 emit 抛事件**,严禁直接读 store(壳组件 `UserMenu`、`AppLogo` 例外)
- **composables**:跨页面的可复用逻辑(loading 状态、SSE 流封装等)
- **stores**:仅装跨页共享的持久态(`auth` 用户/token、`app` 侧栏折叠/主题)。**列表数据不进 store**——放在页面内的 `ref` 即可

### 3.1 反例

```ts
// ❌ 错:组件直接读 store
// components/ChatBubble.vue
import { useAuthStore } from '@/stores/auth'
const auth = useAuthStore()  // 不允许

// ✅ 对:由 view 传入
// views/chat/Index.vue
<ChatBubble :role="msg.role" :username="auth.user?.username" />
```

```ts
// ❌ 错:页面绕过 api/ 直接 axios
import axios from 'axios'
const { data } = await axios.get('/api/datasets')

// ✅ 对:走 api/ 模块
import { listDatasets } from '@/api/datasets'
const items = await listDatasets()
```

---

## 4. API 层约定

### 4.1 文件骨架

```ts
// api/datasets.ts
import client from './client'

/** 与后端契约同名 snake_case 字段 */
export interface Dataset {
  id: number
  name: string
  description: string
  embedding_model: string
  embedding_dim: number
  owner_id: number
  created_at: string
}

export interface CreateDatasetReq {
  name: string
  description?: string
  embedding_model: string
  embedding_dim: number
}

export async function listDatasets(): Promise<Dataset[]> {
  const resp = await client.get<{ items: Dataset[] }>('/datasets')
  return resp.data.items
}

export async function createDataset(req: CreateDatasetReq): Promise<Dataset> {
  const resp = await client.post<Dataset>('/datasets', req)
  return resp.data
}
```

### 4.2 字段命名

- TS 接口字段 **保持 snake_case 与后端契约一致**(避免双向 map 增加心智负担)
- 仅当 UI 必须使用 camelCase(如 EP 组件强制)时,在 view 内局部 map

### 4.3 类型要求

- 每个导出函数必须有显式参数与返回类型
- 不允许 `any`(用 `unknown` + 类型守卫,或先定义 `interface`)

---

## 5. 错误处理

### 5.1 业务页面

```ts
import { ApiError } from '@/api/errors'
import { ElMessage } from 'element-plus'

async function submit() {
  try {
    await createDataset({ ... })
    ElMessage.success('已创建')
  } catch (e) {
    if (e instanceof ApiError) {
      ElMessage.error(e.message)
      // 表单字段错误
      if (e.fieldErrors) {
        e.fieldErrors.forEach(f => formRef.value?.validateField(f.field))
      }
    } else {
      ElMessage.error('未知错误')
    }
  }
}
```

### 5.2 不允许的写法

- `try { ... } catch {}` 静默吞错
- `.catch(console.error)` 不给用户反馈
- 在 `api/` 模块内 `ElMessage` 弹提示(应由 view 决定如何展示)

### 5.3 401 处理

由 `api/client.ts` 统一处理:清登录态 + 跳 `/login`。业务代码不需要再处理 401。

---

## 6. 路由约定

### 6.1 路由 meta

```ts
{
  path: '/datasets',
  component: DatasetsList,
  meta: { requiresAuth: true, title: '知识库' }
}

{
  path: '/providers',
  component: Providers,
  meta: { requiresAuth: true, requiresAdmin: true, title: '模型配置' }
}
```

### 6.2 守卫规则

- 未登录访问 `requiresAuth: true` 路由 → 跳 `/login`
- 已登录且 `requiresAdmin: true` 但角色非 admin → 跳 `/dashboard` + ElMessage 提示

---

## 7. 样式约定

### 7.1 优先级

1. **设计 token**(`styles/tokens.css` 的 CSS 变量)——所有颜色、阴影、圆角、动效必须来自此
2. **UnoCSS 原子类**——布局、间距、flex/grid、字号粗细
3. **scoped CSS**——仅用于组件内部的位置/层级关系

### 7.2 禁止

- 在 `.vue` 或 `.css` 文件中写 **任何裸色值**(`#xxx`、`rgb()`、`hsl()`)
- 写裸阴影、裸圆角
- 用 `transition: all` 在表格行/大列表上(只允许显式过渡 `background-color`)
- 在浅底卡片上加阴影(用 `--hf-border-default` 分层)

### 7.3 例

```vue
<!-- ✅ 用 token + UnoCSS -->
<div class="flex items-center gap-3 p-4 rounded-md"
     style="background: var(--hf-bg-surface); border: 1px solid var(--hf-border-default);">
  ...
</div>

<!-- ❌ 用裸值 -->
<div style="background: #fff; border: 1px solid #e5e7eb;">...</div>
```

---

## 8. Mock 切换

### 8.1 触发

`web/.env.development` 默认 `VITE_USE_MOCK=true`;后端就绪后改为 `false` 或删除变量。

### 8.2 实现

`main.ts`:

```ts
if (import.meta.env.VITE_USE_MOCK === 'true' && import.meta.env.DEV) {
  const { worker } = await import('./mocks/browser')
  await worker.start({ onUnhandledRequest: 'bypass' })
}
```

生产 build 因 `import.meta.env.DEV === false` 自动 tree-shake 掉。

### 8.3 SSE Mock

SSE 走 `fetch` + `ReadableStream`,MSW 用 `HttpResponse` 直接返回流。详见 `src/mocks/handlers.ts` 中 `chat/stream` 实现。

---

## 9. composables 使用守则

- 一个 composable 一个 use 前缀文件,返回 `{ state, actions }` 对象
- 不允许在 composable 内调 `ElMessage` 等 UI 副作用,由调用方决定如何展示
- 长生命周期资源(EventSource、interval)必须在 `onScopeDispose` 释放

例:

```ts
// composables/useApi.ts
export function useApi<T>(fn: () => Promise<T>) {
  const data = ref<T | null>(null)
  const loading = ref(false)
  const error = ref<ApiError | null>(null)

  async function run() {
    loading.value = true
    error.value = null
    try { data.value = await fn() }
    catch (e) { if (e instanceof ApiError) error.value = e; else throw e }
    finally { loading.value = false }
  }

  return { data, loading, error, run }
}
```

---

## 10. 测试 / Lint(本阶段)

- 阶段 0 不强制单元测试。可视化验收为主(见 design spec §9)
- `pnpm build` 必须通过(`vue-tsc` 严格检查)
- 后续接入 ESLint(antfu/eslint-config) + simple-git-hooks

---

## 11. Commit

遵循 `.claude/commit-standard.md`。前端典型 type:

| type | 用途 |
|---|---|
| `feat(web)` | 新增页面/组件/能力 |
| `fix(web)` | 修 bug |
| `style(web)` | 仅样式/token 调整(不影响逻辑) |
| `chore(web)` | 依赖、配置 |
| `docs(web)` | 前端文档 |

---

## 12. AI 编码前置自检清单

提交前对照本清单逐项打勾(若某项不适用直接 N/A):

- [ ] 没有页面直接 `import axios`/绕过 `api/` 模块
- [ ] 没有组件直接读 store(壳组件除外)
- [ ] 没有裸色值 / 裸阴影 / 裸圆角
- [ ] 所有 API 函数有显式参数/返回类型
- [ ] 错误处理走 `ApiError` 类型守卫,且用户能看到反馈
- [ ] 路由 meta 配齐 `requiresAuth` / `requiresAdmin` / `title`
- [ ] 新增依赖已记入 `CLAUDE.md` §3.3
- [ ] `pnpm build` 通过

---

## 变更记录

- **2026-06-23**:首版。配套 `docs/ui-design-spec.md` 与 `docs/superpowers/specs/2026-06-23-frontend-stage0-design.md`。
- **2026-07-01**:落地全 MVP 模块导航壳 + MSW 静态 mock + UnoCSS/token。14 个模块页(仪表盘/应用/聊天/工作流/知识库/模型配置/MCP 工具/会话日志/API Key/用户管理/设置)以 mock 数据可运行,供内部评审。设计与契约见 `docs/superpowers/specs/2026-07-01-frontend-mvp-pages-design.md` 与 `docs/dev/frontend-api-contract.md`;切真实后端仅需关 `VITE_USE_MOCK`。
