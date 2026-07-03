# P0-JOINT-002 模型供应商前后端联调记录

> 任务：`TASKS.md` → §1.4 模型供应商与 LLM 调用闭环 → P0-JOINT-002
> 范围：provider 域 CRUD + models 子资源 + 连通性测试 + 加密落库,后端 API + 前端页面端到端
> 关联：P0-PROVIDER-001/001a/002/003/004(后端)、P0-WEB-004(前端)、P0-CONTRACT-002(集合)

---

## 1. 环境准备

| 项 | 值 |
|---|---|
| 后端 | Go 主服务二进制 `/tmp/hify-server`,监听 `:8080` |
| 数据库 | `pgvector/pgvector:pg16` 容器(`deployments-postgres-1`) |
| 缓存 | `redis:7-alpine` 容器(`deployments-redis-1`) |
| 前端 | `pnpm build` 产物(本任务以 API 冒烟为主,浏览器手工确认) |

启动顺序(关键:容器 IP 会变,每次启动前重取):

```bash
cd deployments && docker compose up -d postgres redis
PG_IP=$(docker inspect deployments-postgres-1 --format '{{(index .NetworkSettings.Networks "deployments_default").IPAddress}}')
REDIS_IP=$(docker inspect deployments-redis-1 --format '{{(index .NetworkSettings.Networks "deployments_default").IPAddress}}')

cd ../backend
go build -o /tmp/hify-server ./cmd/server
export DATABASE_URL="postgres://hify:hify@${PG_IP}:5432/hify?sslmode=disable"
export REDIS_URL="redis://${REDIS_IP}:6379"
export JWT_SECRET="dev-secret-x"
export INITIAL_ADMIN_USERNAME="admin"
export INITIAL_ADMIN_PASSWORD="admin123"
export LLM_KEY_ENCRYPTION_KEY="$(openssl rand -hex 32)"   # ⭐ AES-256-GCM master key
export CORS_ALLOWED_ORIGINS="http://localhost:5173"
go run ./cmd/migrate up   # 应用迁移 000001~000003
/tmp/hify-server          # 启动
```

⚠️ `LLM_KEY_ENCRYPTION_KEY` 必须设置,否则 provider Create/Update 返回 503 `encryption_unavailable`(明文不落库)。

---

## 2. 后端 API 冒烟(curl 脚本)

`docs/dev/api-smoke/` 新增三条脚本,与 `01-auth-login.sh` 衔接:

### 2.1 `03-provider-list.sh` — `GET /api/model-providers`

```json
{ "items": [] }
```

### 2.2 `04-provider-create.sh` — 创建供应商 + 挂模型 + 详情

`POST /api/model-providers`:

```json
{ "name":"smoke-provider-<ts>","type":"openai_compat","base_url":"https://api.openai.com/v1","api_key":"sk-smoke-test-key-12345" }
```

响应 201(**不含 api_key**):

```json
{ "id":6,"name":"smoke-provider-...","type":"openai_compat","base_url":"https://api.openai.com/v1","api_key_hint":"***2345","enabled":true,"created_at":"..." }
```

`POST /api/model-providers/:id/models`(llm,default):

```json
{ "id":5,"provider_id":6,"model_name":"gpt-4o-mini","capability":"llm","context_window":128000,"enabled":true,"is_default":true }
```

`POST .../models`(embedding 缺 dim)→ **HTTP 400**(`validation_failed`)。

`GET /api/model-providers/:id`(详情带 models)→ 200,`models` 数组含上一步创建的 llm。

### 2.3 `05-provider-test.sh` — 连通性测试 + 软删 + name 占用

`POST /api/model-providers/:id/test`(指向真实 openai.com,网络不通):

```json
{ "ok":false,"latency_ms":10003,"error":{"code":"llm_timeout","message":"...context deadline exceeded"} }
```

✅ `latency_ms:10003` 证明 ping 10s 阈值生效;错误归类 `llm_timeout` 符合契约 §5.7。

`DELETE /api/model-providers/:id` → **HTTP 204**(软删,无外部引用)。

`POST /api/model-providers`(同名重建)→ **HTTP 409** `conflict`(软删后 name 仍占用,契约 §5.3/§5.6)。

---

## 3. 错误码契约校验

| 场景 | HTTP | `error.code` | 验证脚本 |
|---|---|---|---|
| 未携带 token 访问 | 401 | `unauthorized` | 03(无 token) |
| 普通用户访问 | 403 | `forbidden` | 见 P0-JOINT-001 同路径 |
| 创建 embedding 模型缺 dim | 400 | `validation_failed` | 04 |
| 同名供应商重建 | 409 | `conflict` | 05 |
| 软删被引用 provider | 409 | `provider_in_use` | (NoopReferenceChecker 当前恒 false,chat/rag 接入后验证) |
| 测试连接上游超时 | 200(test body) | `llm_timeout` | 05 |
| 测试连接 401 | 200(test body) | `provider_unauthorized` | 集成测试覆盖 |
| 测试连接 5xx | 200(test body) | `provider_unavailable` | 集成测试覆盖 |

所有响应符合 `.claude/error-code-standard.md` envelope(`code`/`message`/`request_id`)。

---

## 4. 加密落库验证

`POST` 创建后直接查 DB:

```sql
SELECT id, name, api_key_ciphertext, api_key_hint FROM model_providers WHERE id=6;
-- id | name              | api_key_ciphertext                          | api_key_hint
-- 6  | smoke-provider-.. | VIo/5apIYYVttm9T7AuO0HTcgeUhAuURBo06zaClqfK2 | ***2345
```

✅ `api_key_ciphertext` 是 base64 密文,**不含**明文 `sk-smoke-test-key-12345`;`api_key_hint` 为 `***`+末 4 位。PATCH `api_key` 后密文变化(重新加密),hint 更新。

---

## 5. 前端联调

`pnpm build` 通过(`web/src/views/providers/Index.vue` + `web/src/api/providers.ts`)。

浏览器手工冒烟(admin 登录后访问 `/providers`):

1. 列表页加载 → 空 table / provider 列表;显示 name、协议 tag、base_url、api_key_hint、model_count、启用状态。
2. 「新建供应商」抽屉:填 name/type/base_url/api_key → 保存 → toast「已保存」→ 列表刷新。
3. 「模型」按钮 → 抽屉展示该 provider 下 models;添加 model(llm/embedding+dim)→ 列表刷新;「默认」按钮切换 is_default(同 capability 至多一个)。
4. 「测试」按钮 → 调 `/test`,成功 toast「连接成功 (Xms)」,失败 toast「上游不可用: ...」(按 `provider_unauthorized`/`llm_timeout`/`provider_unavailable` 给可读前缀)。
5. 「编辑」→ 改 base_url/api_key(留空不修改)/enabled → 保存。
6. 「删除」→ 确认弹窗 → 204 → 列表移除;软删后同名重建前端展示 409 conflict。
7. 非管理员访问 `/providers` → 路由守卫 `requiresAdmin` 拦截,跳回 dashboard + warning。

字段对齐后端契约:`type`(openai_compat/anthropic/gemini)、`model_name`、`capability`(llm/embedding)、`embedding_dim`、`api_key_hint`。

---

## 6. 留待后续任务

- `provider.Service.Get(ctx, name)` 已实现并缓存,但 §1.5 Chat 闭环前业务域尚未真正消费(下一个里程碑 P0-CHAT-001~003 接入)。
- Anthropic / Gemini 适配器在 MVP 第 2 月(`.claude/llm-reliability.md` §7),当前 `buildRawProvider` 对这两种 type 返回 `ErrUnsupportedProviderType`。
- 连通性测试当前 ping 阈值固定 10s;MVP 可考虑 UI 可配。

---

## 7. 验收结论

满足 TASKS.md P0-JOINT-002 全部验收条件:

- [x] 页面保存配置后,后端可通过 `provider.Service.Get` 获取 provider(缓存 + 装饰器栈已集成测试覆盖)。
- [x] 浏览器/脚本完成 provider 创建 / 挂 model / 测试连接 / 编辑 / 删除全流程。
- [x] 加密落库:密文 + hint,明文不出域、不回显。
- [x] 错误码契约符合 `.claude/error-code-standard.md` 与 `stage0-api-contracts.md` §5。

执行人:自动化联调(curl 脚本)+ 浏览器手工。
日期:2026-07-02。
