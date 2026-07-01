# 前端 API 契约层(MVP 联调用)

> 本文是 Hify 前后端联调的**唯一契约源**:前端 `web/src/api/*.ts` 与后端 handler 必须双向对齐。
> 上位:`docs/dev/openapi.yaml`(v0.2.0-mvp,字段与 schema 的权威来源)、`docs/frontend-spec.md` §4、`.claude/api-standard.md`、`.claude/error-code-standard.md`。
> 本文只解决三件事:① 固化 TS 类型;② 固化 `api/*.ts` 函数签名;③ 抹平 openapi 与 stage0 的不一致(见 §2)。
>
> **前端字段一律 snake_case,与后端契约同名,不做双向 map**(frontend-spec §4.2)。

---

## 1. 总则

### 1.1 通用

- 所有 API 挂 `/api`,资源复数 kebab-case
- 请求/响应 JSON 字段 `snake_case`;时间 RFC 3339
- 鉴权:除 `POST /api/auth/login`、`GET /api/health` 外,需 `Authorization: Bearer <jwt>`
- 成功响应:直接返回业务对象(无 `data` 包装)
- 列表响应:两种分页形态(见 §1.3)
- 所有请求走 `web/src/api/client.ts`(注入 JWT、解析错误 envelope、401 自动登出);**页面禁止直接 `import axios`**

### 1.2 错误 envelope(已实现于 `api/errors.ts`)

```ts
interface ApiErrorResponse {
  error: {
    code: string            // snake_case,见 stage0-api-contracts.md §9
    message: string
    request_id?: string
    field_errors?: { field: string; message: string }[]
    details?: Record<string, unknown>
  }
}
```

业务代码统一 `instanceof ApiError` 拿 `code/status/requestId/fieldErrors`。401 由 client 统一处理,业务不重复处理。

### 1.3 分页(双形态,与 openapi 对齐)

```ts
// 管理列表:user / app / dataset / document / workflow / mcp_tool / api_key / user
interface PageResp<T> {
  items: T[]
  total: number
  page: number
  page_size: number
}
// 请求 query:?page=1&page_size=20

// 时序大表:conversation / message / document_chunk / workflow_run
interface KeysetResp<T> {
  items: T[]
  next_cursor: string | null
  has_more: boolean
}
// 请求 query:?limit=50&cursor=<opaque>
```

> 决策(2026-07-01 review):管理列表用 page-based(表格分页器需要 total);时序大表用 keyset(深翻页性能 + database-design-spec 大表规范)。

### 1.4 SSE 事件

聊天 `/conversations/:id/chat/stream`、`/conversations/:id/regenerate/stream`、`/apps/:id/preview/stream`、`/workflows/:id/runs/stream` 统一事件协议:

| event | data | 说明 |
|---|---|---|
| `message` | `{ delta, message_id? }` chat;`{ delta }` preview;`{ node_id, status, outputs? }` workflow run | 增量 |
| `usage` | `{ prompt, completion }` | token 用量(workflow 无) |
| `tool_call` | `{ tool_id, name, args, result? }` | Agent 工具调用过程(agent app) |
| `retrieval` | `{ hits: RetrievalHit[] }` | RAG 命中(可选) |
| `done` | `{ message_id?, tokens? }` | 正常结束 |
| `error` | `{ code, message }` | 流内错误(状态码仍见 §stage0 §9) |

客户端用 `@microsoft/fetch-event-source`(支持 POST + header + 中断);断开时前端 abort,后端停止推送。封装在 `composables/useStreamChat.ts`。

---

## 2. 与 openapi.yaml 的增量(补齐字段,后端实现须对齐)

openapi v0.2.0-mvp 漏了若干前端 UI 必需字段,本契约补齐(后端实现须返回):

| schema | 补齐字段 | 类型 | 理由 |
|---|---|---|---|
| `ModelProvider` | `api_key_hint` | `string` | 安全:不回显 key,UI 展示 `sk-***1234` |
| `ModelProvider` | `model_count` | `number` | 列表展示该供应商下模型数 |
| `ProviderModel` | `is_default` | `boolean` | UI 切默认模型(同 capability 唯一) |
| `App` | `provider_model_name` | `string?` | 列表展示模型名(免再查 provider) |
| `Dataset`(列表) | `document_count` | `number` | 列表展示文档数 |

**字段命名统一(抹平 openapi↔stage0)**:

- provider 类型字段:**用 `kind`**(枚举 `openai-compatible` / `anthropic` / `gemini` / `ollama`),不再用 stage0 的 `type: openai_compat`
- provider_model 能力字段:**用 `kind`**(`llm` / `embedding`),不再用 stage0 的 `capability`
- `App.type` 保留(`chat` / `agent` / `workflow`),与 provider 的 `kind` 不冲突

---

## 3. auth & me(`api/auth.ts` 已实现 + 补全)

```ts
interface LoginReq { username: string; password: string }
interface User { id: number; username: string; role: 'admin'|'user'; disabled: boolean; created_at: string }
interface LoginResp { access_token: string; token_type: string; expires_in: number; user: User }
interface ChangePasswordReq { old_password: string; new_password: string }

login(req): Promise<LoginResp>                 // POST /auth/login
logout(): Promise<void>                         // POST /auth/logout
me(): Promise<User>                             // GET /me
updateMe(patch: { username?: string }): Promise<User>            // PATCH /me
changePassword(req: ChangePasswordReq): Promise<void>            // POST /auth/change-password
```

---

## 4. users(`api/users.ts`)

```ts
type Role = 'admin' | 'user'
interface User { id: number; username: string; role: Role; disabled: boolean; created_at: string }
interface CreateUserReq { username: string; password: string; role: Role }

listUsers(params: { page?: number; page_size?: number; q?: string }): Promise<PageResp<User>>   // GET /users  admin
createUser(req: CreateUserReq): Promise<User>                                                   // POST /users admin
updateUser(id: number, patch: { role?: Role; disabled?: boolean }): Promise<User>               // PATCH /users/:id  admin
deleteUser(id: number): Promise<void>                                                           // DELETE /users/:id  admin
resetPassword(id: number, req: { new_password: string }): Promise<void>                          // POST /users/:id/reset-password  admin
```

> openapi 路径表见 `reset-password` 为 `/api/users/{id}/reset-password`。

---

## 5. model-providers(`api/providers.ts`)

```ts
type ProviderKind = 'openai-compatible' | 'anthropic' | 'gemini' | 'ollama'
type ModelKind = 'llm' | 'embedding'

interface ModelProvider {
  id: number; name: string; kind: ProviderKind; base_url: string
  api_key_hint: string; enabled: boolean; model_count: number
  created_at: string
}
interface ProviderModel {
  id: number; provider_id: number; name: string; kind: ModelKind
  context_window?: number; embedding_dim?: number | null
  enabled: boolean; is_default: boolean
}
interface CreateProviderReq {
  name: string; kind: ProviderKind; base_url: string; api_key: string   // api_key 仅写
}
interface UpdateProviderReq { base_url?: string; api_key?: string; enabled?: boolean }
interface CreateProviderModelReq {
  name: string; kind: ModelKind; context_window?: number; embedding_dim?: number; is_default?: boolean
}
interface ProviderTestResult { ok: boolean; latency_ms?: number; error?: { code: string; message: string } }

listProviders(): Promise<PageResp<ModelProvider>>                              // GET /model-providers  admin
createProvider(req: CreateProviderReq): Promise<ModelProvider>                 // POST  admin
getProvider(id: number): Promise<ModelProvider & { models: ProviderModel[] }>  // GET /:id
updateProvider(id: number, patch: UpdateProviderReq): Promise<ModelProvider>   // PATCH  admin
deleteProvider(id: number): Promise<void>                                      // DELETE  admin(被引用 409)
testProvider(id: number): Promise<ProviderTestResult>                          // POST /:id/test  admin
listProviderModels(id: number): Promise<ProviderModel[]>                       // GET /:id/models
createProviderModel(id: number, req: CreateProviderModelReq): Promise<ProviderModel>   // POST
updateProviderModel(id: number, modelId: number, patch: Partial<Pick<ProviderModel,'enabled'|'is_default'|'context_window'>>): Promise<ProviderModel>  // PATCH
deleteProviderModel(id: number, modelId: number): Promise<void>                // DELETE(被引用 409 model_in_use)
```

> `name` / `kind` / `embedding_dim`(model)不可变,变更 = 删建。`is_default=true` 同 capability 互斥(后端事务)。

---

## 6. api-keys(`api/apiKeys.ts`)

```ts
interface ApiKey {
  id: number; name: string; prefix: string; enabled: boolean
  user_id: number; expires_at: string | null; created_at: string
}
interface CreateApiKeyReq { name: string; scope?: { app_ids?: number[] }; expires_at?: string }
interface CreateApiKeyResp extends ApiKey { secret: string }   // secret 仅创建时返回一次

listApiKeys(params?: { user_id?: number }): Promise<PageResp<ApiKey>>           // GET /api-keys
createApiKey(req: CreateApiKeyReq): Promise<CreateApiKeyResp>                   // POST
deleteApiKey(id: number): Promise<void>                                         // DELETE
```

---

## 7. apps + agent + tools + preview(`api/apps.ts`)

```ts
type AppType = 'chat' | 'agent' | 'workflow'
interface App {
  id: number; name: string; type: AppType; description: string
  owner_id: number; provider_model_id: number | null
  system_prompt: string                  // 兼容字段;主数据在 config
  config: Record<string, unknown>        // type 对应配置 JSONB
  published: boolean; created_at: string
  provider_model_name?: string           // 列表展示用(增量)
}
interface CreateAppReq { name: string; type: AppType; description?: string; provider_model_id?: number; system_prompt?: string; config?: Record<string, unknown> }
interface UpdateAppReq extends Partial<CreateAppReq> {}

interface AgentConfig {
  max_iterations: number; tool_ids: number[]; dataset_ids: number[]
  temperature?: number; top_p?: number
}
interface AppPreviewReq {
  messages: { role: 'user'|'assistant'|'system'; content: string }[]
  system_prompt_override?: string; config_override?: Record<string, unknown>; dataset_ids?: number[]
}

listApps(params?: { page?: number; page_size?: number; type?: AppType; q?: string }): Promise<PageResp<App>>   // GET /apps
createApp(req: CreateAppReq): Promise<App>                     // POST
getApp(id: number): Promise<App>                              // GET /:id
updateApp(id: number, patch: UpdateAppReq): Promise<App>      // PATCH
deleteApp(id: number): Promise<void>                          // DELETE
publishApp(id: number): Promise<App>                          // POST /:id/publish
copyApp(id: number, req: { name: string }): Promise<App>      // POST /:id/copy

getAgentConfig(id: number): Promise<AgentConfig>              // GET /:id/agent-config  (type=agent)
putAgentConfig(id: number, cfg: AgentConfig): Promise<AgentConfig>   // PUT
getAppTools(id: number): Promise<McpTool[]>                   // GET /:id/tools
putAppTools(id: number, req: { tool_ids: number[] }): Promise<void>  // PUT

previewStream(id: number, req: AppPreviewReq, opts: StreamHandlers): AbortController   // POST /:id/preview/stream  SSE
```

> `StreamHandlers` 定义见 §11。

---

## 8. conversations + messages + chat(`api/conversations.ts`)

```ts
interface Conversation {
  id: number; app_id: number; user_id: number; title: string | null; pinned: boolean
  message_count: number; last_message_at: string | null; created_at: string
}
interface Message {
  id: string; conversation_id: number; app_id: number; user_id: number
  role: 'user'|'assistant'|'system'|'tool'; content: string
  tokens?: { prompt: number; completion: number }
  latency_ms?: number; cost?: number; error_code?: string | null
  created_at: string
}
interface ChatStreamReq {
  content: string; files?: string[]; dataset_ids_override?: number[]; client_message_id?: string
}

listConversations(params: { app_id?: number; limit?: number; cursor?: string }): Promise<KeysetResp<Conversation>>   // GET /conversations
createConversation(appId: number, req?: { title?: string }): Promise<Conversation>     // POST /apps/:id/conversations
getConversation(id: number): Promise<Conversation>                                    // GET /conversations/:id
updateConversation(id: number, patch: { title?: string; pinned?: boolean }): Promise<Conversation>   // PATCH
deleteConversation(id: number): Promise<void>                                         // DELETE
listMessages(id: number, params: { limit?: number; cursor?: string }): Promise<KeysetResp<Message>>   // GET /conversations/:id/messages
chatStream(id: number, req: ChatStreamReq, opts: StreamHandlers): AbortController     // POST /conversations/:id/chat/stream  SSE
regenerateStream(id: number, opts: StreamHandlers): AbortController                   // POST /conversations/:id/regenerate/stream  SSE
stopConversation(id: number): Promise<void>                                           // POST /conversations/:id/stop
```

---

## 9. datasets + documents + chunks(`api/datasets.ts`)

```ts
interface Dataset {
  id: number; name: string; description: string
  embedding_model: string; embedding_dim: number    // 创建后不可改
  owner_id: number; created_at: string
  document_count?: number                            // 列表增量
}
interface DatasetDetail extends Dataset { document_count: number; chunk_count: number; size_bytes: number }
interface CreateDatasetReq { name: string; description?: string; embedding_model: string; embedding_dim: number }
interface Document {
  id: number; dataset_id: number; filename: string; mime_type: string; size_bytes: number
  status: 'pending'|'parsing'|'chunking'|'embedding'|'indexed'|'failed'
  chunk_count: number; error_message: string | null; created_at: string
}
interface DocumentChunk {
  id: number; document_id: number; dataset_id: number; content: string
  token_count: number; metadata: Record<string, unknown>; created_at: string
}
interface RetrievalHit { chunk_id: number; document_id: number; content: string; score: number }

listDatasets(params?: { page?: number; page_size?: number; q?: string }): Promise<PageResp<Dataset>>   // GET /datasets
createDataset(req: CreateDatasetReq): Promise<Dataset>          // POST
getDataset(id: number): Promise<DatasetDetail>                  // GET /:id
updateDataset(id: number, patch: { name?: string; description?: string }): Promise<Dataset>   // PATCH(embedding_* 不可改)
deleteDataset(id: number): Promise<void>                        // DELETE  owner/admin
listDocuments(id: number, params: { page?: number; page_size?: number }): Promise<PageResp<Document>>   // GET /:id/documents
uploadDocument(id: number, file: File): Promise<Document>       // POST /:id/documents  multipart (.md/.txt, ≤50MB)
getDocument(id: number, docId: number): Promise<Document>       // GET /:id/documents/:doc_id
deleteDocument(id: number, docId: number): Promise<void>        // DELETE
reindexDocument(id: number, docId: number): Promise<Document>   // POST /:id/documents/:doc_id/reindex
listChunks(id: number, docId: number, params: { limit?: number; cursor?: string }): Promise<KeysetResp<DocumentChunk>>   // GET /:id/documents/:doc_id/chunks
updateChunk(chunkId: number, patch: { content?: string; metadata?: Record<string, unknown> }): Promise<DocumentChunk>     // PATCH /document-chunks/:id
retrievalTest(id: number, req: { query: string; top_k?: number }): Promise<{ hits: RetrievalHit[] }>   // POST /:id/retrieval-test
```

> 上传前端用 `FormData`,`client.post(url, form, { headers: {'Content-Type':'multipart/form-data'} })`。

---

## 10. mcp-tools(`api/mcpTools.ts`)

```ts
type ToolKind = 'builtin' | 'mcp' | 'openapi'
interface McpTool {
  id: number; name: string; description: string; kind: ToolKind; enabled: boolean
  schema: Record<string, unknown>     // JSON Schema(参数)
  auth_config?: Record<string, unknown>; created_at: string
}
interface CreateMcpToolReq { name: string; description?: string; kind: ToolKind; schema: Record<string, unknown>; auth_config?: Record<string, unknown> }

listMcpTools(params?: { page?: number; page_size?: number }): Promise<PageResp<McpTool>>    // GET /mcp-tools
createMcpTool(req: CreateMcpToolReq): Promise<McpTool>            // POST  admin
getMcpTool(id: number): Promise<McpTool>                          // GET /:id
updateMcpTool(id: number, patch: Partial<CreateMcpToolReq> & { enabled?: boolean }): Promise<McpTool>   // PATCH  admin
deleteMcpTool(id: number): Promise<void>                          // DELETE  admin
invokeMcpTool(id: number, req: { args: Record<string, unknown> }): Promise<{ result: unknown }>          // POST /:id/invoke  调试
```

---

## 11. workflows(`api/workflows.ts`)

```ts
type NodeType = 'start'|'end'|'llm'|'retrieval'|'http'|'if_else'|'code'|'variable_assigner'
interface WorkflowNode { id: string; type: NodeType; data: Record<string, unknown> }
interface WorkflowEdge { id: string; source: string; target: string; source_handle?: string; target_handle?: string }
interface WorkflowDSL { nodes: WorkflowNode[]; edges: WorkflowEdge[] }

interface Workflow {
  id: number; app_id: number; name: string; description: string
  latest_version: number; active_version: number | null; created_at: string
}
interface WorkflowDetail extends Workflow { dsl: WorkflowDSL }
interface CreateWorkflowReq { app_id: number; name: string; description?: string; dsl?: WorkflowDSL }
interface WorkflowVersion {
  workflow_id: number; version: number; status: 'draft'|'active'|'archived'
  dsl: WorkflowDSL; created_by: number; created_at: string
}
interface WorkflowRun {
  id: string; workflow_id: number; version: number
  status: 'running'|'succeeded'|'failed'|'canceled'
  inputs: Record<string, unknown>; outputs: Record<string, unknown> | null
  error?: { code: string; message: string } | null
  started_at: string; finished_at: string | null; duration_ms: number
}
interface WorkflowRunDetail extends WorkflowRun { steps: WorkflowRunStep[] }
interface WorkflowRunStep {
  run_id: string; node_id: string; node_type: NodeType
  status: 'pending'|'running'|'succeeded'|'failed'|'skipped'
  inputs: Record<string, unknown>; outputs: Record<string, unknown>
  error?: { code: string; message: string } | null
  started_at: string; finished_at: string | null
}
interface WorkflowRunReq { inputs: Record<string, unknown>; version?: number }

listWorkflows(params?: { page?: number; page_size?: number }): Promise<PageResp<Workflow>>   // GET /workflows
createWorkflow(req: CreateWorkflowReq): Promise<WorkflowDetail>          // POST
getWorkflow(id: number): Promise<WorkflowDetail>                         // GET /:id
updateWorkflow(id: number, patch: Partial<CreateWorkflowReq>): Promise<WorkflowDetail>   // PATCH
deleteWorkflow(id: number): Promise<void>                                // DELETE
listWorkflowVersions(id: number): Promise<WorkflowVersion[]>             // GET /:id/versions
getWorkflowVersion(id: number, version: number): Promise<WorkflowVersion>   // GET /:id/versions/:version
publishWorkflowVersion(id: number, version: number): Promise<WorkflowVersion>   // POST /:id/versions/:version/publish
runWorkflow(id: number, req: WorkflowRunReq): Promise<WorkflowRun>       // POST /:id/runs  同步
runWorkflowStream(id: number, req: WorkflowRunReq, opts: StreamHandlers): AbortController   // POST /:id/runs/stream  SSE
listWorkflowRuns(params: { workflow_id?: number; limit?: number; cursor?: string }): Promise<KeysetResp<WorkflowRun>>   // GET /workflow-runs
getWorkflowRun(runId: string): Promise<WorkflowRunDetail>                // GET /workflow-runs/:run_id
getWorkflowRunSteps(runId: string): Promise<WorkflowRunStep[]>           // GET /workflow-runs/:run_id/steps
cancelWorkflowRun(runId: string): Promise<void>                          // POST /workflow-runs/:run_id/cancel
```

> MVP 阶段画布占位,本域类型先建好,后端联调时直接对接。

---

## 12. files(`api/files.ts`)

```ts
interface FileObject {
  id: string; filename: string; mime_type: string; size_bytes: number
  sha256: string; owner_id: number; purpose: 'message_attachment'|'workflow_input'; created_at: string
}

uploadFile(file: File, purpose: FileObject['purpose']): Promise<FileObject>   // POST /files  multipart
getFile(id: string): Promise<FileObject>                                      // GET /files/:id
downloadFile(id: string): Promise<Blob>                                       // GET /files/:id/download  blob
deleteFile(id: string): Promise<void>                                         // DELETE /files/:id
```

---

## 13. system(`api/system.ts`)

```ts
getSystemInfo(): Promise<{ version: string; build_time: string; commit: string }>   // GET /system/info  admin
getSystemMetrics(): Promise<{
  apps: number; datasets: number; conversations_today: number
  tokens_today: number; active_providers: number
}>   // GET /system/metrics  admin(仪表盘用)
```

---

## 14. SSE 客户端封装(`composables/useStreamChat.ts` + `api/sse.ts`)

```ts
interface StreamHandlers {
  onMessage: (data: { delta: string; message_id?: string }) => void
  onUsage?: (data: { prompt: number; completion: number }) => void
  onToolCall?: (data: { tool_id: number; name: string; args: unknown; result?: unknown }) => void
  onRetrieval?: (data: { hits: RetrievalHit[] }) => void
  onDone?: (data: { message_id?: string; tokens?: { prompt: number; completion: number } }) => void
  onError?: (data: { code: string; message: string }) => void
}
// useStreamChat() 返回 { send, stop, streaming, error }
// 内部用 @microsoft/fetch-event-source,POST + Authorization header;
// 返回 AbortController 供 stop() 中断;onScopeDispose 释放。
```

---

## 15. 前端 mock ↔ 后端对接策略

- MSW handlers 严格按本文函数签名返回 fixture,**不发明字段**
- 后端实现 handler 时按本文类型返回;openapi 漏的字段(§2 增量)后端必须补
- 切真实后端:删 `.env.development` 的 `VITE_USE_MOCK=true`(或设 false),MSW 不启动,`api/*.ts` 函数签名零改动直连
- 联调冒烟:每个域提供 Bruno 集合(对应 `docs/dev/api-smoke/`),覆盖 happy + 401/403/404/409

---

## 变更记录

- 2026-07-01:首版。固化 TS 类型 + 函数签名;抹平 openapi↔stage0 五处不一致(§2);统一分页双形态(§1.3)。
