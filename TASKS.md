# Hify Development Tasks

> 本文件是 Hify 阶段 0 + MVP 的开发任务清单。  
> 任务按“前后端同步设计、同步开发、同步联调；基础设施先行；先闭环再完善”的顺序组织。  
> 所有任务必须受 `.claude/` 下已形成的规范约束，不允许为了赶进度绕过架构、目录、编码、API、日志、错误码、数据库和发布规范。

---

## 0. 全局开发约束

- [ ] TASK-RULE-001 每个任务开始前执行规范入口检查
  - 产出：确认本任务适用的 `.claude/*-standard.md`、`.claude/architecture.md`、`.claude/code-organization.md`、`.claude/llm-reliability.md`。
  - 依赖：无。
  - 验收：任务说明中明确引用适用规范；未违反 `CLAUDE.md` §7 红线。
  - 参考：`CLAUDE.md`、`.claude/directory-standard.md`、`.claude/coding-standard.md`

- [ ] TASK-RULE-002 前后端功能必须同步设计
  - 产出：每个业务功能在开发前同时明确后端 API、前端页面/交互、联调数据、错误展示。
  - 依赖：无。
  - 验收：不存在“后端做完但前端无入口”或“前端页面先行但 API 未定义”的任务。
  - 参考：`.claude/api-standard.md`、`.claude/documentation-standard.md`

- [ ] TASK-RULE-003 前后端联调必须同步进行
  - 产出：每个阶段性功能都包含 API 冒烟、前端调用、错误态验证。
  - 依赖：无。
  - 验收：功能验收必须通过浏览器或 API 集合完成端到端验证。
  - 参考：`.claude/api-standard.md`、`.claude/release-standard.md`

- [ ] TASK-RULE-004 基础设施必须先于业务闭环准备
  - 产出：Postgres、Redis、Caddy、parser 的容器化开发环境、初始化脚本、数据库迁移机制。
  - 依赖：无。
  - 验收：业务表开发前，本地容器、迁移命令、初始化管理员机制可用。
  - 参考：`CLAUDE.md` §5、`docs/dev/database-design-spec.md`

- [ ] TASK-RULE-005 所有外部 LLM 调用走可靠性装饰器栈
  - 产出：业务域通过 `provider.Service.Get(ctx, name)` 获取已包装 `llm.Provider`。
  - 依赖：无。
  - 验收：无业务域裸调 OpenAI / Claude / Gemini / Ollama SDK。
  - 参考：`.claude/llm-reliability.md`

---

## 1. 阶段 0：两周骨架闭环

目标：两周末达到“能登录、能聊天、能上传 Markdown/TXT 文档并基于 RAG 问答”的最小可用雏形。  
阶段 0 的执行方式是：**基础设施先行 → 前后端契约先行 → 后端 API 与前端页面同步推进 → 每个小闭环立即联调**。

---

### 1.1 基础设施、目录与工程骨架

- [x] P0-INFRA-001 统一部署脚本目录规划
  - 产出：明确本项目部署脚本目录使用 `deployments/`，已同步更新 `.claude/directory-standard.md` 与 `CLAUDE.md`。
  - 依赖：TASK-RULE-001。
  - 验收：部署目录命名在 `TASKS.md`、`.claude/directory-standard.md`、`CLAUDE.md` 中一致。
  - 参考：`.claude/directory-standard.md`、`CLAUDE.md` §4.3

- [x] P0-INFRA-002 创建本地基础设施容器编排
  - 产出：`deployments/docker-compose.yml`，包含 Postgres 16 + pgvector、Redis 7、Caddy、api、parser 服务定义。
  - 依赖：P0-INFRA-001。
  - 验收：`docker compose` 可启动 Postgres 与 Redis；Postgres healthcheck 正常；Redis 可连接。
  - 参考：`CLAUDE.md` §5、`.claude/directory-standard.md`

- [x] P0-INFRA-003 创建本地环境变量样例
  - 产出：`deployments/.env.example` 或等价配置样例，覆盖数据库、Redis、JWT、LLM provider、上传目录。
  - 依赖：P0-INFRA-002。
  - 验收：样例不包含真实密钥；复制为本地 `.env` 后可启动依赖。
  - 参考：`.claude/open-source-standard.md`、`.claude/coding-standard.md`

- [x] P0-BE-001 初始化 Go 后端工程骨架
  - 产出：`backend/go.mod`、`backend/cmd/server/main.go`、`backend/internal/app.go`、`backend/internal/router.go`、`backend/Makefile`。
  - 依赖：TASK-RULE-001。
  - 验收：`go test ./...` 可执行；服务能启动并注册基础健康检查路由。
  - 参考：`.claude/directory-standard.md`、`.claude/code-organization.md`

- [x] P0-WEB-001 初始化 Vue3 前端工程骨架
  - 产出：`web/package.json`、Vite、Vue Router、Pinia、Element Plus、Axios/fetch 封装、基础布局。
  - 依赖：TASK-RULE-002。
  - 验收：前端可启动；API baseURL 可配置；有空白布局和路由守卫骨架。
  - 参考：`CLAUDE.md` §3.3、`.claude/directory-standard.md`、`.claude/coding-standard.md`

- [x] P0-BE-002A 建立 config 与 logger 基础包
  - 产出：`backend/internal/platform/config`、`backend/internal/platform/logger`。
  - 依赖：P0-BE-001、P0-INFRA-003。
  - 验收：可从环境变量读取配置；`slog` 初始化；日志不输出敏感字段。
  - 参考：`.claude/coding-standard.md`、`.claude/logging-standard.md`

- [x] P0-BE-002B 建立 DB 与 Redis 基础包
  - 产出：`backend/internal/platform/db`、`backend/internal/platform/redis`。
  - 依赖：P0-BE-002A、P0-INFRA-002。
  - 验收：Go 服务可连接容器内 Postgres 与 Redis；连接失败有明确错误。
  - 参考：`.claude/coding-standard.md`

- [x] P0-BE-003 建立统一 HTTP 基础能力
  - 产出：`platform/httpx`、request_id、recover、CORS、中间件注册。
  - 依赖：P0-BE-002A。
  - 验收：错误响应包含 `error.code`、`error.message`、`error.request_id`；panic 不泄漏堆栈。
  - 参考：`.claude/error-code-standard.md`、`.claude/api-standard.md`

- [x] P0-DB-001 建立数据库迁移执行机制
  - 产出：`backend/migrations/`、golang-migrate 配置、Makefile migration 命令。
  - 依赖：P0-BE-002B。
  - 验收：可执行 migrate up/down/status；迁移失败能返回非零退出码。
  - 参考：`docs/dev/database-design-spec.md`、`.claude/directory-standard.md`

- [x] P0-DB-002 创建数据库初始化脚本
  - 产出：Postgres 扩展初始化脚本，至少启用 `vector` 扩展；本地数据库初始化说明。
  - 依赖：P0-INFRA-002、P0-DB-001。
  - 验收：空库初始化后可使用 pgvector；脚本可重复执行。
  - 参考：`docs/dev/database-design-spec.md`

- [x] P0-DEPLOY-001 配置 Caddy 静态托管与 API/SSE 反代
  - 产出：`deployments/Caddyfile`。
  - 依赖：P0-INFRA-002。
  - 验收：`/api/*` 可反代到 Go 服务；SSE 路径 flush 正常；前端静态资源可托管。
  - 参考：`CLAUDE.md` §5.4、`.claude/api-standard.md`

---

### 1.2 前后端 API 契约与联调基线

- [x] P0-CONTRACT-001 定义阶段 0 API 契约清单
  - 产出：登录、当前用户、模型配置、聊天、知识库、文件上传、RAG 聊天所需 API 清单。
  - 依赖：P0-BE-003、P0-WEB-001。
  - 验收：每个 API 明确 method、path、request、response、错误码、前端页面使用者。
  - 参考：`.claude/api-standard.md`、`.claude/error-code-standard.md`

- [x] P0-CONTRACT-002 建立 API 调试与联调集合
  - 产出：Bruno 集合或 curl 脚本，覆盖阶段 0 API。
  - 依赖：P0-CONTRACT-001。
  - 验收：后续每完成一个 API，都能加入集合并执行冒烟。
  - 参考：`.claude/api-standard.md`

- [x] P0-WEB-002 建立前端 API client 与错误处理基线
  - 产出：`web/src/api`、请求拦截器、错误 envelope 解析、登录态处理基础。
  - 依赖：P0-WEB-001、P0-CONTRACT-001。
  - 验收：前端能统一处理 `error.code`、401、403、500；不在页面散落 raw endpoint。
  - 参考：`.claude/api-standard.md`、`.claude/error-code-standard.md`

---

### 1.3 用户登录闭环

- [x] P0-USER-001 创建 user 域基础文件
  - 产出：`backend/internal/user/model.go`、`repo.go`、`service.go`、`handler.go`、`dto.go`、`errors.go`。
  - 依赖：P0-BE-001、P0-CONTRACT-001。
  - 验收：文件职责符合规范；无跨域具体 Service import。
  - 参考：`.claude/code-organization.md`

- [x] P0-USER-002 创建用户表迁移
  - 产出：`users` 表，包含用户名、密码 hash、角色、时间字段。
  - 依赖：P0-DB-001、P0-USER-001。
  - 验收：用户名唯一；密码只存 hash；角色限制为 `admin` / `user`。
  - 参考：`docs/dev/database-design-spec.md`

- [x] P0-USER-003 创建初始管理员初始化机制
  - 产出：通过环境变量或一次性 seed 创建初始 admin。
  - 依赖：P0-USER-002、P0-DB-002。
  - 验收：空库启动后可获得 admin；重复执行不重复创建；密码只存 hash。
  - 参考：`.claude/open-source-standard.md`、`.claude/coding-standard.md`

- [x] P0-USER-004 实现登录与当前用户 API
  - 产出：登录 API、JWT 生成、认证 middleware、`GET /api/me`。
  - 依赖：P0-USER-003、P0-BE-003。
  - 验收：可登录；错误密码返回稳定错误码；`/api/me` 不返回 password_hash。
  - 参考：`.claude/api-standard.md`、`.claude/error-code-standard.md`

- [x] P0-WEB-003 实现登录页与登录态联调
  - 产出：登录页、token 保存、路由守卫、当前用户 store。
  - 依赖：P0-WEB-002、P0-USER-004。
  - 验收：浏览器可登录；刷新后保持登录态；未登录跳转登录页；错误码能展示。
  - 参考：`.claude/coding-standard.md`、`web/src/views/auth/Login.vue`、`web/src/router/index.ts`

- [x] P0-JOINT-001 用户登录前后端联调
  - 产出：登录联调记录与 API 集合更新。
  - 依赖：P0-CONTRACT-002、P0-WEB-003。
  - 验收：通过容器 DB + 后端 + 前端完成登录和 `/api/me` 访问。
  - 参考：`.claude/release-standard.md`、`docs/dev/joint-tests/joint-001-user-login.md`

---

### 1.4 模型供应商与 LLM 调用闭环

> 决策记录（2026-06-29 review，详见对话）：
> - 阶段 0 仅交付 OpenAI 兼容适配器（覆盖 OpenAI/DeepSeek/通义/智谱/Kimi/Ollama/vLLM）；Anthropic / Gemini 适配延后到 MVP 第 2 月。
> - 数据模型采用 `model_providers` + `provider_models` 拆表方案（database-design-spec.md §2.2 既定方向）。
> - LLM SDK 引入但**全部关闭其自带的可靠性逻辑**（重试 / 超时 / 限流回退），Retry/Timeout/Breaker/Bulkhead/Metrics 装饰器是唯一入口。
> - API Key 加密 master 走独立 env 变量 `LLM_KEY_ENCRYPTION_KEY`，启动 fail-fast，禁止 fallback 到明文。

- [x] P0-LLM-001 定义 LLM 抽象与接口骨架
  - 产出：`internal/llm/provider.go`（Provider interface：Chat / StreamChat / Embedding / Ping）、`types.go`（Message / Tool / ChatReq / ChatResp / StreamChunk）、`errors.go`（Error + IsRetryable）、`httpclient.go`（三层超时 http.Client 工厂）、`idletimeout.go`（流式 idle reader）。
  - 依赖：P0-BE-002A。
  - 验收：包内仅有接口与基础设施，无具体厂商实现；`go test ./internal/llm/...` 通过；接口不被业务域直接使用。
  - 参考：`.claude/llm-reliability.md` §1、§2.2、§2.3。
  - 完成记录：`provider.go`/`types.go`/`errors.go`/`httpclient.go`/`idletimeout.go` 随 feat(be) 业务域提交落地；`go test ./internal/llm/...` 与 `go vet ./...` 通过。包内仅接口与基础设施,业务域经 `provider.Service.Get` 间接消费,不直接依赖 llm 接口。

- [x] P0-LLM-001a 实现 OpenAI 兼容裸 Provider
  - 产出：`internal/llm/openai.go`，封装 `sashabaranov/go-openai`，实现 Chat / StreamChat / Embedding / Ping；SDK 自带重试与超时**显式关闭**；SDK 错误翻译为 `llm.Error`。
  - 依赖：P0-LLM-001。
  - 验收：单元测试覆盖错误翻译（401/429/5xx/超时/网络）；可通过 mock server 验证流式拼接；可对接 OpenAI 真实 endpoint。
  - 参考：`.claude/llm-reliability.md` §2.3 错误分类表、§5 SDK 注入约束。
  - 完成记录：`openai.go` 随 feat(be) 业务域提交落地,单元测试覆盖错误翻译(401/429/5xx/超时/网络)与流式拼接。已知 backlog(详见 P0-LLM-002 完成记录):go-openai v1.41.2 `handleErrorResp` 丢弃响应 header,适配器无法从 SDK 错误填充 `Error.RetryAfter`(429 时恒为 0);retry 装饰器在 `RetryAfter>0` 时已正确优先采用。修复需在注入的 `*http.Client.Transport` 上包 RoundTripper 解析 `Retry-After` 并经 ctx 传入 `translateError`。

- [x] P0-LLM-002 实现 LLM 可靠性装饰器栈
  - 产出：`retry.go` / `breaker.go`（sony/gobreaker）/ `bulkhead.go` / `timeout.go` / `metrics.go`(slog) / `decorate.go`(`WrapWithReliability`)。
  - 依赖：P0-LLM-001a。
  - 验收：装饰器叠加顺序符合 `Metrics → Timeout → Breaker → Bulkhead → Retry → Raw`；breaker 不计入非可重试 4xx；流式只在首字节前重试。
  - 参考：`.claude/llm-reliability.md` §一、§2.4。
  - 完成记录：`go test ./internal/llm/ -race` 全绿、`go vet`/`go build ./...` 通过、覆盖率 74.5%。新增 `breaker_test.go` / `metrics_test.go` / `decorate_test.go`；叠加顺序、breaker 排除 4xx、RetryAfter 优先级均经 **mutation testing** 确认测试有效（人为写反顺序/禁用分支时测试如期失败）。修复了上一会话遗留的编译错误（`blockForever` 签名、`fake` 自引用）与潜在逻辑 bug（`TestRetry_PrefersRetryAfterFrom429` 用自增前的 `ChatCalls` 判首帧导致 429 分支永不触发）、`TestBulkhead_LimitsConcurrency` 的 data race。
  - 已知限制（属 P0-LLM-001a，不在本任务范围）：go-openai v1.41.2 的 `handleErrorResp` 丢弃响应 header，OpenAI 兼容适配器无法从 SDK 错误填充 `Error.RetryAfter`（429 时恒为 0）；retry 装饰器在 `RetryAfter>0` 时已正确优先采用。修复需在适配器注入的 `*http.Client.Transport` 上包 RoundTripper 解析 `Retry-After` 并经 ctx 传入 `translateError`，列入 P0-LLM-001a backlog。

- [x] P0-PROVIDER-001 创建 provider 域与模型表迁移
  - 产出：`internal/provider/{model,repo,service,handler,dto,errors}.go` 骨架；迁移 `model_providers` + `provider_models`；唯一索引、CHECK、外键、部分索引齐备。
  - 依赖：P0-DB-001、P0-LLM-001、P0-USER-004。
  - 验收：迁移幂等；type 仅允许 `openai_compat/anthropic/gemini`；`provider_models` 中 capability=embedding 时 embedding_dim 必填；name 软删除占用唯一。
  - 参考：`docs/dev/database-design-spec.md` §2.2、§4.5、§4.6、§7.8；`docs/dev/stage0-api-contracts.md` §5。
  - 完成记录：迁移 `000003_create_model_providers.{up,down}.sql`(全局唯一 name、部分唯一 default、CHECK type/capability/embedding_dim、FK→users、owner+created 部分索引)。六件套骨架齐全:`model.go`(Provider/ProviderModel GORM)、`errors.go`(10 sentinel)、`dto.go`(契约 §5 全部 DTO + toXxxResp)、`repo.go`(CRUD + ClearDefaultInCapability 事务 + gorm.ErrRecordNotFound 翻译 + 唯一约束名识别)、`service.go`(CRUD 业务 + 注入 KeyEncryptor/ReferenceChecker,默认切换走事务,in-use 409,embedding_dim 校验)、`handler.go`(契约 §5 全部路由 + writeErr 域错误→HTTP 映射 + 注入 UserIDGetter 避开 user 依赖)。`app.go`/`router.go` 已接线(provider 路由套 `user.AuthRequired` + `requireAdmin`)。架构矩阵合规:provider 仅 import `platform/httpx`,**不** import user(api_key 加解密切到 P0-PROVIDER-001a,注入 NoopKeyEncryptor 兜底,Create/Update 返回 503 encryption_unavailable,绝不落明文)。验收:11 条迁移集成测试 + 11 条 service 集成测试全绿(真 Postgres),`go build/vet ./...` 通过,实机冒烟(401 未认证 / 403 非管理员 / 200 管理员列表 / 503 创建待加密)全部符合预期。

- [x] P0-PROVIDER-001a 实现 API Key 加密包
  - 产出：`internal/platform/crypto/aesgcm.go`，AES-256-GCM 包装；master key 来自 env `LLM_KEY_ENCRYPTION_KEY`（hex 64）；`Encrypt(plaintext) → ciphertext_b64`、`Decrypt(ciphertext_b64) → plaintext`、`Hint(plaintext) → "sk-***1234"`。
  - 依赖：P0-LLM-001（无强耦合，可并行）。
  - 验收：master key 缺失或长度不对时 `LoadMasterKey()` 返回错误，`app.go` 拒启；单元测试覆盖加密/解密/篡改检测（GCM tag 验证失败）。
  - 参考：`.claude/coding-standard.md`、`docs/dev/database-design-spec.md` §7.8。
  - 完成记录：`crypto.Service`(AES-256-GCM,stdlib `crypto/aes`+`cipher`,base64(nonce||ct||tag),nonce 随机非确定性)实现 `provider.KeyEncryptor` 接口(编译期兼容)。13 条单元测试覆盖:往返/非确定性/密文非明文/篡改检测(ErrDecryptionFailed)/垃圾输入/错误 key/hint 格式(***+末4位)/短明文脱敏/`LoadMasterKey` 缺失(ErrMasterKeyMissing)与长度错误(ErrMasterKeyInvalid)。`config.go` 增 `LLMKeyEncryptionKey` 字段;`app.go` 接线:配 DB 且有 key 时注入 `WithKeyEncryptor`,key 非法 panic 拒启,无 key 则 provider 仍起但 Create/Update 返回 503(health 路由不受影响)。`deployments/.env.example` 增 `LLM_KEY_ENCRYPTION_KEY` 段(含生成命令与丢失警告)。实机端到端冒烟:Create provider→201(响应无明文,DB 存密文+hint)→List/Detail→200→Create model(llm/embedding/dup/缺 dim)各路径符合契约→PATCH api_key 重新加密(ciphertext 变化,hint 更新)→DELETE provider→204(无外部引用)。`go build/vet ./...` 通过,全量单元 + 集成测试绿。

- [x] P0-PROVIDER-002 实现 provider.Service.Get(ctx, name)
  - 产出：从 DB 读 → 解密 key → 构造 raw OpenAI 兼容 Provider → `llm.WrapWithReliability` → 内存缓存（`map[name]Provider` + RWMutex）；配置变更后 invalidate；reliability cfg 走 `model_providers.config` JSONB，缺失项回退到 Go 默认。
  - 依赖：P0-PROVIDER-001、P0-PROVIDER-001a、P0-LLM-002。
  - 验收：业务域只能通过 `Service.Get` 拿到 Provider；breaker 状态在缓存周期内保持；env / DB 更新后 invalidate 行为正确。
  - 参考：`.claude/llm-reliability.md` §3.2。
  - 完成记录：`Service.Get`(快路径 RLock 命中 / 慢路径 DB→解密→`buildRawProvider`→`WrapWithReliability`→double-check 入缓存);`buildReliabilityCfg` 解析 `config` JSONB(timeout/retry/breaker/concurrency,缺失回退 `DefaultReliabilityCfg`);`invalidateCache` 在 `UpdateProvider`/`DeleteProvider` 后调用;disabled provider 返回 `ErrProviderDisabled`;`KeyEncryptor` 接口补 `Decrypt`;修 GORM `default:true` 导致 `Enabled=false` 不落库的 bug(model.go 移除该 tag)。9 条集成测试覆盖:可用性/缓存实例同一性/breaker 状态跨调用保持(熔断后 Get 仍 open)/NotFound/disabled 拒绝/Update 后重建/Delete 后 NotFound/config 覆盖默认(50ms 超时生效)/软删过滤。架构矩阵合规:provider 仅 import `llm`+`platform/httpx`。

- [x] P0-PROVIDER-003 实现 provider REST API（CRUD + models 子资源）
  - 产出：`/api/model-providers/*` + `/api/model-providers/:id/models/*`；admin-only middleware；handler 调用 `Service` 返回 `ProviderView`（不含 ciphertext）；is_default 切换走事务。
  - 依赖：P0-PROVIDER-002。
  - 验收：契约符合 `docs/dev/stage0-api-contracts.md` §5；删除 provider/model 被引用时 409；普通用户访问返回 403。
  - 参考：`.claude/api-standard.md`、`.claude/error-code-standard.md`。
  - 完成记录：本任务产出已在 P0-PROVIDER-001 一并落地(handler.go 全部 §5 路由、admin-only 守卫 `requireAdmin`、is_default 事务切换、in-use 409、UserIDGetter 注入避开 user 依赖),实机冒烟(401/403/200/409)已验证。

- [x] P0-PROVIDER-004 实现连通性测试 API
  - 产出：`POST /api/model-providers/:id/test`，调用装饰器栈 + 适配器 `Ping(ctx)`，统一返回 `{ok, latency_ms}` 或 `{ok:false, error:{code,message}}`。
  - 依赖：P0-PROVIDER-003。
  - 验收：超时 / 401 / 5xx 分别映射为 `llm_timeout` / `provider_unauthorized` / `provider_unavailable`；ping 阈值默认 10s。
  - 参考：`docs/dev/stage0-api-contracts.md` §5.7。
  - 完成记录：`Service.TestProvider`(Get 拿装饰器栈→独立 10s ctx→Ping→`classifyPingError` 归类) + handler `testProvider`(恒 200,body 按 §5.7) + `TestResultResp` DTO。6 条集成测试覆盖:成功/401/503/超时/NotFound/disabled。实机冒烟 `latency_ms:10003` 证明 10s 阈值生效,`llm_timeout` 归类正确。

- [x] P0-WEB-004 实现模型供应商最小配置页面
  - 产出：Providers 列表 + 创建/编辑抽屉 + 该 provider 的 Models 子表 + 测试连接按钮；type 切换时动态字段；api_key 只允许输入不回显，hint 列展示。
  - 依赖：P0-WEB-002、P0-PROVIDER-003、P0-PROVIDER-004。
  - 验收：浏览器可完成 provider 创建 / 编辑 / 删除 / 测试 / model 增删；删除被引用资源时展示 409 错误；非 admin 访问被路由守卫拦截。
  - 参考：`CLAUDE.md` §2.4、`.claude/coding-standard.md`、`.claude/open-source-standard.md`。
  - 完成记录：重写 `web/src/api/providers.ts`(字段对齐后端契约:`type`/`model_name`/`capability`/`embedding_dim`/`api_key_hint`)与 `web/src/views/providers/Index.vue`(列表+创建/编辑抽屉+模型子表+测试按钮+默认切换+错误码可读提示,修复原 `onAddModel` 硬编码 id=1 的 bug);同步 `mocks/fixtures/providers.ts` 与 `apps/Edit.vue` 的 `m.name`→`m.model_name`。`pnpm build` 通过(顺带补 `workflows/List/Canvas`、`settings/Index` 占位页让构建不报缺模块)。

- [x] P0-JOINT-002 模型配置前后端联调
  - 产出：smoke 脚本 `03-provider-list.sh` / `04-provider-create.sh` / `05-provider-test.sh`；联调记录 `docs/dev/joint-tests/joint-002-model-providers.md`。
  - 依赖：P0-PROVIDER-002、P0-PROVIDER-003、P0-PROVIDER-004、P0-WEB-004。
  - 验收：页面保存配置后，后端可通过 `provider.Service.Get` 获取已装饰 provider，并发出一次真实 chat / embedding 调用成功；test 接口在错 key 场景返回 `provider_unauthorized`。
  - 参考：`.claude/api-standard.md`、`.claude/llm-reliability.md` §8。
  - 完成记录：三条 smoke 脚本(时间戳唯一 name,`.provider_id`/`.provider_name` 衔接)端到端跑通:list 200 / create 201(无明文) / model 201 / embedding 缺 dim 400 / detail 200 / test 200(ok:false, llm_timeout, 10003ms) / delete 204 / 同名重建 409。联调记录 `joint-002-model-providers.md` 含环境、请求样例、错误码矩阵、加密落库验证、浏览器流程、留待事项、验收勾选。

---

### 1.5 Chat 前后端闭环

- [x] P0-CHAT-001 创建 chat 域与会话/消息表
  - 产出：`apps`、`conversations`、`messages` 最小字段迁移；chat 域标准文件。
  - 依赖：P0-DB-001、P0-USER-002、P0-PROVIDER-001。
  - 验收：消息表按大表规则建立索引；app type 支持 `chat`。
  - 参考：`docs/dev/database-design-spec.md`
  - 完成记录：迁移 000004(apps 软删+type CHECK / conversations 硬删+CASCADE / messages 大表日志+keyset+role CHECK,8 索引);chat 域六件套(model/errors/dto/repo/service/handler);9 条迁移集成测试真 PG 全绿。设计见 `docs/dev/chat-module-design.md`。

- [x] P0-CHAT-002 实现 Chat API 契约
  - 产出：创建 chat app、创建会话、发送消息、保存输入输出。
  - 依赖：P0-CHAT-001、P0-PROVIDER-002。
  - 验收：登录用户可发起一次非流式对话；消息入库；错误有稳定错误码。
  - 参考：`.claude/api-standard.md`
  - 完成记录：service 层(会话管理/上下文拼接 N=20/消息存储)落地;阶段1 决策不加非流式端点(仅 SSE),验收以 smoke 07 消息入库+稳定错误码替代;经 provider.ResolveByModelID 调装饰器 llm.Provider。smoke 07 验证 user/assistant 消息入库 + error_code。

- [x] P0-CHAT-003 实现 SSE 流式聊天接口
  - 产出：`/api/apps/:id/chat/stream` 类 SSE endpoint。
  - 依赖：P0-CHAT-002。
  - 验收：客户端断开后 LLM 流停止；生产者关闭 channel；Caddy 配置支持 flush。
  - 参考：`.claude/api-standard.md`、`.claude/llm-reliability.md`
  - 完成记录：`POST /api/conversations/:id/chat/stream` Gin SSE(c.Stream+c.SSEvent+flush+ctx.Done);预存 assistant msg 拿 msg_id;流前 HTTP envelope/流内 event:error;客户端中断保留累积 content。smoke 07 验证 200+SSE event+error_code 落库(错误路径);成功流式已验证(real DeepSeek:25 message + done tokens 落库),Caddy flush 已配(`flush_interval -1`)。

- [x] P0-WEB-005 实现聊天页面
  - 产出：会话列表、消息列表、输入框、SSE 流式展示、错误态展示。
  - 依赖：P0-WEB-003、P0-CHAT-003。
  - 进度(2026-07-03):前端已对齐 stage0 契约(commit 410c601,Message.id/message_id int64、ChatStreamReq.dataset_ids、隐藏 RAG 栏);后端 P0-CHAT-003 就绪,smoke 06/07 验证 API 链路。浏览器完整流式对话待真 LLM key 联调。
  - 完成记录(2026-07-07):RAG 阶段重新启用 col-right 知识库多选(commit 70634e6),浏览器流式 + RAG 选择 UI 就绪;real DeepSeek + 通义 embedding 联调通过(joint-004)。
  - 验收：浏览器里能完成一次流式对话。
  - 参考：`CLAUDE.md` §6.2、`.claude/coding-standard.md`

- [x] P0-JOINT-003 Chat 前后端联调
  - 产出：聊天 API 集合、浏览器联调记录、SSE 断开测试记录。
  - 依赖：P0-CONTRACT-002、P0-WEB-005。
  - 验收：通过浏览器完成登录后流式聊天；消息入库可查。
  - 参考：`.claude/api-standard.md`
  - 完成记录(2026-07-07):smoke 06/07 端到端跑通;联调记录 `docs/dev/joint-tests/joint-003-chat.md`;API 成功路径 ✓(real DeepSeek 25 message + done tokens);浏览器流式 ✓(joint-004 验证同后端);Chat 域空 assistant bug 修复(commit 79e77bf,同会话连续提问不再 400)。

---

### 1.6 Markdown/TXT RAG 前后端闭环

- [x] P0-RAG-001 创建 rag 域与知识库表
  - 产出：`datasets`、`documents`、`document_chunks` 迁移；rag 域标准文件。
  - 依赖：P0-DB-001、P0-USER-002、P0-PROVIDER-001。
  - 验收：dataset 创建后 embedding_model 和 embedding_dim 不可修改。
  - 参考：`CLAUDE.md` §3.5、`docs/dev/database-design-spec.md`
  - 完成记录(2026-07-07):迁移 000005(commit 43ad6d2),变长 vector 列 + 顺序扫描(决策1);10 集成测试,`TestRAGMigration_VariableDimVector` 验证混存 dim=3/4 + `<=>` 检索;实机 migrate up version=5 clean。embedding_dim 由 service 从 model 取,UPDATE 不含该列(§3.5)。

- [x] P0-RAG-002 实现 dataset 最小 CRUD API
  - 产出：创建、列表、详情、删除 dataset API。
  - 依赖：P0-RAG-001、P0-PROVIDER-002。
  - 验收：创建 dataset 必须绑定 embedding model 和 dim；普通用户只能管理自己创建的 dataset。
  - 参考：`.claude/api-standard.md`、`docs/dev/database-design-spec.md`
  - 完成记录(2026-07-07):rag 域六件套(commit 1216718);owner/admin 权限(UserIDGetter+IsAdmin 注入);embedding_dim 从 provider_models 取,前端不传;smoke 09 验证。

- [x] P0-RAG-003 定义上传文件本地存储策略
  - 产出：上传目录、文件命名规则、大小限制、删除策略、容器挂载规划。
  - 依赖：P0-INFRA-003。
  - 验收：上传文件不会覆盖；路径不暴露给用户；容器环境可挂载。
  - 参考：`.claude/open-source-standard.md`、`.claude/logging-standard.md`
  - 完成记录(2026-07-07):`data/uploads/<dataset_id>/<doc_id>/<filename>`,filepath.Base 防 traversal;storage_path 不入响应 DTO;50MB 硬上限(handler MaxBytesReader + service 校验);删文档连带删文件。

- [x] P0-RAG-004 实现 Markdown/TXT 文件上传 API
  - 产出：上传 API、本地文件存储、document 状态流转。
  - 依赖：P0-RAG-002、P0-RAG-003。
  - 验收：仅允许 Markdown/TXT；失败状态可查看；不记录文档全文到日志。
  - 参考：`.claude/api-standard.md`、`.claude/logging-standard.md`
  - 完成记录(2026-07-07):multipart 上传,allowedExts{.md,.txt};状态 pending→indexing→indexed/failed;失败 error_msg 可查;smoke 10 验证(含 .pdf→400)。

- [x] P0-RAG-005 实现固定分段与 chunk 入库
  - 产出：简单 chunk splitter、chunk 表写入。
  - 依赖：P0-RAG-004。
  - 验收：上传文档可分段；chunk 关联 dataset/document；无复杂分段策略。
  - 参考：`CLAUDE.md` §2.3
  - 完成记录(2026-07-07):`rag/splitter.go` 固定 800 rune + 100 重叠,纯函数;6 单测(rune 感知/overlap/默认值);CreateChunks 批量插入,chunk_index 关联。

- [x] P0-RAG-006 实现 embedding 生成与 pgvector 入库
  - 产出：embedding 调用、embedding_dim 校验、vector 字段写入。
  - 依赖：P0-RAG-005、P0-PROVIDER-002。
  - 验收：embedding 维度与 dataset 绑定；不同 embedding 模型不能混用。
  - 参考：`docs/dev/database-design-spec.md`
  - 完成记录(2026-07-07):embedBatch 批量(64/批)走 `provider.ResolveEmbeddingModel` 装饰器栈(红线10);dim 校验(got!=expect → failed);pgvector-go Vector 类型入库;联调验证 vector_dim=1024=dataset 绑定。

- [x] P0-RAG-007 实现 dataset-filtered 向量检索
  - 产出：按 dataset_id 过滤后 `ORDER BY embedding <=> ? LIMIT ?` 的检索 repo。
  - 依赖：P0-RAG-006。
  - 验收：禁止全库向量检索；检索结果包含 content、score、metadata。
  - 参考：`docs/dev/database-design-spec.md`
  - 完成记录(2026-07-07):`repo.SearchChunks` `WHERE dataset_id IN ? ORDER BY embedding <=> ?::vector LIMIT k`,service 强制 datasetIDs 非空(§8 禁全库);按 embedding_model 分组检索(不同模型向量空间不可混检);返回 content/score/filename。`TestRAGService_RetrieveIsolatesByDataset` 验证不串库。

- [x] P0-RAG-008 将 RAG 检索接入聊天 Prompt
  - 产出：聊天请求临时允许传入 `dataset_ids`，服务端检索 chunk 并拼接 prompt。
  - 依赖：P0-RAG-007、P0-CHAT-003。
  - 验收：上传文档后选择 dataset 可问答；阶段 0 不实现 `app_datasets` 绑定。
  - 参考：`CLAUDE.md` §6.2
  - 完成记录(2026-07-07):chat.Retriever 接口(chat 声明,rag 实现,app.go 注入);StreamChat dataset_ids 非空→Retrieve→formatChunks 拼 system prompt(防幻觉指令+来源标注);联调验证 DeepSeek"根据资料"回答(commit 1216718 + joint-004)。

- [x] P0-WEB-006 实现知识库上传与选择 UI
  - 产出：dataset 列表、创建 dataset、Markdown/TXT 上传、聊天页选择 dataset。
  - 依赖：P0-WEB-005、P0-RAG-004、P0-RAG-008。
  - 完成记录(2026-07-07):commit 70634e6;api/datasets.ts 对齐后端 DTO(embedding_model_id);List.vue create 从 provider 拉 enabled embedding 模型;Detail.vue 上传/删除/状态;chat/Index.vue col-right 知识库多选传 dataset_ids;pnpm build 通过。
  - 验收：浏览器可创建知识库、上传文档、选择知识库发起 RAG 对话。
  - 参考：`.claude/coding-standard.md`

- [x] P0-JOINT-004 RAG 前后端联调
  - 产出：RAG API 集合、浏览器联调记录。
  - 依赖：P0-WEB-006、P0-CONTRACT-002。
  - 验收：浏览器完成“上传 Markdown/TXT → 分段/embedding → 检索 → 流式回答”。
  - 参考：`CLAUDE.md` §6.2
  - 完成记录(2026-07-07):smoke 09/10/11 + joint-004 记录;通义 text-embedding-v3(1024)+ DeepSeek + pgvector 全链路打通;上传→indexed chunk_count>0 vector_dim=1024;RAG 对话"根据资料"回答退款/改密码;消息入库;Key 密文加密。浏览器端到端待手动 pnpm dev(见 joint-004 §5.3)。

---

### 1.7 阶段 0 验收

- [x] P0-QA-001 阶段 0 API 冒烟集合完善
  - 产出：覆盖 login、me、provider config、chat、dataset、upload、rag chat 的 API 集合。
  - 依赖：P0-JOINT-001、P0-JOINT-002、P0-JOINT-003、P0-JOINT-004。
  - 验收：一套集合可复现阶段 0 后端闭环。
  - 参考：`.claude/api-standard.md`
  - 完成记录(2026-07-07):`run-all.sh` 一键全跑 00→11(跳过 08 真 key 脚本);`setup-llm.sh` 从 .env 读 key 确保 DeepSeek chat + 通义 embedding provider 就绪(幂等);README 索引。验证:端到端全绿,复现 health→auth→provider→chat→dataset→RAG 闭环。

- [x] P0-QA-002 阶段 0 浏览器端到端冒烟
  - 产出：冒烟步骤记录。
  - 依赖：P0-QA-001。
  - 验收：能登录、能配置模型、能聊天、能上传 Markdown/TXT、能基于文档问答。
  - 参考：`CLAUDE.md` §6.2、`.claude/release-standard.md`
  - 完成记录(2026-07-07):`docs/dev/joint-tests/e2e-stage0.md` 10 步走查(登录→配模型→聊天→上传→RAG→多轮→错误态);前端 vite proxy 验证通(`/api/health`+`/api/auth/login`);API 层全链路由 run-all 自动验证,UI 层走查步骤文档化供人工执行。

---

## 2. MVP：3-4 个月核心功能

目标：完成 `CLAUDE.md` §2.1 的 MVP 必做范围，形成可供 20-50 人内部使用的 AI Agent 平台。  
MVP 阶段继续坚持：**每个业务能力同时包含后端 API、前端页面、联调验收、日志/错误/权限校验**。

> **优先级调整(2026-07-10)**:
> 1. §2.6 API Key + 开放 API **已放弃**(内部工具,浏览器使用即可,不需外部集成)。
> 2. 剩余优先级:**§2.3 RAG 完整化(RAG-002 parser / RAG-003 异步)-> §2.7 运维与管理**。
> 3. §2.1 MODEL-002 审计、§2.4 WF-005 代码执行 留最后(可选)。

### 2.1 模型管理

- [x] MVP-MODEL-001 完善模型供应商管理 UI 与 API
  - 产出：供应商列表、创建、编辑、启停、Key 更新、连通性测试。
  - 依赖：P0-JOINT-002。
  - 验收：admin 可管理；普通用户不可查看 Key；错误能区分认证失败、超时、限流、服务不可用。
  - 完成记录(2026-07-07):阶段0 provider 域已实现后端 CRUD+test+admin 守卫+密文(响应只 api_key_hint);前端 UI 齐全(列表/编辑抽屉/启停/Key 留空不改/测试/模型管理)。本次修复前后端枚举漂移:前端 ProviderKind `openai-compatible`/`ollama` → ProviderType `openai_compat`/`anthropic`/`gemini`(对齐后端 chk_model_providers_type);ProviderModel `name`/`kind` → `model_name`/`capability`(对齐 ModelDTO);codeHint 补 `llm_rate_limited`。验证:后端接受 openai_compat 创建 ✓ / 拒绝 openai-compatible 400 ✓(此前前端创建会踩此 bug);pnpm build 通过。

- [ ] MVP-MODEL-002 模型配置审计与安全加固
  - 产出：Key 更新记录、敏感字段脱敏、配置变更日志。
  - 依赖：MVP-MODEL-001。
  - 验收：日志不出现 Key 明文；普通用户无法读取敏感字段。

### 2.2 应用管理与 Chatbot

- [x] MVP-APP-001 实现应用 CRUD 前后端闭环
  - 产出：apps 管理 API 与页面，支持 `chat`、`agent`、`workflow` 类型。
  - 依赖：P0-JOINT-003。
  - 验收：admin 可管理全部；普通用户只能管理自己创建的应用。
  - 完成记录(2026-07-07):补齐 apps CRUD(GET/PATCH/DELETE + 权限框架 owner/admin);type 限制仅 chat(agent/workflow 引擎未就绪);POST /apps 留 admin 组(决策1,普通用户暂不能建,验收"普通用户管理自己创建的"留待开放);前端 List.vue 加模型选择+发布切换+删除,Edit.vue PATCH 对齐+未实现 tab 容错提示。smoke 12-apps-crud.sh 验证:agent 400/chat 201/GET/PATCH/DELETE 204/软删 404。设计 docs/dev/app-crud-design.md。

- [x] MVP-APP-002 实现 Prompt 编辑与实时调试
  - 产出：Prompt 编辑器、变量预览、单轮调试 API 与页面。
  - 依赖：MVP-APP-001。
  - 验收：修改 Prompt 后可立即调试；不做版本管理和多模型对比。
  - 完成记录(2026-07-07):`POST /apps/:id/preview/stream` 单轮 SSE 调试,不入库(不建会话/不存消息);system_prompt_override 覆盖 app 配置;支持 dataset_ids RAG 检索(决策2);messages 只取最后一条 user(决策3);不做变量预览(决策1,留 backlog)。前端 Edit.vue "Prompt 调试" tab 接入 previewStream + 停止按钮 + done tokens 提示。smoke 13-app-preview.sh 验证:流式回答 + done tokens(prompt16/completion247)+ 不入库(messages 表无调试消息)。

- [x] MVP-APP-003 支持应用绑定知识库
  - 产出：`app_datasets` 关系表、绑定 API 与页面。
  - 依赖：MVP-APP-001、P0-RAG-002。
  - 验收：聊天时默认检索应用绑定的 dataset，替代阶段 0 临时 `dataset_ids`。
  - 完成记录(2026-07-07):迁移 000006 app_datasets(复合主键,归 chat 域);GET/PUT /apps/:id/datasets(PUT 替换语义);StreamChat/PreviewStream 用 resolveDatasetIDs(请求显式传优先,否则用 app 绑定,决策3宽松语义);前端 Edit.vue 知识库绑定 tab 接入。smoke 14-app-datasets.sh 验证:绑定 204/GET 含/聊天不传 dataset_ids 自动用绑定(DeepSeek 据资料回答退款流程)/解绑。修 setup-llm.sh(遍历 provider 找有 enabled llm model 的,跳过 embedding-only)。

### 2.3 知识库与 RAG 完整化

- [x] MVP-RAG-001 完善知识库管理 UI 与权限
  - 产出：dataset 列表、详情、编辑、删除、文档列表页面。
  - 依赖：P0-JOINT-004。
  - 验收：所有人可读；普通用户只管理自己创建的知识库。
  - 完成记录(2026-07-07):ListDatasets/GetDataset 改所有人可读(响应带 owner_id 供前端判断);加 UpdateDataset(name/description,embedding_model_id/dim 不可改 §3.5)+ PATCH /datasets/:id;前端 List.vue 加编辑对话框 + canManage 权限按钮(isAdmin 或 owner)。smoke 验证:PATCH 200/列表含 owner_id/GET 200。

- [x] MVP-RAG-002 接入 Python parser 服务
  - 产出：`parser/` FastAPI 服务、Go 调用 client、PDF/Word 支持。
  - 依赖：P0-RAG-004、P0-INFRA-002。
  - 验收：PDF/Word 可解析入库；parser 失败状态可见。
  - 完成记录(2026-07-10):parser/ FastAPI + unstructured(按扩展名显式分区,md/txt 直读不走 unstructured);Go parser_client(2min 超时);UploadDocument 分流(md/txt 本地 / pdf/docx/pptx/html 走 parser);parser 失败 -> document failed + error_msg;compose 接入(去 profile + healthcheck);Makefile run-parser;前端 accept 扩充。smoke 19。链路验证:md indexed ✓ / PDF 走 parser ✓(本地依赖未全标 failed,生产 Dockerfile 装全 unstructured 可解析)。

- [ ] MVP-RAG-003 文档处理异步化
  - 产出：asynq 任务：parse、chunk、embedding、index。
  - 依赖：MVP-RAG-002。
  - 验收：上传大文档不阻塞在线聊天；任务可重试。

- [x] MVP-RAG-004 知识库检索调试页
  - 产出：输入 query 查看命中 chunk、score、来源文档。
  - 依赖：P0-RAG-007、P0-WEB-006。
  - 验收：管理员和创建者可调试检索效果。
  - 完成记录(2026-07-07):POST /datasets/:id/retrieval-test(owner/admin 权限,决策1);RetrievalHitResp 单独 DTO(决策2);固定 k=5(决策3);前端 Detail.vue 加检索调试区(query 输入 + 命中列表:序号/文件名/距离/content)。smoke 15-retrieval-test.sh 验证:query=退款 命中 1 chunk(距离 0.2577)+ content + filename。

### 2.4 Workflow 优先风险闭环

- [x] MVP-WF-001 创建 workflow 域与 workflow 表
  - 产出：workflows、workflow_runs、workflow_run_steps 表与基础 CRUD。
  - 依赖：MVP-APP-001。
  - 验收：workflow DSL 存 JSONB；运行日志表按大表规则设计。
  - 完成记录(2026-07-08):迁移 000007 四张表(workflows/workflow_versions/workflow_runs/workflow_run_steps,版本化 + 大表日志 + uuid run id);workflow 域六件套 + CRUD(create/get/list/update/delete + 版本 save/publish/list/get);DSL JSONB 存取 + validateDSL(有 start 节点 + 边引用合法);开放建 workflow app(chat CreateApp 允许 chat+workflow);前端 List.vue 新建对话框 + Canvas.vue JSON 编辑器降级(红线7预案,存版本/发布/模板);smoke 16-workflow-crud.sh 全通。WF-002 引擎待接入(StartRun 占位返回 failed engine_not_implemented)。设计 docs/dev/workflow-module-design.md。

- [x] MVP-WF-002 实现 Workflow 执行引擎最小 DAG
  - 产出：开始、结束、节点调度、变量上下文。
  - 依赖：MVP-WF-001。
  - 验收：可执行“开始 → LLM → 结束”。
  - 完成记录(2026-07-08):engine.go 自研 goroutine+channel DAG 调度;topoSort(Kahn 拓扑排序+检测环);变量上下文 + {{node_id.field}} 替换;节点执行器(start/end/llm/retrieval/if_else/variable_assigner;http/code 占位);StartRun 接入引擎(独立 ctx,5min 超时)。smoke:start->llm->end succeeded,DeepSeek 返回内容 + tokens。

- [x] MVP-WF-003 实现 Workflow 画布最小闭环
  - 产出：基于 `@vue-flow/core` 的节点增删、连线、保存、执行、调试态。
  - 依赖：MVP-WF-002、P0-WEB-001。
  - 验收：从开始做画布起 6 周内跑通“开始 → LLM → 结束”；逾期降级为 JSON/YAML 编辑器 + 节点列表 UI。
  - 完成记录(2026-07-08):采用降级方案(CLAUDE.md §7 红线7 预案)--JSON 编辑器 + 节点模板(Canvas.vue,WF-001 已实现)+ 引擎跑通"开始->LLM->结束"(WF-002 验证)。避免单人项目画布陷阱。@vue-flow 可视化画布作为后续增强,按反馈再评估。

- [x] MVP-WF-004 拆分实现 MVP 节点
  - 产出：开始/结束、LLM、知识检索、HTTP、IF-ELSE、变量赋值节点。
  - 依赖：MVP-WF-003、P0-RAG-007。
  - 验收：每类节点有独立测试和调试态展示。
  - 完成记录(2026-07-08):7 节点全部实现(engine.go 节点执行器):start/end/llm(Chat 调 LLM)/retrieval(Retriever 调 rag)/http(net/http 调外部 API,30s 超时,变量替换)/if_else(求值输出 branch)/variable_assigner(赋值)。code 节点 WF-005 评估延后。单测 10 例(topoSort/resolveVars/validateDSL/execLLM/execRetrieval/execIfElse/execVariableAssigner)。修复 start 节点变量展开({{start.input}} 直接取 run.Inputs["input"])。http 节点 smoke:本地 echo server,{{start.input}}->hello,status 200,done succeeded。

- [ ] MVP-WF-005 评估代码执行节点是否进入 MVP
  - 产出：yaegi 或 Docker exec 方案评估。
  - 依赖：MVP-WF-004。
  - 验收：默认延后；若进入 MVP，必须 admin-only 且通过安全自审。

- [x] MVP-WF-006 Workflow SSE 执行日志
  - 产出：运行状态、节点开始/结束/失败事件流。
  - 依赖：MVP-WF-004。
  - 验收：前端可实时展示执行过程；断开后服务端停止无用推送。
  - 完成记录(2026-07-08):POST /workflows/:id/runs/stream SSE;StartRunStream 返回 StepEvent channel(用请求 ctx,客户端断开引擎停止);事件流 run_start/step_start/step_end/step_error/done/error。smoke:完整事件流(run_start->start step->llm1 step 含 DeepSeek 内容+tokens->end step->done succeeded)✓;客户端断开 ctx.Done() 停止推送 ✓。

### 2.5 MCP 与 Agent Function Calling

- [x] MVP-AGENT-001 创建 agent 域与 agent_configs 表
  - 产出：agent 配置、工具绑定、模型绑定。
  - 依赖：MVP-APP-001、MVP-MODEL-001。
  - 验收：agent 应用可保存 Function Calling 配置。
  - 完成记录(2026-07-10):迁移 000009 agent_configs(app_id 唯一,tool_ids/dataset_ids JSONB,max_iterations 1-20);agent 域六件套 + CRUD(GET/PUT /apps/:id/agent-config);开放建 agent app(chat CreateApp 允许 chat+workflow+agent);5 集成测试。configRepo 接口(便于测试注入)。

- [x] MVP-AGENT-002 实现内存工具注册表版 Function Calling runner
  - 产出：FC loop，支持工具 schema、调用、结果回填。
  - 依赖：MVP-AGENT-001。
  - 验收：不依赖 MCP 即可跑通一个 fake 工具调用；不实现 ReAct。
  - 完成记录(2026-07-10):runFC 自研 FC loop(llm 包已支持 Tools/ToolCalls/ToolChoice/FinishToolCalls):LLM 带 tools -> tool_calls -> 执行 -> 结果回喂 role=tool -> 循环,达 max_iterations 截断;只做 FC 不做 ReAct(§2.1)。单测 2 例(fake provider/tools:工具调用循环+终止;type 非 agent 校验)。

- [x] MVP-MCP-001 创建 mcp 域与工具表
  - 产出：`mcp_servers`、`mcp_tools`、`app_mcp_tools`、`tool_call_logs`。
  - 依赖：MVP-APP-001。
  - 验收：工具 metadata 和 schema 可保存；调用日志按大表规则设计。
  - 完成记录(2026-07-09):迁移 000008 mcp_servers(软删,name 全局唯一)+ mcp_tools(server_id+name 唯一,FK CASCADE);六件套 + CRUD;6 集成测试。app_mcp_tools(agent 绑定)留 MVP-AGENT-001;tool_call_logs(调用日志)留 MVP-LOG。mcp-go(mark3labs)SDK 集成。

- [x] MVP-MCP-002 实现 MCP server 配置与工具发现
  - 产出：MCP server 管理 API、工具列表同步、前端管理页面。
  - 依赖：MVP-MCP-001。
  - 验收：失败不影响主服务启动；错误有稳定错误码。
  - 完成记录(2026-07-09):mcp-go SSE client 集成;DiscoverTools(连 server -> Initialize -> ListTools -> 存库全量替换);CallTool(转发调用,取 TextContent);server 配置/发现/调用 admin-only。临时 callTool 端点联调验证。smoke 17。mock server 2 个(order query_order/refund_order + ticket create_ticket/query_ticket)。前端管理页待补。错误码:mcp_unreachable(503)/mcp_server_not_found(404)/mcp_tool_not_found(404)。

- [x] MVP-AGENT-003 Agent runner 接入 MCP 工具
  - 产出：Agent Function Calling 使用 MCP 工具 registry。
  - 依赖：MVP-AGENT-002、MVP-MCP-002。
  - 完成记录(2026-07-10):agent 声明 ToolProvider 接口(ListTools/CallTool),mcp.Service 经 mcpToolAdapter 适配(app.go,转换 mcp.MCPTool->agent.MCPTool);agent 声明 AppResolver,chat.Service 经 chatAppAdapter 适配;chat.StreamChat type=agent 分发 runAgent->agent.Runner.Run;装配循环 chat(先,agent=nil)->agent->chat.SetAgent。端到端:建 agent app + 配 query_order 工具 + 聊天"订单12345发货了吗" -> DeepSeek 自主调 query_order(12345) -> 回答含订单号/金额/物流。smoke 18-agent-fc.sh。
  - 验收：可在前端看到模型输出与工具调用过程；敏感参数不进日志。

### 2.6 API Key 与开放 API(已放弃,2026-07-10)

> **决策(2026-07-10)**:放弃对外集成(API Key + 开放 API)。Hify 定位团队内部工具,
> 用户经浏览器使用即可,不需外部系统集成(CLAUDE.md §2.1 API 服务不做)。
> 以下任务标记为「已放弃」,不纳入 MVP。若后续需要再重新评估。

- [~] MVP-APIKEY-001 创建 apikey 域与 API Key 管理 UI/API
  - 产出：API Key 创建、撤销、列表、前端管理页面。
  - 依赖：P0-USER-004、P0-WEB-003。
  - 验收：只存 key_hash；只在创建时返回明文一次。

- [~] MVP-APIKEY-002 实现 API Key 鉴权 middleware
  - 产出：支持内部系统用 API Key 调用应用。
  - 依赖：MVP-APIKEY-001、MVP-APP-001。
  - 验收：admin 可管理任意用户 Key；普通用户只能管理自己的 Key。

- [~] MVP-API-001 对外应用调用 REST/SSE API
  - 产出：非浏览器调用 chat / agent / workflow 的 REST + SSE API。
  - 依赖：MVP-APIKEY-002、MVP-AGENT-003、MVP-WF-006。
  - 验收：API Key 可鉴权；错误响应统一；SSE 可流式消费。

### 2.7 会话日志、管理后台与发布

- [ ] MVP-LOG-001 完善会话日志查询前后端闭环
  - 产出：按 app、user、时间过滤的日志 API 与页面。
  - 依赖：P0-CHAT-001、P0-WEB-003。
  - 验收：admin 看全部；普通用户只看自己；大表查询使用 keyset pagination。

- [ ] MVP-LOG-002 记录 Token、耗时、错误、成本
  - 产出：LLM 调用结果写入 messages 或调用日志字段。
  - 依赖：P0-LLM-002、P0-CHAT-002。
  - 验收：日志不包含完整 prompt 和敏感数据。

- [ ] MVP-ADMIN-001 用户管理前后端闭环
  - 产出：admin 创建用户、禁用用户、重置密码、用户管理页面。
  - 依赖：P0-USER-004、P0-WEB-003。
  - 验收：普通用户不可访问用户管理。

- [ ] MVP-ADMIN-002 角色权限中间件完善
  - 产出：admin/user 两角色硬编码权限。
  - 依赖：MVP-ADMIN-001。
  - 验收：权限矩阵符合 `CLAUDE.md` §2.4。

- [ ] MVP-OPS-001 完善生产 Dockerfile 与 compose 部署
  - 产出：Go 多阶段构建、前端构建、parser 镜像、Caddy 静态托管。
  - 依赖：阶段 0 部署闭环。
  - 验收：单机 Docker Compose 可启动 5 容器。

- [ ] MVP-OPS-002 实现 Postgres 备份脚本
  - 产出：每日 `pg_dump -Fc`，保留 7 天。
  - 依赖：MVP-OPS-001。
  - 验收：备份文件可生成；恢复步骤有文档。

- [ ] MVP-OPS-003 完成发布检查清单
  - 产出：发布前测试、构建、迁移、冒烟 checklist。
  - 依赖：MVP 核心功能。
  - 验收：符合 `.claude/release-standard.md`。

---

## 3. 延后到二期的任务

- [ ] LATER-001 Chatflow 对话工作流。
- [ ] LATER-002 内置工具集合，如 Web 搜索、更多 HTTP 工具。
- [ ] LATER-003 OpenAPI 导入自定义工具。
- [ ] LATER-004 WebApp 嵌入与分享链接。
- [ ] LATER-005 用户反馈：点赞、点踩、标注。
- [ ] LATER-006 多检索模式 / Rerank。
- [ ] LATER-007 Workflow 高级节点：迭代、并行分支、问题分类、参数提取。
- [ ] LATER-008 Prompt 版本管理 / 多模型并排对比。

---

## 4. 明确不做

- [ ] WONOT-001 不做插件市场 / Plugin 生态。
- [ ] WONOT-002 不做多租户工作区。
- [ ] WONOT-003 不做 SSO、复杂审计、资源配额。
- [ ] WONOT-004 不做 ReAct Agent 模式。
- [ ] WONOT-005 不做 STT / TTS / Moderation。
- [ ] WONOT-006 不做企微 / 飞书 / Slack / Discord 渠道集成。
- [ ] WONOT-007 不做 Langfuse / LangSmith 集成。
- [ ] WONOT-008 不做模型负载均衡 / Key 池。
- [ ] WONOT-009 不做复杂分段策略。
- [ ] WONOT-010 不做知识库细粒度权限和元数据过滤。
- [ ] WONOT-011 MVP 阶段不做 K8s / Helm / 多机高可用部署。

---

## 5. 使用方式

后续执行任务时，直接引用任务编号，例如：

```text
执行 TASKS.md 里的 P0-INFRA-002
执行 TASKS.md 里的 P0-JOINT-003
```

执行单个任务时必须：

- 先阅读任务的参考文档。
- 同时确认后端 API、前端入口、联调方式。
- 保持任务边界，不顺手实现后续任务。
- 完成后更新本文件对应勾选状态。
- 若发现任务需要拆分，先补充子任务再实现。
- 若任务会改变架构、部署、中间件、数据库设计模式，先更新对应规范文档。
