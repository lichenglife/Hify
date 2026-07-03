# Chat 模块设计(阶段 0 · TASKS.md §1.5)

> 本文档是 Chat 模块(对话引擎)的设计结论记录,覆盖功能分解、全链路、数据模型、API、跨模块接口、Redis 决策。
> 产出依据:module-delivery skill 阶段 1 咨询(2026-07-03),用户已逐条确认。
> 上位约束:`CLAUDE.md`、`TASKS.md` §0、`.claude/architecture.md` §11/§12、`.claude/llm-reliability.md`、`docs/dev/stage0-api-contracts.md` §6、`docs/dev/database-design-spec.md`。

---

## 1. 范围

### 做(阶段 0)
- `apps`(chat 类型)+ `conversations` + `messages` 三表迁移(**chat 域所有**,§11 硬约束)
- `POST /api/apps`(admin 建 chat app)、`GET /api/apps`(列表,支持 `type` 过滤)
- `POST /api/apps/:id/conversations`、`GET /api/conversations?app_id=`(会话列表,**补契约 §6 缺口**)
- `GET /api/conversations/:id/messages`(历史,keyset 正序)
- `POST /api/conversations/:id/chat/stream`(SSE 流式:`message`/`done`/`error`)
- 发消息:存 user msg → 拼上下文 → 调 LLM → 流式回传 → 存 assistant msg + tokens/latency

### 不做(不做清单)
- Agent Function Calling、Workflow 运行(app.type 分发在 handler 层,§11)
- RAG 检索拼 prompt(`dataset_ids` 占位接收忽略,留 P0-RAG-008 §1.6)
- regenerate / 服务端 stop / publish / copy / agent-config / 全量 apps CRUD(属 §2 MVP)
- `app_datasets` 绑定(MVP-APP-003)、tiktoken(留 backlog)

---

## 2. 功能模块(4)

| 模块 | 职责 | 实现 | 边界 |
|---|---|---|---|
| 会话管理 | conversation 生命周期(创建/列表/删除)+ 归属 | `Service.CreateConversation/ListConversations/DeleteConversation`;`last_message_at` 发消息时更新 | 纯 CRUD,不调 LLM |
| 上下文拼接 | 组装 LLM 输入(system_prompt + 历史N条 + 当前) | `Service.assembleContext`;历史按条数 N=20 截断 | 只读 messages+app,不调 LLM |
| 流式响应 | 调 LLM 流式 + SSE 推送 + 首字节前重试 + 断开处理 | `Service.StreamChat` 经 `ProviderModelResolver` → `llm.Provider.StreamChat` → `StreamReader.Recv`;handler `c.Stream` 写 SSE | 唯一调 LLM 的模块 |
| 消息存储 | 持久化 user/assistant msg + tokens/latency/error | 预存 assistant msg 拿 msg_id;流完 UPDATE;失败 UPDATE error_code;事务更新 `last_message_at` | 纯 DB,不调 LLM |

### 模块协作时序
```
Service.StreamChat
  ├─ 1. 校验 conversation/app/权限          [会话管理]
  ├─ 2. 存 user message + last_message_at   [消息存储](事务)
  ├─ 3. assembleContext                      [上下文拼接]
  ├─ 4. 预存 assistant message → msg_id      [消息存储]
  ├─ 5. provider.StreamChat(装饰器栈)        [流式响应-LLM调用]
  ├─ 6. chunk 转发 → SSE event:message       [流式响应-SSE推送]
  └─ 7. done: UPDATE assistant(content/tokens/latency) + last_message_at  [消息存储]
```

---

## 3. 完整对话链路(页面发消息)

```
浏览器 (fetch-event-source + AbortController)
  │ POST /api/conversations/:id/chat/stream  Bearer JWT
  ▼
Caddy  (reverse proxy, flush_interval -1)
  ▼
Gin  AuthRequired(JWT→user_id) → chat.Handler.StreamChat
  ▼
chat.Service.StreamChat
  │ [会话管理]  校验 conversation/app/权限
  │ [消息存储]  存 user msg + last_message_at (事务)
  │ [上下文拼接] system_prompt + 历史20条 + 当前
  │ [消息存储]  预存 assistant msg → msg_id
  │ [流式响应]  ProviderModelResolver → provider.Service.Get
  │             → llm 装饰器栈(Timeout/Breaker/Bulkhead/Retry)
  │             → go-openai → 上游 LLM
  │ [流式响应]  chunk → SSE event:message
  │ [消息存储]  done: UPDATE assistant(content/tokens/latency)
  ▼
SSE event:done / event:error → Caddy flush → 浏览器渲染
```

中断:用户点停止 → `useStreamChat.stop()` → `ctrl.abort()` → 浏览器关连接 → handler `ctx.Done()` → Service 停止读 chunk → ctx cancel 传给 provider → 上游 LLM 流关闭。

---

## 4. 数据模型(DDL)

迁移:`backend/migrations/000004_create_apps_conversations_messages.{up,down}.sql`

三表 ER:
```
users ──1:N──> apps ──1:N──> conversations ──1:N──> messages
                │                                  │
                └── provider_model_id (FK)         └── user_id (FK, 行为者)
```

- `apps`:业务主表,软删;`type` CHECK(chat/agent/workflow);`provider_model_id` FK→provider_models(默认 RESTRICT,阶段 3 由 chat 实现 `provider.ReferenceChecker` 返回 409,FK 兜底)
- `conversations`:硬删 + `ON DELETE CASCADE` 连带删 messages;`user_id`(行为发生者)
- `messages`:大表日志(§5.4),不软删、keyset 分页;`role` CHECK;tokens/latency/error_code

索引(均带 id 兜底):
- `idx_apps_owner_created` / `idx_apps_created`(部分,`deleted_at IS NULL`)/ `idx_apps_provider_model_id`
- `idx_conversations_app_created` / `idx_conversations_user_created`
- `idx_messages_conversation_created`(正序)/ `idx_messages_app_created` / `idx_messages_user_created`(倒序)

§8 建表 14 项自检全过。

---

## 5. API 接口设计

### 端点总览(6)
| # | method | path | 鉴权 | 用途 |
|---|---|---|---|---|
| 1 | POST | `/api/apps` | JWT + admin | 建 chat app |
| 2 | GET | `/api/apps?type=chat` | JWT | 列 app |
| 3 | POST | `/api/apps/:id/conversations` | JWT | 建会话 |
| 4 | GET | `/api/conversations?app_id=&limit=&cursor=` | JWT | 列当前用户会话(keyset 倒序) |
| 5 | GET | `/api/conversations/:id/messages?limit=&cursor=` | JWT | 列消息(keyset 正序) |
| 6 | POST | `/api/conversations/:id/chat/stream` | JWT | SSE 发消息 |

### DTO(`chat/dto.go`)
```go
type CreateAppReq struct {
    Name            string `json:"name" binding:"required,min=3,max=64"`
    Type            string `json:"type" binding:"required,oneof=chat agent workflow"`
    ProviderModelID *int64 `json:"provider_model_id" binding:"required"`
    SystemPrompt    string `json:"system_prompt"`
    Description     string `json:"description"`
}
type AppResp struct {
    ID, OwnerID, ProviderModelID(id*); Name, Type, Description, SystemPrompt; Config map; Published bool; CreatedAt string
}
type ConversationResp struct { ID, AppID, UserID int64; Title, LastMessageAt *string; CreatedAt string }
type MessageResp struct { ID int64; Role, Content string; Tokens *Tokens; ErrorCode *string; CreatedAt string }
type Tokens struct { Prompt, Completion int }
type KeysetResp[T] / 具体 ConversationListResp, MessageListResp, AppListResp
type ChatStreamReq struct { Content string; DatasetIDs []int64 }
type StreamEvent{Type,Data}; MessageDelta{Delta,MessageID}; StreamDone{MessageID,Tokens}; StreamError{Code,Message}
```

### 错误码
| code | HTTP | 触发 |
|---|---|---|
| `validation_failed` | 400 | binding/校验 |
| `unauthorized` | 401 | 缺/失效 JWT |
| `forbidden` | 403 | 非 admin 建 app;访问他人会话 |
| `app_not_found` / `conversation_not_found` / `provider_model_not_found` | 404 | 资源不存在 |
| `provider_disabled` | 503 | provider/model disabled(流前) |
| `internal_error` | 500 | 未预期 |
| `llm_timeout` / `llm_rate_limited` / `provider_unavailable` | SSE error | LLM 流内错误 |

### keyset cursor
- 不透明 = base64(`{"ts","id"}`)
- messages 正序:`(created_at, id) > (ts, id)`;conversations 倒序:`(created_at, id) < (ts, id)`
- 首页 cursor 空;`has_more` 由取到 `limit+1` 行判定

### 流前/流内错误区分
- **流前**(校验/预存/解析 provider):返回普通 HTTP envelope(4xx/5xx),在设 SSE header 之前
- **流内**(LLM 超时/熔断/限流):`event: error` + 关流(状态码已锁 200)

---

## 6. 三模块互调接口(chat / llm / provider)

### 依赖关系
| 调用 | 关系 | 机制 |
|---|---|---|
| chat → llm | ✅ 直接 import | 消费类型(Provider/ChatReq/Message/StreamReader/StreamChunk/Usage/Error),**不构造** |
| chat → provider | ⚠️ 经接口 | chat 声明 `ProviderModelResolver`,provider 实现,app.go 注入 |
| provider → chat | ⚠️ 经接口 | provider 已声明 `ReferenceChecker`,chat 实现,app.go 注入 |
| provider → llm | ✅ 直接 import | 构造 + 包装(`NewOpenAICompatible` + `WrapWithReliability`),唯一允许建 Provider 的域 |

### 接口 1 · `chat.ProviderModelResolver`(chat 声明,provider 实现)
```go
type ProviderModelResolver interface {
    ResolveByModelID(ctx context.Context, modelID int64) (llm.Provider, string, error)
}
```
provider 端:`ResolveByModelID` → 查 provider_models join model_providers → `s.Get(providerName)`(装饰器栈 + 缓存 + disabled 检查)→ 返回 `(llm.Provider, modelName)`。model name 由 provider 解析(`llm/types.go:67` 印证)。

### 接口 2 · `provider.ReferenceChecker`(provider 已声明,chat 实现)
```go
type ReferenceChecker interface {
    ProviderInUse(ctx, providerID int64) (bool, error)
    ModelInUse(ctx, modelID int64) (bool, error)
}
```
chat 实现:`ModelInUse` 查 `apps.provider_model_id`(兑现"删被引用 model → 409");`ProviderInUse` 阶段 0 返回 false(靠逐 model 409 兜底,backlog)。

### 接口 3 · `llm.Provider`(llm 声明,provider 实现+装饰器包装,chat 消费)
```go
type Provider interface {
    StreamChat(ctx, ChatReq) (StreamReader, error)   // chat 用
    Chat / Embedding / Ping
}
type StreamReader interface { Recv() (StreamChunk, error); io.Closer }
// StreamChunk{ Delta; Usage *Usage; FinishReason; ToolCallsDelta }
```

### app.go 装配(解循环)
```go
providerSvc := provider.NewService(db, provider.WithCrypto(cryptoSvc))   // refs=Noop
chatSvc := chat.NewService(db, providerSvc, chat.WithUserIDGetter(...), ...)  // providerSvc 满足 ProviderModelResolver
providerSvc.SetReferenceChecker(chatSvc)                                 // chatSvc 满足 ReferenceChecker;解循环
```
chat 与 provider 互相需要,靠两个接口 + app.go 双向注入,无 import 循环。

### 关键点
- 红线 10:chat 拿到的 `llm.Provider` 已装饰,从不裸调 `llm.NewOpenAICompatible`
- model name 由 provider 解析,chat 只传 `ChatReq.Model`
- usage 取自 `StreamChunk.Usage`(末帧,需 adapter 开 `include_usage`);不支持则 0(backlog)
- 错误分类:`llm.Error` → `llm_timeout`/`llm_rate_limited`/`provider_unavailable`

---

## 7. Redis 决策(不用)

chat 阶段 0 **不引入 Redis** 做会话保存/历史查询/上下文管理。理由:

1. **数据归属**:`messages` 是会话日志,`CLAUDE.md` §3.5 归 Postgres(持久/ACID/FK/事务);Redis §5.6 "无需备份,丢了能重建" —— 与持久数据冲突
2. **会话保存**:必须 PG(持久/ACID/FK/事务);Redis 不支持关系查询/事务/FK
3. **历史查询**:PG 索引 keyset 已 ms 级;Redis 缓存每轮失效(活跃会话命中率 0)+ 一致性负担,50 人规模无收益
4. **上下文管理**:PG 重读 20 条(索引命中);Redis 维护运行上下文有漂移风险(与 PG 不一致 → LLM 上下文错,难排查)+ 每轮失效
5. **Redis 在 chat 的合理场景**(限流/异步/并发控制/分布式缓存)阶段 0 都不需要:限流 §2.5 砍;异步属 RAG §1.6;并发控制阶段 0 客户端 abort 即可;分布式缓存单机不需要(provider.Service 内存缓存)
6. **原则**:PG 真相源,Redis 只放 ephemeral;能少一个组件绝不多(§1.3)

**何时重评**:messages 查询 P99 不可接受 / 单会话消息量极大 / 多实例部署。

---

## 8. 决策汇总(已锁定)

| # | 决策 | 取值 |
|---|---|---|
| 1 | 契约范围 | stage0 最小集 + 补 `GET /conversations?app_id=` |
| 2 | messages.id | BIGSERIAL(int64),DTO id int64;前端 `Message.id` 阶段 4 改 number |
| 3 | conversations 删除 | 硬删 + CASCADE messages |
| 4 | 非流式端点 | 不加;P0-CHAT-002=service 层,P0-CHAT-003=SSE wrapper |
| 5 | 历史截断 | 按条数 N=20;token 精确截断留 MVP |
| 6 | assistant message 存储 | 流前预存(content='')拿 msg_id;message 事件带 msg_id;流完 UPDATE |
| 7 | 流失败处理 | UPDATE error_code,空 content 保留(可追溯) |
| 8 | dataset_ids(阶段0) | 前端隐藏知识库栏(阶段4);后端接收但 slog 记 ignored |
| 9 | apps.provider_model_id FK | 默认 RESTRICT + chat 实现 `provider.ReferenceChecker` 返回 409 |
| 10 | Redis | 不引入(见 §7) |

---

## 9. 默认行为(若无反对即采用)

- 会话标题:阶段 0 不自动生成(`title=null`),前端显示"未命名会话";LLM 起标题留 MVP
- 客户端中断(点停止):保留已累积 content,`error_code=NULL`(用户主动停止,非错误);走 `ctrl.abort()`,不加服务端 stop 端点
- `system_prompt` 为空:跳过 system message,不报错
- chat app 必须绑 model:service 校验 `provider_model_id` 非空,空则 400
- disabled provider/model:`ResolveByModelID` 返回明确错误 → 流前 503 `provider_disabled`
- app 软删后会话:app 列表过滤 `deleted_at IS NULL`,软删 app 不可达,不做特殊处理
- apps 创建:阶段 0 admin-only;普通用户建 app 留 MVP-APP-001
- chat→provider:经 `ProviderModelResolver` 接口,不直接 import provider
- agent/rag:阶段 0 不接入(纯 LLM chat);`chat.NewService(db, resolver)` 最小签名
- token 统计:用 provider 返回的 `usage`,不引入 tiktoken
- 错误码映射:`llm.Error` → `llm_timeout`/`llm_rate_limited`/`provider_unavailable`(契约 §9)

---

## 10. 任务拆分(对齐 TASKS.md)

| 子任务 | 内容 | 依赖 |
|---|---|---|
| P0-CHAT-001 | chat 域六件套骨架 + apps/conversations/messages 迁移 + 集成测试 | P0-PROVIDER-002 |
| P0-CHAT-002 | service 层:建会话/存消息/拼上下文/调 LLM/存输出 | P0-CHAT-001 |
| P0-CHAT-003 | SSE 流式端点 + 客户端断开停止 | P0-CHAT-002 |
| P0-WEB-005 | 前端 shell 已存在,对齐后端契约(字段/类型修正)+ 隐藏 RAG 栏 | P0-CHAT-003 |
| P0-JOINT-003 | smoke 脚本 + 联调记录 | P0-CHAT-003 |

---

## 变更记录

- **2026-07-03**:首版。module-delivery skill 阶段 1 咨询结论落盘;DDL/API/跨模块接口/Redis 决策经用户逐条确认。
