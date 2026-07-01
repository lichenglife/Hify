# 前端 MVP 页面导航壳设计(评审用)

> 日期:2026-07-01
> 范围:用 mock 数据铺设 Hify 全 MVP 模块的前端页面、侧栏菜单、表格、样式,供内部评审。
> 上位约束:`CLAUDE.md` §2.1/§3.3/§7、`docs/frontend-spec.md`、`docs/dev/openapi.yaml`、`docs/dev/stage0-api-contracts.md`。

---

## 1. 背景与目标

### 1.1 现状(2026-07-01 review)

阶段 0 骨架已完成:

- 工程骨架:Vue3 + Vite8 + Element Plus + Pinia + Vue Router + Axios(P0-WEB-001 ✅)
- API client:统一注入 JWT、解析 `error.code` envelope、401 自动登出(P0-WEB-002 ✅)
- 登录页 + 路由守卫 + auth store(P0-WEB-003 ✅)
- 登录联调(joint-001 ✅)

实际页面仅 `/login` 与 `/`(健康检查页)。对照 `frontend-spec.md` 缺:`layouts/components/composables/mocks/styles/utils` 目录、UnoCSS+token、MSW、侧栏布局壳,以及全部业务页面。

### 1.2 本次目标

- 铺设**全 MVP 模块**的导航壳与列表/表格/表单页面(mock 数据)
- 优先:侧栏菜单、表格、统一样式(token),供内部评审产品形态
- 后端未就绪,全部走 MSW mock;后端就绪后关 `VITE_USE_MOCK` 即切真实接口

### 1.3 已确认的范围决策

| 维度 | 取值 |
|---|---|
| 广度 | 全 MVP 模块导航壳(仪表盘/应用/聊天/工作流/知识库/模型配置/MCP 工具/会话日志/API Key/用户管理/设置) |
| 深度 | 静态 mock + 模拟流式:列表/详情真实,增删改仅 toast,聊天 SSE 逐字模拟 |
| 样式 | UnoCSS + 设计 token(`styles/tokens.css`),完全符合 frontend-spec §7 |
| 路径 | 方案 A:MSW per-domain + MainLayout 侧栏壳 + 懒加载路由模块 |

---

## 2. Agent 与 MCP 工具的归属(澄清)

- **Agent 是应用类型**(`type=agent`),非独立模块。配置在 `/apps/:id` 编辑页的 Agent 配置 tab,契约见 `GET/PUT /api/apps/:id/agent-config`、`GET/PUT /api/apps/:id/tools`。**不做占位**,做成真实配置形态。
- **MCP 工具是独立管理模块**:契约 `/api/mcp-tools`(列表/注册/调用),对应 TASKS MVP-MCP-002 前端管理页,菜单「管理」组下单列 `/mcp-tools`。
- 两者通过 app 编辑页的「工具绑定」关联(从 MCP 工具列表多选)。

---

## 3. 导航菜单树

```
工作台
├─ 仪表盘          /dashboard          admin/user

应用
├─ 应用管理        /apps               admin/user(仅自己创建可编辑)
├─ 聊天            /chat               admin/user
├─ 工作流          /workflows          admin/user(画布占位"开发中")

知识
├─ 知识库          /datasets           admin/user

管理  (仅 admin 可见)
├─ 模型配置        /providers
├─ MCP 工具        /mcp-tools
├─ 会话日志        /logs
├─ API Key         /api-keys
├─ 用户管理        /users

设置
├─ 个人设置        /settings           admin/user
```

- 顶栏:折叠按钮 + Logo + 用户菜单(`el-dropdown`:用户名/角色徽标/退出)
- admin 独有「管理」整组;普通用户隐藏,路由守卫 `requiresAdmin` 兜底
- `/apps` 是管理 CRUD;`/chat` 是实际对话工作台

---

## 4. 页面清单与核心元素

| 路由 | 页面 | 核心元素(mock 行为) |
|---|---|---|
| `/login` | 登录 | (已有)表单+校验+错误码 |
| `/dashboard` | 仪表盘 | 4 统计卡 + 最近会话表 + 近 7 日调用量(静态条形) |
| `/apps` | 应用管理 | 表格(名称/类型 tag/模型/状态/创建时间)+ 创建抽屉(选 chat/agent/workflow)+ 编辑入口 |
| `/apps/:id` | 应用编辑 | Tab:基础信息 / Prompt 编辑+实时调试(模拟流式) / 知识库绑定 / Agent 配置(模型/迭代轮数/工具绑定) / 预览调试;type=agent 显示 Agent 配置 tab |
| `/chat` | 聊天 | 左:会话列表+新建;中:消息流(SSE 模拟流式)+Markdown 渲染;右:知识库多选 |
| `/workflows` | 工作流 | 表格 + 「新建」提示「画布开发中」占位页(贴红线 7 降级说明) |
| `/datasets` | 知识库列表 | 表格(名称/embedding 模型/维度/文档数)+ 创建对话框(模型+维度创建后不可改) |
| `/datasets/:id` | 知识库详情 | 文档表(文件名/大小/状态/分段数)+ 上传(.md/.txt)+ 检索调试面板 |
| `/providers` | 模型配置 | 供应商表(hint 不回显 key)+ 抽屉编辑+子模型表+测试连接 |
| `/mcp-tools` | MCP 工具 | 工具表 + 注册(admin)+ 调用日志入口 |
| `/logs` | 会话日志 | 过滤栏(app/user/时间)+ 表(输入/输出/Token/耗时/错误)+ 详情抽屉 |
| `/api-keys` | API Key | 表 + 创建(明文仅显示一次弹窗)+ 撤销确认 |
| `/users` | 用户管理 | 表(用户名/角色/状态)+ 创建/禁用/重置密码 |
| `/settings` | 个人设置 | 改密码表单 + 个人 API Key 快捷入口 |

**通用约定**:

- 列表统一 `el-table` + 分页(静态 fixtures 切片)
- 创建/编辑统一 `el-drawer`/`el-dialog`
- 聊天 Markdown 用 `markdown-it` + `highlight.js`
- 静态 fixtures 按 openapi.yaml 响应结构生成

---

## 5. 设计 token 与样式

### 5.1 token(`styles/tokens.css`)

```css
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

  --hf-shadow-dropdown: 0 4px 10px rgba(0,0,0,.08);
  --hf-shadow-drawer: -6px 0 16px rgba(0,0,0,.08);

  --hf-gap-page: 16px;
  --hf-gap-section: 12px;
}
```

### 5.2 EP 主题覆盖

`styles/element-overrides.scss` 把 `--el-color-primary` 等映射到 `--hf-color-primary`,组件库与 token 联动。

### 5.3 样式优先级(frontend-spec §7)

1. 设计 token(CSS 变量)——颜色/阴影/圆角必须来自此
2. UnoCSS 原子类——布局/间距/flex/grid/字号
3. scoped CSS——仅组件内部位置/层级

**禁止**:裸色值(`#xxx`/`rgb()`/`hsl()`)、裸阴影、裸圆角、表格行 `transition: all`(只允许显式过渡 `background-color`)、浅底卡片加阴影(用 `--hf-border-default` 分层)。

---

## 6. 布局结构

```
┌─────────────────────────────────────────────────────┐
│ 顶栏 [≡] Hify        [用户名 角色 ▾ 退出]            │  56px
├──────────┬──────────────────────────────────────────┤
│ 侧栏     │   <router-view />                         │
│ el-menu  │   padding: var(--hf-gap-page)             │
│ 可折叠    │   背景: var(--hf-bg-page)                  │
│ 分组      │                                           │
└──────────┴──────────────────────────────────────────┘
   220px(展开) / 64px(折叠)
```

- 侧栏:`el-menu` `collapse` 模式,`el-menu-item-group` 分组(工作台/应用/知识 + 管理(admin) + 设置)
- 折叠态存 `app` store(`sidebarCollapsed`)
- `/login` 不套 MainLayout(独立全屏)
- 通用外壳 `components/PageContainer.vue`:标题 + 操作区插槽 + 内容区,保证 11 模块视觉一致

---

## 7. Mock 策略(MSW)

### 7.1 启动

`main.ts`:`VITE_USE_MOCK==='true' && DEV` 时 `import('./mocks/browser')` 启动 worker,`onUnhandledRequest:'bypass'`。生产 build tree-shake(frontend-spec §8.2)。

### 7.2 handlers 按域拆

`mocks/handlers/{auth,apps,conversations,datasets,providers,mcpTools,apiKeys,users,logs,workflows,system}.ts`,聚合到 `handlers.ts`。

### 7.3 静态 fixtures

`mocks/fixtures/*.ts` 按 openapi 响应结构写死,所有域共享。

### 7.4 静态 mock 边界

- 列表/详情:返真实 fixtures;分页用 query 参数切片
- 创建/编辑/删除:**仅 `ElMessage.success`,不真改 fixtures**(刷新复原)
- 错误态演示:删除「被引用」数据返 409、普通用户访问 admin 域返 403
- 聊天/Prompt 调试 SSE:`HttpResponse` + `ReadableStream` 按 token 逐字吐 `event: message`,末尾 `event: done` 带用量
- 测试连接:`POST /providers/:id/test` 延迟 500ms 返 `{ok:true,latency_ms}` 或随机 `provider_unauthorized`

---

## 8. 目录骨架(新建文件)

```
web/src/
├─ api/            client.ts✓ errors.ts✓ auth.ts✓
│                  + apps.ts conversations.ts datasets.ts providers.ts
│                    mcpTools.ts apiKeys.ts users.ts logs.ts workflows.ts system.ts
├─ components/     PageContainer.vue  StatCard.vue  RoleTag.vue  MarkdownView.vue
├─ composables/    useStreamChat.ts  usePagination.ts
├─ layouts/        MainLayout.vue
├─ mocks/          browser.ts  handlers.ts  handlers/*.ts  fixtures/*.ts
├─ router/         index.ts(扩展 11 路由 + requiresAuth/requiresAdmin/title)
├─ stores/         auth.ts✓  app.ts(加 sidebarCollapsed)
├─ styles/         tokens.css  reset.css  element-overrides.scss
├─ utils/          format.ts(dayjs 日期/大小)  sse.ts
└─ views/
   ├─ auth/Login.vue✓
   ├─ dashboard/Index.vue
   ├─ apps/{List,Edit}.vue
   ├─ chat/Index.vue
   ├─ workflows/{List,Canvas}.vue          ← Canvas 占位
   ├─ datasets/{List,Detail}.vue
   ├─ providers/Index.vue
   ├─ mcpTools/Index.vue
   ├─ logs/Index.vue
   ├─ apiKeys/Index.vue
   ├─ users/Index.vue
   └─ settings/Index.vue
```

---

## 9. 新增依赖(记入 CLAUDE.md §3.3)

`unocss` `@iconify/vue` `msw` `@microsoft/fetch-event-source` `markdown-it` `highlight.js` `dayjs` `sass`

`@vue-flow/core` 留到真正做画布时再装,占位页不需要。

### 9.1 vite 配置增量

`vite.config.ts` 加 UnoCSS 插件 + `@` → `src` 别名;`.env.development` 加 `VITE_USE_MOCK=true`。

---

## 10. 路由约定

```ts
{ path: '/datasets', component: DatasetsList, meta: { requiresAuth: true, title: '知识库' } }
{ path: '/providers', component: Providers, meta: { requiresAuth: true, requiresAdmin: true, title: '模型配置' } }
```

守卫(frontend-spec §6.2):

- 未登录访问 `requiresAuth` → 跳 `/login`
- 已登录但非 admin 访问 `requiresAdmin` → 跳 `/dashboard` + `ElMessage` 提示

---

## 11. 验收(评审标准)

- `pnpm install && pnpm dev` 起 MSW,登录(admin/admin)后见完整侧栏
- 11 个模块页可点入,表格/表单/分页可见,样式统一(token,无裸色值)
- 聊天页可发消息、看逐字流式、Markdown 渲染
- 应用编辑页 Agent 配置 tab 可见(模型/迭代轮数/工具绑定)
- 普通用户登录不见「管理」组,访问 admin 路由被守卫拦回 `/dashboard`
- `pnpm build` 通过(`vue-tsc` 严格检查)

---

## 11.5 前后端 API 契约层(联调前置)

完整 TS 类型 + 函数签名 + 不一致抹平见 **[docs/dev/frontend-api-contract.md](../../dev/frontend-api-contract.md)**。要点:

- 前端 `api/*.ts` 与后端 handler 双向对齐此契约,字段 snake_case 不做 map
- 抹平 openapi.yaml v0.2.0-mvp 与 stage0-api-contracts.md 的 5 处不一致:provider/provider_model 用 `kind`(不用 `type`/`capability`);补 `api_key_hint`/`model_count`/`is_default`/`provider_model_name`/`document_count`
- 分页双形态:管理列表 page-based(`{items,total,page,page_size}`)、时序大表 keyset(`{items,next_cursor,has_more}`)
- SSE 事件协议统一:`message`/`usage`/`tool_call`/`retrieval`/`done`/`error`
- mock ↔ 后端对接:MSW handler 按契约返回,切真实后端仅关 `VITE_USE_MOCK`,函数签名零改动

---

## 12. 不在本次范围

- 真实后端联调(MSW mock 即可)
- Workflow 画布真实交互(`@vue-flow/core`,占位页)
- 数据真持久化(刷新复原)
- 单元测试(阶段 0 不强制,可视化验收为主,frontend-spec §10)
- ESLint/simple-git-hooks(后续接)

---

## 13. 风险与边界

- **frontend-spec 引用的 `docs/ui-design-spec.md` 与本 spec 不存在冲突**:前者被 frontend-spec changelog 提及但实际未建文件,本 spec 即作为阶段 0/MVP 评审页的设计依据。
- **红线 7(Workflow 画布 6 周)**:本次画布只做占位页,不启动 6 周计时;真正开工时另起 spec。
- **依赖新增须同步 CLAUDE.md §3.3**:实现时一并更新,符合 frontend-spec §1「新增依赖先更新文档」。

---

## 变更记录

- 2026-07-01:首版。范围 = 全 MVP 模块导航壳 + 静态 mock + UnoCSS/token + 方案 A。
