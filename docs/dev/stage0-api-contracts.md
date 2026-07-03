# 阶段 0 API 契约清单

> 本文是 Hify 阶段 0 必须实现的 REST/SSE 接口清单。  
> 阶段 0 目标：登录、聊天、Markdown/TXT 知识库 + RAG 问答闭环。  
> 上位约束：`.claude/api-standard.md`、`.claude/error-code-standard.md`、`.claude/logging-standard.md`、`docs/dev/database-design-spec.md`。

## 1. 通用约定

- 所有 API 挂在 `/api`，资源使用复数 kebab-case。
- 请求/响应 JSON 字段使用 `snake_case`，时间使用 RFC 3339（如 `2026-06-23T16:00:00Z`）。
- 鉴权：除 `POST /api/auth/login` 与 `GET /api/health` 外，所有接口需要 `Authorization: Bearer <jwt>`。
- 错误响应统一 envelope：

  ```json
  {
    "error": {
      "code": "validation_failed",
      "message": "invalid request",
      "request_id": "req_xxx"
    }
  }
  ```

- 成功响应：直接返回业务对象 JSON（无统一 `data` 包装）。列表返回 `{ "items": [...], "next_cursor": "...", "has_more": bool }`。
- 跨域：浏览器使用同源 + Vite proxy；后端兜底 `CORS_ALLOWED_ORIGINS`。
- 错误码命名：`snake_case`，遵循 `.claude/error-code-standard.md`。

## 2. 资源命名对照表

| 资源 | 路径 |
|------|------|
| 鉴权 | `/api/auth/*` |
| 当前用户 | `/api/me` |
| 模型供应商 | `/api/model-providers/*` |
| 应用 | `/api/apps/*` |
| 会话 | `/api/conversations/*` |
| 消息 | 嵌套在 conversation 内 |
| 知识库 | `/api/datasets/*` |
| 文档 | `/api/datasets/:id/documents/*` |
| 健康检查 | `/api/health` |

## 3. 健康检查

### `GET /api/health`

- 用户：所有人（前端 Hello 页、运维探活）
- 鉴权：无
- 响应 200：

  ```json
  {
    "service": "hify-api",
    "status": "ok",
    "db": "ok",
    "redis": "ok"
  }
  ```

- 错误码：无（500 仅在 panic 时由 recover 中间件输出 `internal_error`）

## 4. 鉴权 & 用户

### `POST /api/auth/login`

- 用户：登录页
- 鉴权：无
- 请求：

  ```json
  { "username": "admin", "password": "secret" }
  ```

- 响应 200：

  ```json
  {
    "access_token": "eyJhbGc...",
    "token_type": "Bearer",
    "expires_in": 86400,
    "user": {
      "id": 1,
      "username": "admin",
      "role": "admin",
      "created_at": "..."
    }
  }
  ```

- 错误：
  - 400 `validation_failed`：字段缺失/格式错误
  - 401 `invalid_credentials`：用户名或密码错误
  - 500 `internal_error`

### `GET /api/me`

- 用户：所有登录后页面（路由守卫、当前用户 store）
- 鉴权：JWT
- 响应 200：

  ```json
  {
    "id": 1,
    "username": "admin",
    "role": "admin",
    "created_at": "..."
  }
  ```

- 错误：401 `unauthorized`、500 `internal_error`
- 必须不返回 `password_hash`、`role` 之外的敏感字段。

## 5. 模型供应商配置

> 阶段 0 仅 admin 可访问，普通用户拒绝 403。
> Key 写入后**不回显**，列表与详情仅返回 `api_key_hint`（如 `sk-***1234`）。
>
> 数据模型采用父子两张表：
> - `model_providers`：账号 + 加密 API Key + 可靠性配置（一个账号 = 一组凭证）。
> - `provider_models`：该账号下挂载的具体 model，区分 `capability=llm` / `capability=embedding`；dataset / app 引用 `provider_models.id`。
>
> 选型依据：CLAUDE.md §3.5（dataset embedding_model 不可变）+ database-design-spec.md §2.2 拆表方向。

### 5.1 资源命名

| 资源 | 路径 |
|------|------|
| 供应商账号 | `/api/model-providers/*` |
| 供应商挂载的模型 | `/api/model-providers/:id/models/*` |
| 连通性测试 | `POST /api/model-providers/:id/test` |

### 5.2 `GET /api/model-providers`

- 用户：管理后台 → 模型配置页
- 鉴权：JWT + admin
- 响应 200：

  ```json
  {
    "items": [
      {
        "id": 1,
        "name": "openai-prod",
        "type": "openai_compat",
        "base_url": "https://api.openai.com/v1",
        "api_key_hint": "sk-***1234",
        "enabled": true,
        "model_count": 3,
        "created_at": "..."
      }
    ]
  }
  ```

- 字段约束：
  - `type` 取值：`openai_compat` / `anthropic` / `gemini`
  - 响应**永远不含** `api_key` / `api_key_ciphertext`
- 错误：401 `unauthorized`、403 `forbidden`、500

### 5.3 `POST /api/model-providers`

- 用户：模型配置页 → 新建（仅 admin）
- 请求：

  ```json
  {
    "name": "openai-prod",
    "type": "openai_compat",
    "base_url": "https://api.openai.com/v1",
    "api_key": "sk-actual-key-here"
  }
  ```

- 字段约束：
  - `name` 全局唯一（软删除后仍占用），3-64 字符
  - `type` 必填，枚举值校验
  - `base_url` 必填；`type=gemini` 时允许填官方默认值
  - `api_key` 必填，长度 >= 8；落库时 AES-GCM 加密，**hint** 取末 4 位
- 响应 201：同 GET item，**不含 `api_key`**。
- 错误：400 `validation_failed`、401、403、409 `conflict`（name 重复）、500

### 5.4 `GET /api/model-providers/:id`

- 响应 200：单条 provider + 嵌套该 provider 下全部 models（不含 api_key）。

  ```json
  {
    "id": 1,
    "name": "openai-prod",
    "type": "openai_compat",
    "base_url": "https://api.openai.com/v1",
    "api_key_hint": "sk-***1234",
    "enabled": true,
    "created_at": "...",
    "models": [
      {
        "id": 11,
        "model_name": "gpt-4o-mini",
        "capability": "llm",
        "enabled": true,
        "is_default": true,
        "context_window": 128000
      },
      {
        "id": 12,
        "model_name": "text-embedding-3-small",
        "capability": "embedding",
        "embedding_dim": 1536,
        "enabled": true,
        "is_default": true
      }
    ]
  }
  ```

- 错误：401、403、404 `provider_not_found`、500

### 5.5 `PATCH /api/model-providers/:id`

- 仅 admin。允许更新 `base_url` / `api_key` / `enabled`。
- `api_key` 字段：传则更新（重新加密 + 重写 hint），不传则保持。
- 不允许改 `type`（变更协议 = 删建）。
- 响应 200：同 GET item（5.4 形态可选择不包含 models 嵌套）。
- 错误：400、401、403、404、500

### 5.6 `DELETE /api/model-providers/:id`

- 仅 admin。软删除（`deleted_at = now()`）。
- 若该 provider 下任一 `provider_models` 仍被 `apps` / `datasets` 引用，返回 409。
- 响应 204；错误 401 / 403 / 404 / 409 `provider_in_use` / 500。

### 5.7 `POST /api/model-providers/:id/test`

- 用户：模型配置页 → 「测试连接」按钮（仅 admin）
- 行为：服务端走 `provider.Service.Get(ctx, name)` 拿装饰器栈 → 适配器 `Ping(ctx)`：
  - `openai_compat` → `GET /v1/models`
  - `anthropic` → 1 token chat 兜底
  - `gemini` → `GET /v1beta/models`
- 响应 200：

  ```json
  { "ok": true, "latency_ms": 412 }
  ```

- 失败时返回稳定错误码（响应仍 200，含 `ok: false` + `error`），便于前端区分：

  ```json
  {
    "ok": false,
    "error": { "code": "provider_unauthorized", "message": "API key rejected" }
  }
  ```

- 错误码：
  - `provider_unauthorized`：401/403 from upstream
  - `provider_unavailable`：5xx / connection failed
  - `llm_timeout`：超过 ping 阈值（默认 10s）
- 错误：401（本平台）、403、404、500

### 5.8 `GET /api/model-providers/:id/models`

- 列表该 provider 下的全部 models。响应同 5.4 中 `models` 数组。
- 错误：401、403、404、500

### 5.9 `POST /api/model-providers/:id/models`

- 在指定 provider 下新增 model（仅 admin）。
- 请求：

  ```json
  {
    "model_name": "gpt-4o-mini",
    "capability": "llm",
    "context_window": 128000,
    "is_default": true
  }
  ```

  或：

  ```json
  {
    "model_name": "text-embedding-3-small",
    "capability": "embedding",
    "embedding_dim": 1536,
    "is_default": true
  }
  ```

- 字段约束：
  - `capability` 必填，`llm` / `embedding`
  - `capability=embedding` 时 `embedding_dim` 必填且 >0
  - `is_default=true` 会把同 capability 下其它 model 的 default 自动改为 false（同事务）
- 响应 201：单条 model item。
- 错误：400、401、403、404 `provider_not_found`、409（同 provider + model_name + capability 已存在）、500

### 5.10 `PATCH /api/model-providers/:id/models/:model_id`

- 允许更新 `enabled` / `is_default` / `context_window`。
- **`model_name` / `capability` / `embedding_dim` 不可变**（变更 = 删建，避免 dataset 引用语义漂移）。
- 响应 200：单条 model item。
- 错误：400、401、403、404 `model_not_found`、500

### 5.11 `DELETE /api/model-providers/:id/models/:model_id`

- 若该 model 被 `apps` / `datasets` 引用，返回 409 `model_in_use`。
- 响应 204；错误 401 / 403 / 404 / 409 / 500。

## 6. 聊天

### `POST /api/apps`（最小化创建 chat app）

- 用户：聊天页前置（阶段 0 简化：admin 创建一个默认 chat app；后续 MVP 改为完整 CRUD）
- 请求：

  ```json
  {
    "name": "默认助手",
    "type": "chat",
    "provider_model_id": 1,
    "system_prompt": "你是一个有用的助手"
  }
  ```

- 响应 201：

  ```json
  {
    "id": 1,
    "name": "默认助手",
    "type": "chat",
    "provider_model_id": 1,
    "system_prompt": "...",
    "created_at": "..."
  }
  ```

- 错误：400、401、403、404 `provider_not_found`、500

### `GET /api/apps`

- 用户：聊天页应用列表
- 响应 200：`{ "items": [...] }`
- 错误：401、500

### `POST /api/apps/:id/conversations`

- 创建会话。
- 响应 201：

  ```json
  { "id": 1, "app_id": 1, "title": null, "created_at": "..." }
  ```

- 错误：401、404 `app_not_found`、500

### `GET /api/conversations/:id/messages`

- 用户：聊天页历史消息列表
- 查询参数：`limit` (默认 50, 上限 100)、`cursor`（keyset 分页）
- 响应 200：

  ```json
  {
    "items": [
      {
        "id": 1,
        "role": "user",
        "content": "...",
        "tokens": 12,
        "created_at": "..."
      }
    ],
    "next_cursor": "...",
    "has_more": false
  }
  ```

- 错误：401、404 `conversation_not_found`、500

### `POST /api/conversations/:id/chat/stream` (SSE)

- 用户：聊天页发送消息
- 鉴权：JWT
- 请求 body：

  ```json
  {
    "content": "请介绍 Hify",
    "dataset_ids": [1, 2]
  }
  ```

  `dataset_ids` 可空；非空时走 RAG 拼 prompt。
- 响应：SSE，`text/event-stream`；事件类型：
  - `event: message`（增量 chunk）
    
    ```text
    data: {"delta": "请", "message_id": 23}
    ```
    
  - `event: done`
    
    ```text
    data: {"message_id": 23, "tokens": {"prompt": 50, "completion": 120}}
    ```
    
  - `event: error`
    
    ```text
    data: {"code": "llm_timeout", "message": "..."}
    ```
- 错误状态码（流前 HTTP 状态）：400/401/404/503；流内错误通过 `event: error` 输出。
- Caddy 反代必须保留 `flush_interval -1`。

## 7. 知识库 & 文件上传

### `GET /api/datasets`

- 用户：知识库页
- 响应：`{ "items": [...] }`
- 字段：

  ```json
  {
    "id": 1,
    "name": "产品手册",
    "description": "...",
    "embedding_model_id": 7,
    "embedding_model": "text-embedding-3-small",
    "embedding_dim": 1536,
    "document_count": 3,
    "owner_id": 1,
    "created_at": "..."
  }
  ```

  > `embedding_model_id` 引用 `provider_models.id`(与 `apps.provider_model_id` 一致);
  > `embedding_model` 是 join 出来的 model_name(展示用);`embedding_dim` 由 service 从 model 取,前端不传。
  > 三者创建后不可修改(§3.5 硬约束)。

- 错误：401、500

### `POST /api/datasets`

- 用户：知识库页 → 新建
- 请求：

  ```json
  {
    "name": "产品手册",
    "description": "可选描述",
    "embedding_model_id": 7
  }
  ```

  `embedding_model_id` 引用 `provider_models.id`(须 `capability=embedding` 且 `enabled`);
  `embedding_dim` 由 service 从该 model 取,**前端不传**(防篡改 + 防 dim/model 不一致)。
  `embedding_model_id` 与 `embedding_dim` 创建后不可修改。
- 响应 201：同 GET item。
- 错误：400 `validation_failed`(含 model 非 embedding 能力)、401、404 `model_not_found`、500

### `GET /api/datasets/:id`

- 响应：dataset 详情 + 文档计数。
- 错误：401、404 `dataset_not_found`、500

### `DELETE /api/datasets/:id`

- 仅 owner 或 admin。响应 204。
- 错误：401、403、404、500

### `GET /api/datasets/:id/documents`

- 列表。响应 `{ "items": [...] }`。
- 字段：

  ```json
  {
    "id": 11,
    "filename": "intro.md",
    "size_bytes": 1234,
    "status": "indexed",
    "chunk_count": 5,
    "error_msg": "",
    "created_at": "..."
  }
  ```

  `status` ∈ `pending` / `indexing` / `indexed` / `failed`;`error_msg` 仅 `failed` 时非空。
  不含 `storage_path`(不暴露给用户)。

- 错误：401、404、500

### `POST /api/datasets/:id/documents`

- 用户：知识库详情页 → 上传
- 鉴权：JWT
- Content-Type：`multipart/form-data`，字段 `file`（仅允许 `.md` / `.txt`），最大 50 MB
- 响应 201：

  ```json
  {
    "id": 11,
    "filename": "intro.md",
    "size_bytes": 1234,
    "status": "indexed",
    "chunk_count": 5,
    "created_at": "..."
  }
  ```

  阶段 0 同步解析（小文档）：同步完成分段 + embedding + 入库,响应即终态 `indexed`;
  失败为 `failed`(`error_msg` 含原因,HTTP 仍 201,前端据 status 提示重试)。
  embedding provider 不可用(model disabled / provider 故障)等**预处理**失败仍走 HTTP 错误码。
- 错误：400 `validation_failed` / `unsupported_file_type`、401、404 `dataset_not_found`、413 `payload_too_large`、503 `embedding_unavailable`、500

### `DELETE /api/datasets/:id/documents/:doc_id`

- 仅 owner / admin。响应 204；同时删除关联 chunks。
- 错误：401、403、404、500

## 8. 前端页面 → 接口映射

| 页面 | 接口 |
|------|------|
| Hello / 健康检查 | `GET /api/health` |
| 登录页 | `POST /api/auth/login` |
| 路由守卫 / 顶栏用户 | `GET /api/me` |
| 模型配置页（admin） | `GET/POST/PATCH/DELETE /api/model-providers` + `/api/model-providers/:id/models/*` + `POST /api/model-providers/:id/test` |
| 聊天页（应用列表） | `GET /api/apps`（+ admin 端 `POST /api/apps`） |
| 聊天页（发送消息） | `POST /api/apps/:id/conversations`、`POST /api/conversations/:id/chat/stream` |
| 聊天页（历史消息） | `GET /api/conversations/:id/messages` |
| 知识库列表 | `GET/POST/DELETE /api/datasets` |
| 知识库详情 | `GET /api/datasets/:id`、`GET/POST/DELETE /api/datasets/:id/documents` |

## 9. 错误码汇总（阶段 0）

| code | HTTP | 触发场景 |
|------|------|----------|
| `validation_failed` | 400 | DTO binding 或 业务参数校验失败 |
| `unsupported_file_type` | 400 | 上传非 md/txt |
| `payload_too_large` | 413 | 超过 50 MB |
| `invalid_credentials` | 401 | 登录用户名/密码错误 |
| `unauthorized` | 401 | 缺失/失效 JWT |
| `forbidden` | 403 | 角色不足 |
| `not_found` | 404 | 通用资源缺失（细分见下） |
| `provider_not_found` | 404 | provider id 不存在 |
| `app_not_found` | 404 | app id 不存在 |
| `conversation_not_found` | 404 | conversation id 不存在 |
| `dataset_not_found` | 404 | dataset id 不存在 |
| `document_not_found` | 404 | document id 不存在 |
| `conflict` | 409 | 唯一约束冲突 |
| `provider_in_use` | 409 | 删除 provider 时仍被 apps/datasets 引用 |
| `model_in_use` | 409 | 删除 provider_model 时仍被引用 |
| `model_not_found` | 404 | provider_model id 不存在 |
| `provider_unauthorized` | 200(test 内含) | 上游 API key 被拒（test 接口专用） |
| `llm_timeout` | 503 | LLM 调用超时（SSE error 事件） |
| `llm_rate_limited` | 503 | LLM 限流 |
| `provider_unavailable` | 503 | LLM provider 故障 |
| `embedding_unavailable` | 503 | embedding 调用失败 |
| `internal_error` | 500 | 未预期错误 |

## 10. 后续扩展指引

阶段 0 不实现的：API Key 鉴权、Agent / Workflow API、parser PDF/Word、异步任务、Webhook、模型 connectivity test。这些将在 MVP 阶段（TASKS.md §2）补充并新增独立契约文档。