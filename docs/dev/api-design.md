# Hify API 设计文档(MVP 全量)

> 适用范围:Hify MVP 阶段(§2.1 必做能力)前后端所有 REST / SSE 接口。
> 上位约束:[CLAUDE.md](../../CLAUDE.md)、[.claude/api-standard.md](../../.claude/api-standard.md)、
> [.claude/error-code-standard.md](../../.claude/error-code-standard.md)、[.claude/logging-standard.md](../../.claude/logging-standard.md)、
> [docs/dev/database-design-spec.md](./database-design-spec.md)。
> 阶段 0 子集见 [docs/dev/stage0-api-contracts.md](./stage0-api-contracts.md);MVP 在阶段 0 基础上**完全向后兼容**地扩展。
> 机读 Swagger 规范:[docs/dev/openapi.yaml](./openapi.yaml)。

---

## 1. 设计原则

1. **资源驱动**:每个业务域映射一组复数 kebab-case 资源(`/api/datasets`、`/api/model-providers`、`/api/workflow-runs`)。
2. **职责单一**:handler 只做参数绑定、鉴权前置、调用 service、序列化;不做业务规则。
3. **两套鉴权并行**:浏览器走 `Authorization: Bearer <jwt>`,外部系统走 `X-Api-Key: <hify_xxx>`。
4. **错误统一 envelope**(见 §3.3);成功响应直接返回业务对象或 `{ items, next_cursor, has_more }`。
5. **流式接口走 SSE**,路径以 `/stream` 结尾,事件类型显式(`message` / `tool_call` / `step` / `done` / `error`)。
6. **写操作幂等键**(可选):`Idempotency-Key` 头用于创建会话、提交 workflow run 等;服务端 24h 去重。
7. **API 在 MVP 阶段不带版本前缀**(只对内);二期对外发布时再迁移到 `/api/v1`。

---

## 2. 资源全景图

| 域 | 路径根 | 说明 |
|----|--------|------|
| 健康检查 | `/api/health`, `/api/ready` | 探活 |
| 鉴权与用户 | `/api/auth/*`, `/api/me`, `/api/users` | 登录、改密、用户管理 |
| 模型供应商 | `/api/model-providers`, `/api/provider-models` | LLM/Embedding 供应商与具体模型 |
| API Key | `/api/api-keys` | 外部系统接入凭证 |
| 应用 | `/api/apps` | 三类应用:`chat` / `agent` / `workflow` |
| 会话 | `/api/conversations`, `/api/apps/:id/conversations` | 会话与消息 |
| 流式对话 | `/api/conversations/:id/chat/stream` | SSE 推送 |
| Agent 配置 | `/api/apps/:id/agent-config` | Function Calling 工具绑定 |
| MCP 工具 | `/api/mcp-tools` | 工具注册与启用 |
| 知识库 | `/api/datasets`, `/api/datasets/:id/documents` | 数据集与文档 |
| 检索调试 | `/api/datasets/:id/retrieval-test` | 命中调试 |
| Workflow | `/api/workflows`, `/api/workflows/:id/versions` | DSL 管理 |
| Workflow 执行 | `/api/workflows/:id/runs`, `/api/workflow-runs/:id/stream` | 同步/异步运行 |
| 会话日志 | `/api/messages`, `/api/conversations` | 跨应用日志检索 |
| 文件 | `/api/files` | 通用上传(Workflow 节点等) |
| 系统设置 | `/api/system/info`, `/api/system/metrics` | 仅 admin |

---

## 3. 通用约定

### 3.1 鉴权

| 头 | 适用 | 说明 |
|---|------|------|
| `Authorization: Bearer <jwt>` | 浏览器、调试 | 通过 `/api/auth/login` 获取,默认 24h 过期 |
| `X-Api-Key: hify_xxxxxxxx` | 外部系统调用 app | 仅可访问"被 key 授权的应用"接口 |

未鉴权或失效一律 `401 unauthorized`;有效但越权一律 `403 forbidden`。

### 3.2 分页

- **大表(messages / document_chunks / workflow_runs / llm_call_logs)**:keyset 分页,参数 `cursor` + `limit`(默认 50,上限 100),响应 `next_cursor` + `has_more`。
- **小配置表(apps / datasets / users / providers)**:`page` + `page_size`(默认 20,上限 100),响应 `total` + `page` + `page_size`。
- 排序必须包含 `id` 作为稳定 tiebreaker。

### 3.3 错误响应

```json
{
  "error": {
    "code": "dataset_not_found",
    "message": "dataset 12 not found",
    "request_id": "req_xxx",
    "field_errors": [{ "field": "name", "message": "required" }],
    "details": { "status": "indexed" }
  }
}
```

完整错误码表见 §15。

### 3.4 时间与字段

- 时间使用 RFC 3339 UTC,字段名后缀 `_at`(`created_at` / `updated_at` / `deleted_at`)。
- ID 默认 `uint64` 序列化为 JSON number;Workflow run / message 等高频对外 ID 改为 `string`(UUID v7)。
- 列表请求 query 参数允许 `q`(关键字)、`owner_id`、`status`、时间窗 `since` / `until`。

### 3.5 SSE 通用约定

- `Content-Type: text/event-stream`,关闭 Caddy buffering(`flush_interval -1`)。
- 事件结构:`event: <type>\ndata: <json>\n\n`。
- 客户端断开后,服务端必须在 `ctx.Done()` 后停止上游 LLM 调用。
- 错误一律 `event: error`,流前网络错误才返回 HTTP 4xx/5xx。

---

## 4. 健康检查

| Method | Path | 描述 | 鉴权 |
|--------|------|------|------|
| GET | `/api/health` | 进程存活 + DB/Redis ping | 无 |
| GET | `/api/ready` | 含 Parser 服务 + LLM Provider 探活 | 无 |

`/api/health` 响应示例见阶段 0 §3;`/api/ready` 额外返回 `parser`、`providers[]` 状态。

---

## 5. 鉴权与用户

### 5.1 登录登出

| Method | Path | 描述 |
|--------|------|------|
| POST | `/api/auth/login` | 用户名 + 密码,返回 JWT |
| POST | `/api/auth/logout` | 使 token 加入黑名单(Redis,直到过期) |
| POST | `/api/auth/refresh` | 刷新 JWT(可选,二期实现) |
| POST | `/api/auth/change-password` | 当前用户改密 |

### 5.2 当前用户

| Method | Path | 描述 |
|--------|------|------|
| GET | `/api/me` | 当前用户基本信息 + 权限 |
| PATCH | `/api/me` | 修改昵称等非敏感字段 |

### 5.3 用户管理(仅 admin)

| Method | Path | 描述 |
|--------|------|------|
| GET | `/api/users` | 列表,分页 |
| POST | `/api/users` | 创建用户(指定角色) |
| PATCH | `/api/users/:id` | 修改角色、启停 |
| POST | `/api/users/:id/reset-password` | 重置密码(返回临时密码或邮件,MVP 直接返回) |
| DELETE | `/api/users/:id` | 软删 |

请求 / 响应字段(节选):

```json
{
  "username": "alice",
  "password": "Secret123!",
  "role": "user"     // admin | user
}
```

错误码:`validation_failed`、`username_conflict`、`user_not_found`、`forbidden`、`weak_password`。

---

## 6. 模型供应商与具体模型

> 阶段 0 已涵盖 `model_providers` CRUD。MVP 扩展 `provider_models` 子资源,支持"一个 provider 下挂多个 LLM / Embedding 模型",并新增连通性测试。

### 6.1 供应商

| Method | Path | 描述 |
|--------|------|------|
| GET | `/api/model-providers` | 列表 |
| POST | `/api/model-providers` | 创建(admin) |
| GET | `/api/model-providers/:id` | 详情(不回显 api_key) |
| PATCH | `/api/model-providers/:id` | 更新 base_url / api_key / enabled |
| DELETE | `/api/model-providers/:id` | 删除(若被 app/dataset 引用则 409) |
| POST | `/api/model-providers/:id/test` | 连通性测试,返回延迟与可用模型列表 |

### 6.2 具体模型

| Method | Path | 描述 |
|--------|------|------|
| GET | `/api/model-providers/:id/models` | 该 provider 下的模型 |
| POST | `/api/model-providers/:id/models` | 新增可用模型条目 |
| PATCH | `/api/provider-models/:id` | 修改启用状态、计费倍率 |
| DELETE | `/api/provider-models/:id` | 删除 |

字段示例:

```json
{
  "id": 7,
  "provider_id": 1,
  "name": "gpt-4o-mini",
  "kind": "llm",          // llm | embedding
  "context_window": 128000,
  "embedding_dim": null,
  "enabled": true
}
```

---

## 7. API Key

| Method | Path | 描述 |
|--------|------|------|
| GET | `/api/api-keys` | 当前用户的 keys(admin 看全部) |
| POST | `/api/api-keys` | 创建,**仅这一次回显明文 key** |
| PATCH | `/api/api-keys/:id` | 改名、启停 |
| DELETE | `/api/api-keys/:id` | 撤销 |

请求体:

```json
{
  "name": "外部 BI 接入",
  "scope": {                       // 二期使用,MVP 留字段
    "app_ids": [1, 5]
  },
  "expires_at": "2027-01-01T00:00:00Z"
}
```

错误码:`api_key_invalid`、`api_key_not_found`、`forbidden`。

---

## 8. 应用(Apps)

应用是 Hify 的一等公民,共三类:`chat` / `agent` / `workflow`。配置统一存 `apps.config` JSONB,handler 内按 `type` 分发到对应 service。

### 8.1 应用 CRUD

| Method | Path | 描述 |
|--------|------|------|
| GET | `/api/apps` | 列表(可按 type 过滤) |
| POST | `/api/apps` | 创建 |
| GET | `/api/apps/:id` | 详情(含完整 config) |
| PATCH | `/api/apps/:id` | 更新 name、system_prompt、config |
| DELETE | `/api/apps/:id` | 软删 |
| POST | `/api/apps/:id/publish` | 发布(供外部 API Key 使用) |
| POST | `/api/apps/:id/copy` | 克隆 |

创建请求示例(chat):

```json
{
  "name": "客服助手",
  "type": "chat",
  "description": "...",
  "provider_model_id": 3,
  "system_prompt": "你是客服...",
  "config": {
    "temperature": 0.3,
    "top_p": 1.0,
    "max_tokens": 1024,
    "dataset_ids": [1, 2],
    "retrieval": { "top_k": 4, "min_score": 0.3 }
  }
}
```

创建请求示例(agent):

```json
{
  "name": "数据分析师",
  "type": "agent",
  "provider_model_id": 3,
  "system_prompt": "你是分析师...",
  "config": {
    "max_iterations": 6,
    "tool_ids": [11, 12, 13],
    "dataset_ids": []
  }
}
```

创建请求示例(workflow):

```json
{
  "name": "周报生成",
  "type": "workflow",
  "config": { "workflow_id": 9 }
}
```

### 8.2 Agent 配置子资源

| Method | Path | 描述 |
|--------|------|------|
| GET | `/api/apps/:id/agent-config` | 查看 agent 配置 |
| PUT | `/api/apps/:id/agent-config` | 整体替换 |
| GET | `/api/apps/:id/tools` | 已绑定的工具列表 |
| PUT | `/api/apps/:id/tools` | 整体设置工具绑定(数组) |

### 8.3 调试预览

| Method | Path | 描述 |
|--------|------|------|
| POST | `/api/apps/:id/preview/stream` | SSE,Prompt 编辑器使用,不写入会话日志 |

请求体:

```json
{
  "messages": [{ "role": "user", "content": "测试" }],
  "system_prompt_override": "可选,覆盖应用配置",
  "config_override": { "temperature": 0.7 },
  "dataset_ids": [1]
}
```

---

## 9. 会话与消息

### 9.1 会话

| Method | Path | 描述 |
|--------|------|------|
| GET | `/api/conversations` | 当前用户会话(可按 app_id 过滤) |
| POST | `/api/apps/:id/conversations` | 在某 app 下新建会话 |
| GET | `/api/conversations/:id` | 详情 |
| PATCH | `/api/conversations/:id` | 改 title、置顶 |
| DELETE | `/api/conversations/:id` | 软删 |

### 9.2 消息

| Method | Path | 描述 |
|--------|------|------|
| GET | `/api/conversations/:id/messages` | 历史消息(keyset 分页) |
| POST | `/api/conversations/:id/chat/stream` | **SSE 发送消息(核心接口)** |
| POST | `/api/conversations/:id/regenerate/stream` | 重新生成最后一条 assistant 消息 |
| POST | `/api/conversations/:id/stop` | 主动停止当前推理(取消 ctx) |
| POST | `/api/messages/:id/feedback` | 二期占位:点赞 / 点踩 / 备注 |

### 9.3 SSE 事件类型(chat / agent)

| event | 触发 | data 示例 |
|-------|------|-----------|
| `message` | LLM 文本增量 | `{"delta":"你好","message_id":"01J..."}` |
| `retrieval` | RAG 命中片段(仅一次) | `{"chunks":[{"id":33,"content":"...","score":0.81}]}` |
| `tool_call` | Agent 决定调用工具 | `{"tool":"http_fetch","args":{...}}` |
| `tool_result` | 工具返回 | `{"tool":"http_fetch","output":{...}}` |
| `usage` | 阶段 token 用量 | `{"prompt":50,"completion":120}` |
| `done` | 流正常结束 | `{"message_id":"...","tokens":{...},"finish_reason":"stop"}` |
| `error` | 流内错误 | `{"code":"llm_timeout","message":"..."}` |

请求体(对 agent app 也兼容):

```json
{
  "content": "请总结这份文档",
  "files": ["file_xxx"],          // 附件,可选
  "dataset_ids_override": null,
  "client_message_id": "mid_xxx"  // 可选幂等
}
```

### 9.4 跨应用日志检索(admin)

| Method | Path | 描述 |
|--------|------|------|
| GET | `/api/messages` | 跨用户/应用日志,带过滤 |

Query:`app_id` / `user_id` / `since` / `until` / `min_tokens` / `has_error` / `cursor` / `limit`。

---

## 10. 知识库(Datasets)

### 10.1 数据集

| Method | Path | 描述 |
|--------|------|------|
| GET | `/api/datasets` | 列表 |
| POST | `/api/datasets` | 创建(绑定 embedding 模型,**创建后不可改**) |
| GET | `/api/datasets/:id` | 详情 + 统计(documents / chunks / size) |
| PATCH | `/api/datasets/:id` | 改名、描述(**禁止改 embedding 模型/维度**) |
| DELETE | `/api/datasets/:id` | 删除 + 级联清理 chunks |

### 10.2 文档

| Method | Path | 描述 |
|--------|------|------|
| GET | `/api/datasets/:id/documents` | 文档列表 |
| POST | `/api/datasets/:id/documents` | 上传(`multipart/form-data`,MVP 支持 `.md/.txt/.pdf/.docx`) |
| GET | `/api/datasets/:id/documents/:doc_id` | 详情 + 处理状态 |
| POST | `/api/datasets/:id/documents/:doc_id/reindex` | 重新切片 + embedding |
| DELETE | `/api/datasets/:id/documents/:doc_id` | 删除 |

文档状态机:`pending → parsing → chunking → embedding → indexed`,或 `failed`(带 `error_message`)。

### 10.3 Chunk

| Method | Path | 描述 |
|--------|------|------|
| GET | `/api/datasets/:id/documents/:doc_id/chunks` | 查看切片结果(分页) |
| PATCH | `/api/document-chunks/:id` | 编辑单个 chunk 内容(触发该 chunk 重新 embedding) |

### 10.4 检索调试

| Method | Path | 描述 |
|--------|------|------|
| POST | `/api/datasets/:id/retrieval-test` | 输入 query,返回命中 chunks + score |

请求:`{ "query": "...", "top_k": 5 }`,响应:`{ "items": [{ "id", "content", "score", "document_id" }] }`。

---

## 11. MCP 工具(Function Calling)

> Agent 只走 Function Calling。工具来源:内置 HTTP/代码节点工具、MCP server 注册。

| Method | Path | 描述 |
|--------|------|------|
| GET | `/api/mcp-tools` | 列表(系统全局) |
| POST | `/api/mcp-tools` | 注册新工具(admin) |
| GET | `/api/mcp-tools/:id` | 详情(含 JSON Schema) |
| PATCH | `/api/mcp-tools/:id` | 改启停、改配置 |
| DELETE | `/api/mcp-tools/:id` | 删除 |
| POST | `/api/mcp-tools/:id/invoke` | 调试调用,返回原始输出 |

字段:

```json
{
  "name": "http_fetch",
  "description": "HTTP GET/POST 调用",
  "kind": "builtin",           // builtin | mcp | openapi
  "schema": { "type": "object", "properties": { /* JSON Schema */ } },
  "auth_config": { "type": "bearer", "token_ref": "secret://..." }
}
```

---

## 12. Workflow

> MVP 支持 7 个节点:`start` / `end` / `llm` / `retrieval` / `http` / `if_else` / `code` / `variable_assigner`。代码执行节点仅 admin 可创建(见红线 8)。

### 12.1 Workflow 定义

| Method | Path | 描述 |
|--------|------|------|
| GET | `/api/workflows` | 列表(按 app/owner 过滤) |
| POST | `/api/workflows` | 新建,关联到某个 app |
| GET | `/api/workflows/:id` | 详情(返回 latest version DSL) |
| PATCH | `/api/workflows/:id` | 元数据更新(name/description) |
| DELETE | `/api/workflows/:id` | 删除 |

### 12.2 DSL 版本

| Method | Path | 描述 |
|--------|------|------|
| GET | `/api/workflows/:id/versions` | 版本列表 |
| POST | `/api/workflows/:id/versions` | 提交新版本(草稿) |
| POST | `/api/workflows/:id/versions/:version/publish` | 发布(置为 active) |
| GET | `/api/workflows/:id/versions/:version` | 某版本 DSL |

DSL JSON 概要:

```json
{
  "nodes": [
    { "id": "start", "type": "start", "data": { "inputs": [{"name":"question","type":"string"}] } },
    { "id": "n1",    "type": "llm",   "data": { "provider_model_id": 3, "prompt": "...", "temperature": 0.3 } },
    { "id": "end",   "type": "end",   "data": { "outputs": { "answer": "{{ n1.text }}" } } }
  ],
  "edges": [
    { "id": "e1", "source": "start", "target": "n1" },
    { "id": "e2", "source": "n1",    "target": "end" }
  ]
}
```

### 12.3 运行

| Method | Path | 描述 |
|--------|------|------|
| POST | `/api/workflows/:id/runs` | 同步运行(短任务,响应直接返回 outputs) |
| POST | `/api/workflows/:id/runs/stream` | SSE 流式运行(逐节点推送 step 事件) |
| GET | `/api/workflow-runs` | 运行列表(按 workflow_id/status 过滤) |
| GET | `/api/workflow-runs/:run_id` | 单次运行详情(含每个节点 in/out) |
| GET | `/api/workflow-runs/:run_id/steps` | 节点级日志 |
| POST | `/api/workflow-runs/:run_id/cancel` | 取消运行 |

#### SSE 事件(workflow)

| event | data |
|-------|------|
| `run_started` | `{"run_id":"...","workflow_id":1}` |
| `step_started` | `{"node_id":"n1","node_type":"llm"}` |
| `step_output` | `{"node_id":"n1","output":{...}}` |
| `step_failed` | `{"node_id":"n1","error":{"code":"http_node_failed"}}` |
| `run_finished` | `{"status":"succeeded","outputs":{...}}` |
| `error` | `{"code":"workflow_run_failed","message":"..."}` |

错误码:`workflow_not_found`、`workflow_run_failed`、`workflow_version_locked`、`code_node_forbidden`。

---

## 13. 文件上传(通用)

| Method | Path | 描述 |
|--------|------|------|
| POST | `/api/files` | 通用上传,返回 `file_id`,用于消息附件 / workflow 入参 |
| GET | `/api/files/:id` | 元数据 |
| GET | `/api/files/:id/download` | 下载(校验权限) |
| DELETE | `/api/files/:id` | 删除(仅 owner / admin) |

约束:单文件 ≤ 50 MB,后端记录 MIME / SHA256。

---

## 14. 系统设置(仅 admin)

| Method | Path | 描述 |
|--------|------|------|
| GET | `/api/system/info` | 版本、构建时间、git sha |
| GET | `/api/system/metrics` | 基础指标(QPS、错误率、LLM 调用) |
| GET | `/api/system/tasks` | asynq 任务队列概览(代理) |

---

## 15. 错误码汇总(MVP)

| code | HTTP | 触发 |
|------|------|------|
| `validation_failed` | 400 | 参数校验失败 |
| `unsupported_file_type` | 400 | 文件类型不允许 |
| `payload_too_large` | 413 | 文件超 50MB |
| `weak_password` | 422 | 密码强度不足 |
| `invalid_credentials` | 401 | 登录失败 |
| `unauthorized` | 401 | 未鉴权 / token 失效 |
| `api_key_invalid` | 401 | API Key 无效或停用 |
| `forbidden` | 403 | 权限不足 |
| `code_node_forbidden` | 403 | 非 admin 创建/编辑代码节点 |
| `not_found` | 404 | 通用资源 404 |
| `user_not_found` | 404 | |
| `provider_not_found` | 404 | |
| `app_not_found` | 404 | |
| `conversation_not_found` | 404 | |
| `dataset_not_found` | 404 | |
| `document_not_found` | 404 | |
| `workflow_not_found` | 404 | |
| `workflow_run_not_found` | 404 | |
| `tool_not_found` | 404 | |
| `api_key_not_found` | 404 | |
| `conflict` | 409 | 唯一约束 / 状态冲突 |
| `username_conflict` | 409 | 用户名重复 |
| `dataset_in_use` | 409 | 删数据集时被 app 引用 |
| `provider_in_use` | 409 | 删 provider 时被引用 |
| `embedding_model_locked` | 422 | 试图修改 dataset embedding 模型 |
| `rate_limited` | 429 | 限流 |
| `internal_error` | 500 | 未预期 |
| `llm_timeout` | 503 | LLM 超时(SSE error 事件也用此 code) |
| `llm_rate_limited` | 503 | LLM 上游限流 |
| `provider_unavailable` | 503 | LLM provider 故障 |
| `embedding_unavailable` | 503 | embedding 失败 |
| `parser_unavailable` | 503 | 文档解析服务故障 |
| `workflow_run_failed` | 500/503 | Workflow 运行整体失败(同时通过 SSE error 推送) |

---

## 16. 前端页面 → 接口映射(MVP)

| 页面 | 主要接口 |
|------|----------|
| 登录 | `POST /api/auth/login` |
| 顶栏 / 路由守卫 | `GET /api/me` |
| 用户管理(admin) | `GET/POST/PATCH/DELETE /api/users`、`POST /api/users/:id/reset-password` |
| 模型配置 | `GET/POST/PATCH/DELETE /api/model-providers`、`POST /api/model-providers/:id/test`、`/api/provider-models` |
| 应用列表 | `GET /api/apps?type=...` |
| 应用编辑(chat/agent) | `GET/PATCH /api/apps/:id`、`PUT /api/apps/:id/agent-config`、`PUT /api/apps/:id/tools` |
| Prompt 调试 | `POST /api/apps/:id/preview/stream` |
| 聊天页 | `POST /api/apps/:id/conversations`、`POST /api/conversations/:id/chat/stream`、`GET /api/conversations/:id/messages` |
| 知识库列表 | `GET/POST/DELETE /api/datasets` |
| 知识库详情 | `/api/datasets/:id/documents/*`、`POST /api/datasets/:id/retrieval-test` |
| 工具列表(admin) | `/api/mcp-tools/*` |
| Workflow 列表 | `GET /api/workflows` |
| Workflow 画布 | `/api/workflows/:id/versions/*`、`POST /api/workflows/:id/runs/stream` |
| 运行历史 | `GET /api/workflow-runs`、`GET /api/workflow-runs/:run_id` |
| 会话日志(admin) | `GET /api/messages` |
| API Key 管理 | `/api/api-keys/*` |
| 系统信息 | `/api/system/*` |

---

## 17. 与阶段 0 的兼容性

- 阶段 0 已实现的 14 个端点全部保留,字段只增不减;`apps` 增加 `config` JSONB,旧字段 `system_prompt` 移入 `config.system_prompt`,但响应同时回填顶层兼容字段直到 MVP 末。
- `messages` 列表响应新增 `error_code` / `latency_ms` / `cost` 字段,旧字段不变。
- SSE 事件新增 `retrieval` / `tool_call` / `usage` 类型,旧客户端忽略未知 event 即可。

---

## 18. 待办与二期占位

- WebSocket 双向通道(实时协作画布)。
- Webhook 出站(workflow 完成回调)。
- OpenAPI 工具自动导入。
- 多模型并排对比 / Prompt 版本管理。
- 用户反馈(👍/👎)与标注后台。

机读 Swagger:[openapi.yaml](./openapi.yaml)。
