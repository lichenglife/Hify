# MVP-APP-001 应用 CRUD 设计

> 对应 TASKS.md MVP-APP-001。阶段 0 apps 表已有(chat 域所有),后端只实现了 `POST /apps`(admin)+ `GET /apps`。
> 本任务补齐 CRUD + 权限框架,为 MVP-APP-002/003 及 Agent/Workflow 打基础。
> 上位约束:`CLAUDE.md` §2.1(应用类型 chat/agent/workflow)、`.claude/architecture.md` §11(apps 归 chat)。

---

## 1. 范围

### 做

- **补齐 apps CRUD**:`GET /apps/:id`、`PATCH /apps/:id`、`DELETE /apps/:id`(已有 `GET /apps` + `POST /apps`)。
- **权限框架**:
  - `POST /apps`:admin 组(仅 admin 能建,阶段 0 现状,决策 1)。
  - `GET /apps`:普通用户只看自己的;admin 看全部。
  - `GET/PATCH/DELETE /apps/:id`:owner 或 admin(owner 校验框架就绪,当前因仅 admin 建所以 owner=admin)。
- **type 限制**:`POST /apps` 仅接受 `chat`(决策 2;agent/workflow 引擎未实现)。
- **前端对齐**:List.vue(类型筛选/删除)、Edit.vue(PATCH 保存)。

### 不做(留后续)

- MVP-APP-002 Prompt 编辑调试(`/preview/stream`)。
- MVP-APP-003 应用绑定知识库(`app_datasets` 表)。
- publish / copy 端点(backlog)。
- agent-config / tools 绑定(属 Agent 域 MVP-AGENT-001)。
- 普通用户建 app(决策 1 选 admin 组;验收"普通用户管理自己创建的"暂不适用,留待开放)。

---

## 2. 决策(已确认)

| # | 决策 | 取值 | 理由 |
|---|---|---|---|
| 1 | POST /apps 权限 | admin 组 | 与阶段 0 一致;普通用户暂不能建 app |
| 2 | type 限制 | 仅 chat | agent/workflow 引擎未实现,建了调不通 |
| 3 | 前端 API 封装 | 保留全套 | 002/003 后端再补,避免反复改前端 |

> 决策 1 与 TASKS.md 验收"普通用户只能管理自己创建的"有偏差(普通用户不能建)。记录为已知限制,后续开放普通用户建 app 时,owner 校验框架已就绪(只改路由)。

---

## 3. 改动点

### 后端(internal/chat)

| 文件 | 改动 |
|---|---|
| `repo.go` | 补 `UpdateApp`( selective columns)+ `DeleteApp`(软删)+ `ListApps`(加 owner 过滤参数) |
| `service.go` | 补 `GetApp`(权限校验)+ `UpdateApp`(owner/admin)+ `DeleteApp`(owner/admin);`CreateApp` 强制 type=chat;`ListApps` 加 owner 过滤 |
| `dto.go` | 补 `UpdateAppReq`(name/description/system_prompt/provider_model_id/config,published 可选) |
| `handler.go` | 补 `getApp`/`updateApp`/`deleteApp` 端点;`createApp` 强制 type=chat;`listApps` owner 过滤 |
| `router.go` | `POST /apps` 留 admin 组;`GET/PATCH/DELETE /apps/:id` 注册 auth 组 |

### 前端(web)

| 文件 | 改动 |
|---|---|
| `views/apps/List.vue` | 类型筛选(chat only);删除按钮;admin 见全部 |
| `views/apps/Edit.vue` | PATCH 保存;非 owner 禁编辑(当前 admin=owner 同义) |

### 无 DDL 改动

apps 表(000004)已有,published/system_prompt/config/provider_model_id 字段齐全。

---

## 4. API

| Method | Path | 鉴权 | 说明 |
|---|---|---|---|
| GET | `/api/apps?type=chat` | auth | 列表(自己的;admin 全部) |
| POST | `/api/apps` | admin | 创建(type 强制 chat) |
| GET | `/api/apps/:id` | auth | 详情(owner/admin) |
| PATCH | `/api/apps/:id` | auth | 更新(owner/admin) |
| DELETE | `/api/apps/:id` | auth | 软删除(owner/admin) |

`UpdateAppReq`:`{ name?, description?, system_prompt?, provider_model_id?, config?, published? }`
- `type` 不可改(chk_apps_type + 业务约束)。

---

## 5. 变更记录

- **2026-07-07**:首版。3 决策确认(admin 建 / 仅 chat / 保留前端封装)。无 DDL 改动,补 CRUD + 权限框架。
