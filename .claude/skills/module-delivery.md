---
name: module-delivery
description: Hify 业务模块从 0 到联调验收的完整交付流程。当用户要开发一个新业务域（如 provider/chat/rag/agent/workflow）或一组前后端联动的功能时使用。覆盖咨询设计→数据模型→后端→前端→联调→验收六阶段,每步有产出物与验证方式,关键决策点等待用户确认,并内置真实踩坑注意事项。
---

# Hify 业务模块交付流程

> 本 Skill 把 2026-07 Provider 模块的交付经验沉淀为可复用流程。适用范围:一个**前后端联动的新业务域**或**一组功能闭环**(如 §1.4 模型供应商、§1.5 Chat、§1.6 RAG)。
>
> 不适用:纯文档修订、单 bug 修复、配置调整——这些直接做,不需要全流程。
>
> 上位约束:`CLAUDE.md`(宪法)、`TASKS.md` §0 全局约束、`.claude/architecture.md` + `code-organization.md`。本流程是它们的**执行节奏**,不覆盖具体编码规范。

---

## 流程总览

```
阶段1 咨询设计  →  阶段2 数据模型  →  阶段3 后端开发  →  阶段4 前端开发  →  阶段5 联调  →  阶段6 验收
   (对话)         (DDL+迁移)        (TDD)             (对齐契约)        (smoke+记录)    (勾选TASKS)
        ↑关键决策点↑        ↑关键决策点↑                              ↑关键决策点↑
```

每个阶段**必须**有产出物 + 验证方式;关键决策点**必须等待用户确认**再进入下一阶段(不要自行拍板架构选型、表结构、错误码语义这类难以回滚的决定)。

---

## 阶段 1:咨询设计(对话先行)

**目的**:在写任何代码前,把"做什么、不做什么、边界在哪、技术选型"问清楚。这一步省下的时间,是后面所有返工的数倍。

### 必须回答的问题(缺一不可)

1. **范围**:这个模块包含哪些子功能点?哪些明确**不做**(写进"不做清单",防止后续膨胀)?
2. **选型**:依赖的外部能力用什么方案?社区包还是自封装?为什么?(Provider 例:SDK + 薄适配层,而非自封装 HTTP)
3. **边界**:跨域依赖关系?哪些域可 import、哪些禁止?(对照 `architecture.md §12 import 矩阵`)
4. **任务拆分**:把模块拆成可独立验收的子任务(参考 `TASKS.md` 已有粒度),估算工作量。

### 产出物
- 一份设计 review 文档/对话纪要,覆盖:子功能清单、选型决策(含理由)、跨域边界、任务拆分表(编号 + 依赖 + 验收)。

### 验证方式
- 把设计摘要回贴给用户,**标注"等待用户确认"**的决策点逐条问:选型、表结构方向、是否拆表、加密方案、错误码语义等。
- 用户确认前不进入阶段 2。

### ⚠️ 注意事项(Provider 踩坑)
- **不要跳过咨询直接写代码**。Provider 模块曾在咨询阶段就发现"`stage0-api-contracts.md §5` 单表设计与 `database-design-spec.md` 拆表方向冲突",提前对齐省了回滚。
- **"只做主流 3-5 个"是合法约束**。Provider 选了 3 个适配器(OpenAI 兼容/Anthropic/Gemini)覆盖 7+ 厂商,而非逐家实现——这类"用协议数代替厂商数"的套利点要在咨询阶段明确。
- 咨询时把**每个厂商的请求/认证差异**列成速查表(如 Anthropic 的 system 在顶层、Gemini role 只有 user/model),避免编码时才查。

---

## 阶段 2:数据模型设计 + DDL/迁移

**目的**:数据模型是模块的骨架,改表结构代价高(迁移文件只追加不改历史)。这一步要把 DDL 显式摆出来确认,而非混在 review 里。

### 关键决策点(**等待用户确认**)
- 单表 vs 拆表(如 provider:账号表 + 模型表)
- 软删除 vs 硬删除(及软删后唯一约束是否仍占用)
- 唯一约束:全局唯一 vs 部分唯一(`WHERE deleted_at IS NULL`)
- 敏感字段存储:明文 / hash / 密文(密文用哪种算法、master key 从哪来)
- 外键 `ON DELETE` 语义(RESTRICT / CASCADE / SET NULL)
- `is_default` 类语义用部分唯一索引在 DB 层强制,还是靠 service 兜底

### 产出物
1. **DDL 草案**(显式列出 CREATE TABLE + 索引 + CHECK + 外键),对照 `database-design-spec.md §8` 的 14 项建表自检清单逐条过。
2. **迁移文件** `backend/migrations/000NNN_<desc>.{up,down}.sql`:
   - up:建表 + 索引 + 约束(用 `IF NOT EXISTS` 保证幂等)
   - down:反向删除(先删引用方,再删被引用方)
   - 文件头注释写清关键决策(为何全局唯一、为何部分索引)
3. **集成测试**(TDD):先写迁移测试(幂等 up/down/up、CHECK、唯一、FK、NOT NULL),watch RED(表不存在)→ 写迁移 → watch GREEN。约束类验收**必须打真 Postgres**,SQLite 不可靠。

### 验证方式
- DDL 草案贴给用户确认后再落迁移文件。
- `go test -tags=integration ./internal/... -run 'TestXxxMigration'` 全绿。
- 实机 `go run ./cmd/migrate up` 在 dev 库跑通,`migrate status` 显示 clean。

### ⚠️ 注意事项(Provider 踩坑)
- **GORM `default:true` 会吞零值布尔**。`Enabled bool gorm:"not null;default:true"` 在 `Create` 时若结构体值为 `false`,GORM 会走 DB 默认值(true),导致 disabled provider 落库后读回仍是 enabled。**解法**:移除 `default:true` tag,service 层总显式设值。(Provider 模块这个 bug 让 `TestGet_DisabledRejected` 失败,排查半小时。)
- **`golang-migrate` 的 `Force(0)` 在脏状态下报 "read down for version 0"**。集成测试重置 schema 用 `DROP SCHEMA public CASCADE; CREATE SCHEMA public;` 比 `Force(0)` 可靠。
- **迁移文件路径相对测试文件深度不同**:`internal/xxx_test.go` 用 `../migrations`,`internal/domain/xxx_test.go` 用 `../../migrations`。写测试时按实际层级算。
- **gobreaker v2 的 `IsExcluded` 语义**:非可重试错误(4xx)不计入熔断失败统计——这是 `IsExcluded` 返回 true 的含义,设计熔断测试时要据此算阈值。
- **不要在迁移里依赖运行时业务代码**;迁移脚本只含纯 SQL。

---

## 阶段 3:后端开发(TDD)

**目的**:按 `code-organization.md` 六件套落地域代码,业务逻辑用 TDD 驱动。

### 产出物(按依赖顺序)
1. **域六件套** `internal/<domain>/{model,errors,dto,repo,service,handler}.go`:
   - `model.go`:GORM 模型,仅域内用,绝不作 HTTP 响应
   - `errors.go`:域 sentinel 错误(`errors.New("<domain>: ...")`)
   - `dto.go`:`XxxReq`/`XxxResp` + `toXxxResp` 转换,`binding` tag 强制校验
   - `repo.go`:小写私有,CRUD + `gorm.ErrRecordNotFound` 翻译为本域 sentinel
   - `service.go`:业务编排,跨域依赖用**调用方声明的 interface** 注入
   - `handler.go`:路由 + 参数绑定 + `writeErr` 域错误→HTTP 映射
2. **组装根接线** `internal/app.go`(构造 service) + `internal/router.go`(注册路由 + 鉴权中间件)。
3. **测试**:
   - 纯函数(加解密、错误分类、配置解析)→ 单元测试(无 DB)
   - 业务逻辑(CRUD、事务、缓存)→ 集成测试(真 Postgres,`//go:build integration`)
   - 装饰器/有状态组件 → **mutation testing** 确认测试有效(人为写反实现,测试必须如期失败)

### 验证方式
- `go build ./...` + `go vet ./...` 通过
- `go test ./...`(单元)+ `go test ./... -tags=integration`(集成)全绿
- **架构矩阵自检**:`go list -deps ./internal/<domain>/ | grep Hify/backend/internal` 只出现允许的依赖(对照 `architecture.md §12`)
- 实机起后端,用 curl 打一遍 happy path + 主要错误码

### ⚠️ 注意事项(Provider 踩坑)
- **跨域 import 硬约束**。provider 域禁止 import user(矩阵 ❌),但 handler 需要"当前用户 ID"。**解法**:在 handler 声明 `UserIDGetter func(*gin.Context) (int64, bool)`,由 router.go(`app.go`/`router.go` 是组装根,可 import 任意域)传 `user.CurrentUserID` 注入。不要为了省事直接 import。
- **admin-only 中间件不能放 platform/middleware**(它禁 import user)。放 `internal/router.go` 的 `requireAdmin()`(组装根可 import user)。
- **接口在调用方声明,不在被调用方**。provider.Service 不 export `KeyEncryptor` 给别人实现;而是 provider 域**自己声明** `KeyEncryptor` 接口,由 `platform/crypto` 实现,`app.go` 注入。这样未来拆服务只动 app.go。
- **未就绪的依赖用 Noop 兜底,绝不降级到明文**。Provider 的 `NoopKeyEncryptor.Encrypt` 返回 `ErrEncryptionUnavailable`,保证加密包没接入时 Create 返回 503,而不是把明文落进 ciphertext 字段。
- **`in_use` 409 检查用注入的 `ReferenceChecker` 接口**。provider 域不读 apps/datasets 表(归属 chat/rag),通过接口反向询问;Noop 实现当前恒 false,待 chat/rag 接入。
- **TDD 对已有代码同样适用**。接手别人留下的代码时,若测试编译不过或潜在逻辑 bug,先修到"测试真验证行为"(用 mutation 确认),再继续。Provider 模块接手时 `retry_test.go` 编译失败 + `TestRetry_PrefersRetryAfterFrom429` 用自增前的计数判首帧导致 429 分支永不触发——这类"假绿"必须先修。
- **缓存类 service 要测"状态保持"**。Provider 的 `Service.Get` 缓存 Provider 实例,测试要验证"多次 Get 返回同一指针 → breaker 状态跨调用保持",而非只测 happy path。
- **不在事务内调外部 LLM/网络**(`code-organization.md §7`);事务边界只在 service 层。

---

## 阶段 4:前端开发(对齐契约)

**目的**:前端字段严格对齐后端 DTO,不漂移。

### 产出物
1. **API 封装** `web/src/api/<domain>.ts`:interface 字段、枚举值、路径**逐字对齐** `stage0-api-contracts.md` 与后端 `dto.go`。
2. **页面** `web/src/views/<domain>/...`:`<script setup>` + Element Plus,错误码用 `ApiError instanceof` 判断并给可读提示。
3. **路由 + 守卫**:`router/index.ts` 注册路由,`requiresAdmin` 类页面加 meta。
4. **mock fixture**(若有 MSW):同步字段名。

### 验证方式
- `pnpm build` 通过(`vue-tsc` 类型检查 + vite 构建)
- 浏览器手工冒烟 happy path + 主要错误态(403/409/400/503)
- **字段对齐自检**:grep 前端用的字段名,逐一对照后端 `dto.go` 的 `json` tag

### ⚠️ 注意事项(Provider 踩坑)
- **前后端字段漂移是最常见 bug**。Provider 前端原用 `kind`/`name`,后端是 `type`/`model_name`;枚举前端 `openai-compatible`/`ollama`,后端 `openai_compat`/`anthropic`/`gemini`(Ollama 走 openai_compat,不单列)。**解法**:写前端前先读后端 `dto.go` 和契约文档,字段名、枚举值、snake_case 逐字对齐。
- **硬编码 ID 是隐蔽 bug**。Provider 前端原 `onAddModel` 写死 `createProviderModel(1, ...)`,换 provider 就错。**解法**:详情抽屉打开时存 `detailProviderId`,所有子资源操作用它。
- **api_key 只输入不回显**。前端 `type="password"` + 编辑时 placeholder "留空则不修改";列表只展示 `api_key_hint`(`***`+末4位),绝不请求或展示密文。
- **错误码给可读前缀**。`/test` 失败时按 `provider_unauthorized`/`llm_timeout`/`provider_unavailable` 给不同中文前缀,而非裸抛 message。
- **路由引用的视图必须存在**,否则 `pnpm build` 报 TS2307。若某页面是后续任务,先建最小占位 `<el-empty>` 页,别让构建断裂。
- **列表响应结构**:后端返回 `{items:[...]}`(无 total/page),前端别假设有分页字段;若后端 later 加分页,再对齐。

---

## 阶段 5:前后端联调

**目的**:端到端验证,产出可复现的 smoke 集合 + 联调记录。

### 产出物
1. **smoke 脚本** `docs/dev/api-smoke/NN-<domain>-<action>.sh`:
   - 用 `lib.sh` 的 token 缓存,脚本间用 `.provider_id` 类文件衔接上下文
   - 用**时间戳唯一名**(`smoke-provider-$(date +%s)`)避免软删占用导致重跑失败
   - 每个 curl 用 `-w "HTTP %{http_code}\n"` 打状态码,断言写注释
2. **联调记录** `docs/dev/joint-tests/joint-NNN-<domain>.md`:环境、请求样例、错误码矩阵、加密/权限验证、浏览器流程、留待事项、验收勾选。

### 验证方式
- smoke 脚本从 `01-auth-login.sh` 起顺序跑通,无人工干预
- 联调记录里每个错误码都有"触发场景 + HTTP + code"一行
- 浏览器完成完整业务流程(创建→编辑→删除→错误态)

### ⚠️ 注意事项(Provider 踩坑)
- **容器 IP 会漂移**。`deployments/docker-compose.yml` 不映射 host 端口,postgres/redis 重启后内网 IP 变(172.18.0.2 → 172.18.0.3),缓存 IP 会让后端 `db.New` 报 connection refused、health 返回 `db:"unconfigured"`。**解法**:每次起后端前动态取 IP:
  ```bash
  PG_IP=$(docker inspect deployments-postgres-1 --format '{{(index .NetworkSettings.Networks "deployments_default").IPAddress}}')
  ```
- **`go run ./cmd/server` 会因源码变更重编译导致进程退出**。联调长跑先 `go build -o /tmp/hify-server ./cmd/server` 再跑二进制。
- **`nohup cmd &` 后用 `kill $!` 可能杀不掉子进程**(go run 的子进程)。用 `pgrep -f` 找实际 PID,或直接跑二进制。
- **token 缓存会随 JWT_SECRET 变更失效**。换 secret 后重跑 `01-auth-login.sh`。
- **软删后同名重建 409 是预期**,不是 bug——契约写明"软删后 name 仍占用"。smoke 脚本用时间戳名避免自踩。
- **`/test` 类接口的 latency_ms 可能很大**(重试 + 超时叠加),契约只要字段存在,不要断言上限。

---

## 阶段 6:验收 + 收尾

**目的**:勾选 TASKS.md,补完成记录,确保可回溯。

### 产出物
- `TASKS.md` 对应任务 `[ ]` → `[x]`,附"完成记录"行(关键产出、测试数、踩坑修复、留待项)
- `docs/dev/api-smoke/README.md` 索引新增脚本
- 必要时更新 `stage0-api-contracts.md` / `database-design-spec.md`(若实现中发现契约与设计偏离,先改文档再改代码)

### 验证方式(全绿才算交付完成)
- [ ] `go build ./...` + `go vet ./...` 通过
- [ ] `go test ./...`(单元)+ `-tags=integration`(集成)全绿
- [ ] `pnpm build` 通过
- [ ] 架构矩阵自检(`go list -deps`)合规
- [ ] smoke 脚本端到端跑通
- [ ] TASKS.md 勾选 + 完成记录
- [ ] 关键决策点都经用户确认(非自行拍板)

### ⚠️ 注意事项
- **完成记录要写踩坑修复**,不只是"完成了什么"。Provider 的完成记录里写了 GORM `default:true` bug、前端契约漂移、容器 IP 漂移——下次同类模块能避坑。
- **未在本任务范围但发现的问题,记进 backlog,不顺手做**。如 Provider 时发现 anthropic/gemini 适配器待 MVP 第 2 月,记入完成记录的"已知限制",不强行在本任务实现。
- **memory 记可复用的坑**(如容器 IP 漂移),不是记一次性事件。

---

## 关键决策点清单(必须等待用户确认)

| 阶段 | 决策点 | 默认值(若用户不反对则采用) |
|---|---|---|
| 1 | 模块功能范围 + 不做清单 | 按 `TASKS.md` 任务描述 |
| 1 | 外部依赖选型(SDK vs 自封装) | 优先社区包 + 薄适配层 |
| 2 | 单表 vs 拆表 | 1:N 关系优先拆表 |
| 2 | 软删 vs 硬删 | 业务主表软删,配置引用数据硬删 |
| 2 | 软删后唯一约束是否占用 | 默认占用(全局唯一) |
| 2 | 敏感字段存储 | 只存 hash 或密文,绝不明文 |
| 2 | master key 来源 | 独立环境变量,不与 JWT_SECRET 复用 |
| 3 | 跨域依赖是否注入 interface | 是,接口在调用方声明 |
| 3 | 未就绪依赖如何兜底 | Noop 返回明确错误,不降级到不安全行为 |
| 4 | 前端字段对齐基准 | 后端 `dto.go` + 契约文档 |
| 5 | smoke 脚本命名 | 时间戳唯一,文件衔接上下文 |

**凡是不在上表的"难以回滚"决定(架构、表结构、错误码语义、安全相关),一律问用户。** 容易回滚的(变量名、注释、UI 间距)自行决定并在回复里说明。

---

## 何时不用本流程

- 纯文档修订 → 直接改,走 `documentation-standard.md`
- 单 bug 修复 → `superpowers:systematic-debugging` + 写回归测试
- 配置/环境调整 → 直接做
- 已有模块加一个字段/接口 → 走 `hify-add-api-endpoint` skill,不必全流程

## 何时本流程可裁剪

- 纯后端模块(无前端,如 `llm` 包):跳过阶段 4,阶段 5 只做 API smoke
- 纯前端页面(对接已有 API):跳过阶段 2/3,重点在阶段 4 字段对齐
- 基础设施任务(迁移机制、Dockerfile):跳过阶段 4/5,重点是阶段 2 + 验证

裁剪时在回复开头声明"本任务裁剪阶段 X/Y,理由..."。
