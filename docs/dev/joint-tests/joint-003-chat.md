# joint-003 Chat 前后端联调

> 对应 TASKS.md P0-JOINT-003。验证 §1.5 Chat 闭环:建 chat app → 建会话 → SSE 流式 → 消息入库可查。
> 后端实现见 `docs/dev/chat-module-design.md`;smoke 脚本 `docs/dev/api-smoke/06-chat-app-create.sh`、`07-chat-stream.sh`。

## 1. 环境

| 项 | 值 |
|---|---|
| 后端 | `/tmp/hify-server`(branch task-1-1-foundation,commit 82a06c7+),`0.0.0.0:8080` |
| 配置 | `backend/configs/config.yaml`(env=development);`LLM_KEY_ENCRYPTION_KEY` 经 env 注入(openssl rand -hex 32) |
| Postgres | deployments-postgres-1(pgvector:pg16),动态取 IP `172.18.0.3`,库 `hify` |
| Redis | deployments-redis-1 |
| 迁移 | 000001~000004 全量 up(`apps`/`conversations`/`messages` 已建) |
| 管理员 | admin/admin12345(bcrypt 重置) |
| LLM provider | smoke 用假 key `sk-smoke-test-key-12345` + `https://api.openai.com/v1`(04 默认) |

## 2. smoke 链路(端到端)

脚本顺序:`01-auth-login → 04-provider-create → 06-chat-app-create → 07-chat-stream`。

### 01 登录
- `POST /api/auth/login` {admin/admin12345} → 200,token 缓存到 `.token`。

### 04 provider + model
- `POST /api/model-providers` → 201,provider id=8(密文落库,响应无 api_key)。
- `POST /api/model-providers/8/models` {gpt-4o-mini, llm} → 201,model id=6。

### 06 chat app
- `GET /api/model-providers/8` → 取 llm model id=6。
- `POST /api/apps` {name: smoke-chat-<ts>, type: chat, provider_model_id: 6, system_prompt} → **201**,app id=1。
- `GET /api/apps?type=chat` → 200 `{items:[{id:1, type:chat, provider_model_id:6, ...}]}`。

### 07 chat stream
- `POST /api/apps/1/conversations` {} → **201**,conv id=1。
- `GET /api/conversations?app_id=1` → 200 `{items:[conv], next_cursor:null, has_more:false}`。
- `POST /api/conversations/1/chat/stream` {content:"请用一句话介绍 Hify"} → **HTTP 200** `text/event-stream`,SSE 事件:
  ```
  event:error
  data:{"code":"llm_timeout","message":"openai_compat: code=network_error msg=Post \"https://api.openai.com/v1/chat/completions\": dial tcp 31.13.95.169:443: i/o timeout"}
  ```
  - 断言通过:HTTP 200 + ≥1 个 `event:` 行。
- `GET /api/conversations/1/messages` → 200,历史含:
  - user 消息(id=1, content="请用一句话介绍 Hify")
  - assistant 消息(id=2, content="", **error_code="llm_timeout"**)

## 3. 验证点对照

| 验证点 | 结果 | 证据 |
|---|---|---|
| 建 chat app(admin) | ✅ | 06:POST /api/apps 201 |
| app 列表 type 过滤 | ✅ | 06:GET /api/apps?type=chat 200 |
| 建会话 | ✅ | 07:POST /api/apps/:id/conversations 201 |
| 会话列表 keyset | ✅ | 07:GET /api/conversations?app_id= 200 |
| SSE 流式端点 | ✅ | 07:POST /chat/stream → 200 text/event-stream + event 行 |
| 流前/流内错误区分 | ✅ | LLM 失败在流内(已预存 assistant msg)→ event:error(非 HTTP 4xx) |
| assistant msg 预存拿 msg_id | ✅ | 历史 id=2(content="" 预存) |
| 流失败 UPDATE error_code | ✅ | 历史 id=2 error_code=llm_timeout |
| user msg 入库 | ✅ | 历史 id=1 role=user |
| 错误分类 llm_timeout | ✅ | event:error code=llm_timeout(网络 i/o timeout → DeadlineExceeded 路径) |
| 消息历史 keyset 正序 | ✅ | GET /messages 200,顺序 user→assistant |
| 装饰器栈生效 | ✅ | timeout(10s 同步阈值)+ 错误翻译为 *llm.Error |

## 4. 错误码矩阵

| 触发场景 | HTTP | code | 实测 |
|---|---|---|---|
| 未带 token | 401 | unauthorized | 04(无 token 时)实测 |
| LLM 网络超时(流内) | 200(SSE) | llm_timeout | 07 实测 |
| (假 key 401) | 200(SSE) | provider_unauthorized | 未实测(本环境 OpenAI 不可达,先 timeout) |

## 5. 已知限制 / 留待事项

1. **成功流式(message+done)未实测**:本环境无真实 LLM key,OpenAI 端点不可达(dial tcp i/o timeout),流式以 `event:error` 收尾。成功路径(message chunks → done + tokens)需配真 key 重跑:
   ```bash
   API_KEY=sk-真key BASE_URL=https://api.deepseek.com/v1 bash 04-provider-create.sh
   bash 06-chat-app-create.sh && bash 07-chat-stream.sh
   ```
   预期:`event:message` 逐字 + `event:done`{message_id, tokens};assistant msg content 回填、tokens/latency 落库。
2. **`include_usage` 未开**:`openaiProvider.buildSDKReq` 流式未设 `StreamOptions.IncludeUsage`,OpenAI 末帧不发 usage → done 事件 tokens 可能 0(DeepSeek 多数默认发)。已记入 chat 设计文档 backlog。
3. **浏览器端流式**:前端已对齐(P0-WEB-005,commit 410c601),可先用 MSW dev 模式冒烟 UI 流(逐字+Markdown);接真后端+真 key 后做完整浏览器流式验收。
4. **logs 页** `/messages` 端点 stage0 后端未实现(MVP-LOG-001),前端 logs 页对真后端会 404,属预期。

## 6. 验收勾选

- [x] smoke 脚本 06/07 端到端跑通(错误路径)
- [x] 消息入库可查(user + assistant error_code)
- [x] SSE 管道通(200 + event 行 + 流内错误)
- [ ] 成功流式(message+done)— 待真 LLM key
- [ ] 浏览器完整流式对话 — 待真 LLM key + 浏览器联调

## 7. 参考

- 设计:`docs/dev/chat-module-design.md`
- 契约:`docs/dev/stage0-api-contracts.md` §6
- 后端:`backend/internal/chat/`、`backend/internal/provider/service.go`(ResolveByModelID)
- 前端:`web/src/views/chat/Index.vue`、`web/src/api/conversations.ts`
