# Hify 模块依赖关系评审

> 本文是 Hify 后端 8 个业务域 + 2 个共享包之间依赖关系的评审记录。
> 与 [.claude/architecture.md](../../.claude/architecture.md) 配套:架构约束文件定"规则",本文件定"实例 + 风险评估"。
> 所有新增跨域 import 应先比对本文件第六节的"放心 import 矩阵"。

---

## 一、依赖层级图(从下到上)

```
┌─────────────────────────────────────────────────────────────┐
│  L5  顶层编排                                                  │
│  ┌──────────┐                       ┌──────────┐             │
│  │   chat   │                       │ workflow │  ← 应用入口  │
│  └──────────┘                       └──────────┘             │
│        │                                  │                  │
│        ├────┬─────────┬──────┐            ├────┬──────┬─────┤
│        ▼    │         │      │            ▼    │      ▼     ▼
│  ┌──────────┐ │       │      │      ┌──────────┐         (略)
│  │  agent   │ │       │      │      │   ...    │
│  └──────────┘ │       │      │      └──────────┘
│  L4  Agent runner                                            │
│        │      │       │      │                               │
│        ├──────┴───┐   │      │                               │
│        ▼          ▼   ▼      ▼                               │
│  ┌──────────┐ ┌──────────┐ ┌──────────┐                      │
│  │   rag    │ │ provider │ │   mcp    │   L2/L3 基础业务域    │
│  └──────────┘ └──────────┘ └──────────┘                      │
│        │            │           │                            │
│        └─────┬──────┘───────────┘                            │
│              ▼                                               │
│  ┌──────────┐ ┌──────────┐                                   │
│  │   user   │ │  apikey  │  L1 用户体系                       │
│  └──────────┘ └──────────┘                                   │
│        │            │                                        │
│        └─────┬──────┘                                        │
│              ▼                                               │
│  ┌──────────────────┐ ┌────────────────────┐                 │
│  │   platform/      │ │      llm/          │  L0 共享叶子    │
│  │ (db/redis/log)   │ │ (Provider 接口)    │                 │
│  └──────────────────┘ └────────────────────┘                 │
└─────────────────────────────────────────────────────────────┘

依赖方向:↓ 向下,严格单向
```

**5 层结构**:
- **L0** 叶子(无任何业务依赖):`platform`(DB/Redis/log/config/middleware)、`llm`(Provider 接口 + OpenAI 兼容实现)
- **L1** 用户体系:`user`、`apikey`
- **L2** 基础业务域:`provider`、`mcp`
- **L3** 派生业务域:`rag`(需要 provider 做 embedding)
- **L4** 编排层 1:`agent`(Function Calling runner,需要 provider + rag + mcp)
- **L5** 编排层 2:`chat`、`workflow`(用户应用入口,互为兄弟)

---

## 二、逐域依赖表

| 域 | **直接依赖**(import 接口或类型) | **被谁依赖** | 层 |
|---|---|---|---|
| `platform` | — | 所有业务域 | L0 |
| `llm` | — | 所有业务域 | L0 |
| `user` | `platform` | `apikey`、`middleware`(参数注入) | L1 |
| `apikey` | `platform`、`user` | `middleware`(API Key 鉴权) | L1 |
| `provider` | `platform`、`llm` | `rag`、`agent`、`chat`、`workflow` | L2 |
| `mcp` | `platform`、`llm`(Tool 类型) | `agent`、`workflow` | L2 |
| `rag` | `platform`、`llm`、`provider`(embedding) | `agent`、`chat`、`workflow` | L3 |
| `agent` | `platform`、`llm`、`provider`、`rag`、`mcp` | `chat` (`workflow` 二期) | L4 |
| `chat` | `platform`、`llm`、`provider`、`agent`、`rag` | — | L5 |
| `workflow` | `platform`、`llm`、`provider`、`rag`、`mcp` | — | L5 |

> 注意:**所有"被依赖"都是接口形式,不是直接 import 对方的 Service struct**。比如 `agent` 不直接 `import chat`,但 `chat` 在自己的包里声明了 `AgentRunner interface`,然后 `app.go` 把 `agent.Service` 注进去。

---

## 三、关键调用路径(几个真实场景)

### 路径 1:用户在聊天框输入消息(chat 类型应用)

```
HTTP /chat/messages
   ↓
chat.Service.SendMessage
   ├─→ chat.repo.GetApp                 (查应用配置)
   ├─→ rag.Retriever.Retrieve           (检索知识库)
   ├─→ provider.ProviderGetter.Get      (拿到 llm.Provider)
   └─→ llm.Provider.Stream              (流式调用 LLM)
```

### 路径 2:用户调 agent 类型应用(带工具)

```
HTTP /chat/messages
   ↓
chat.Service.SendMessage
   └─→ agent.AgentRunner.Run            (走 Function Calling loop)
         ├─→ provider.ProviderGetter.Get
         ├─→ mcp.ToolRegistry.ListForAgent
         ├─→ llm.Provider.Chat          (拿到 tool_calls)
         └─→ mcp.ToolRegistry.Call      (执行工具)
              └─→ (循环直到 LLM 结束)
```

### 路径 3:运行一个 Workflow

```
HTTP /workflows/{id}/run
   ↓
workflow.Service.Run
   └─→ workflow.engine 调度 DAG
         ├─→ LLM 节点:provider.Get + llm.Provider.Chat
         ├─→ 知识检索节点:rag.Retriever.Retrieve
         ├─→ HTTP 节点:platform.httpx
         ├─→ 代码执行节点:yaegi
         └─→ ...
```

### 路径 4:文档入库(异步)

```
HTTP POST /datasets/{id}/documents (上传文件)
   ↓
rag.Service.AddDocument 入队 asynq
   ↓ (worker 消费)
rag.Indexer.Process
   ├─→ parser_client.Parse              (调 Python 解析微服务)
   ├─→ chunker.Split                    (切片)
   ├─→ provider.Get + llm.Provider.Embed (取 embedding)
   └─→ rag.repo.SaveChunks              (PgVector 入库)
```

---

## 四、循环依赖风险评估

> 有 **5 个高风险点**,目前架构都做了规避,但你需要知道边界在哪。

### 🔴 风险 1:`agent` ↔ `workflow`(最危险)

**触发场景**:
- 二期想做"Agent 调 Workflow 作为工具":`agent.Runner` 在 `mcp.ToolRegistry` 之外还想直接调 `workflow.Run`
- 同时 workflow 又有 `Agent 节点`(workflow → agent)

**后果**:典型循环 import,Go 直接编译不过。

**当前规避**:
- MVP 阶段:`workflow` 节点不包含 "Agent 节点",所以 `workflow → agent` 不存在
- `agent` 调外部能力**只通过 mcp 工具协议**,不直接 import workflow

**未来如果二期要加 Agent 节点**:
- 由 `workflow` 单向依赖 `agent`(workflow → agent),不允许反向
- 如果同时想"Agent 调 Workflow",**通过 MCP 协议把 Workflow 包装成一个工具注册到 mcp 域**,让 agent 经 `mcp.ToolRegistry` 间接调用,不直接 import

---

### 🟡 风险 2:`rag` ↔ `agent`(中等)

**触发场景**:
- 想做"agentic RAG":检索失败时让 LLM 改写 query 重检 → `rag` 想调 `agent`
- 同时 `agent` 把 RAG 当工具用 → `agent → rag`

**当前规避**:
- `rag.Retriever.Retrieve` 只做"输入 query → 输出 chunks",不做查询改写
- 查询改写若需要,放在 `chat` 域(L5)里编排:chat 先调 LLM 改写,再调 rag

**未来如果要 agentic RAG**:
- 在 rag 包里**单独定义一个 `LLMRewriter interface`**,让 agent.Service 实现它,通过 app.go 注入
- 这是"接口在调用方声明"的标准用法,不会成为 import 循环

---

### 🟡 风险 3:`chat` 是否依赖 `workflow`(应用类型分发)

**触发场景**:
- CLAUDE.md §2.1 写了应用类型有 chat / agent / workflow 三种
- 如果用户在聊天界面运行的是 workflow 类型应用,谁来分发?
  - 选项 A:`chat.Service` 内部 `if app.Type == "workflow" { workflow.Run() }` → **chat 依赖 workflow**
  - 选项 B:HTTP 层根据 app 类型路由到不同 handler:
    `/apps/{id}/run-chat` → chat handler
    `/apps/{id}/run-workflow` → workflow handler
    → **chat 与 workflow 互不依赖**

**当前架构选 B**(参见 architecture.md §6.1 app.go,chat 不 import workflow)。
- 优点:chat 与 workflow 是兄弟,完全独立
- 缺点:前端需要知道 app 类型,选不同的 endpoint。但前端拿到 `app.type` 后做路由本来就是它的活,不算负担

> 如果你将来想统一成一个 endpoint,**把分发逻辑放到一个新的 `app` 域(或在 handler 层)**,让 app 域同时依赖 chat 和 workflow。**绝对不要让 chat 反过来 import workflow**。

---

### 🟡 风险 4:`apps` / `messages` 表归属

**触发场景**:
- `apps` 表(应用元数据)被 chat、agent 配置、workflow 都引用(通过 `app_id` FK)
- `messages` 表(会话日志)被 chat 写入,workflow 执行也想写入

**潜在循环**:
- 如果 `apps` 表归 `chat` 域管,`agent` 想读 app 配置 → agent 依赖 chat → chat 又依赖 agent → **循环**

**当前约定**(已写入 architecture.md §10.1):
- `apps` / `messages` 表归 `chat` 域管;`agent_configs` 归 `agent` 域管;`workflows` 归 `workflow` 域管
- **`agent` / `workflow` 只接收 `app_id` 与运行时参数,不读 apps 表**——配置由 `chat` 在调用前查好,通过函数参数传入
- `messages` 表由 `chat` 拥有;`workflow` 执行写自己的 `workflow_runs` 表
- 此约束硬性,违反 = 立刻产生循环

---

### 🟢 风险 5:`platform/middleware` → `user`

**触发场景**:
- `middleware.Auth` 解析 JWT 后要校验用户存在
- `platform/` 不允许 import 业务域(architecture.md §9 红线)

**当前规避**:
- `middleware.Auth` 接受 `user.Service` 作为参数,不直接 import:

```go
// internal/platform/middleware/auth.go
package middleware

type UserVerifier interface {
    GetByID(ctx context.Context, id int64) (*AuthedUser, error)
}
type AuthedUser struct {
    ID   int64
    Role string
}
func Auth(verifier UserVerifier) gin.HandlerFunc { ... }
```

**还有一个小坑**:`AuthedUser` 类型不能 import `internal/user` 的 User 类型。
解法:`AuthedUser` 是 middleware 包内独立小结构,只含鉴权所需字段;在 `app.go` 里写个 5 行 adapter,把 `user.Service.GetByID` 的返回值转成 `AuthedUser`。

这是"接口在调用方声明"的另一个应用。不优雅但不破坏分层。

---

## 五、防御手段(已 / 应施加)

| 手段 | 状态 | 说明 |
|---|---|---|
| **1. 跨域只调接口,不调 Service struct** | ✅ 已强制 | architecture.md §5 |
| **2. 接口在调用方声明** | ✅ 已强制 | architecture.md §5 |
| **3. `app.go` 是唯一组装根** | ✅ 已强制 | architecture.md §6 |
| **4. CI 跑循环依赖检测** | 🟡 待加 | Makefile 加 `go list -deps ./... > /dev/null` 一行 |
| **5. 用 [`goda`](https://github.com/loov/goda) 工具** | 🟡 推荐 | `goda graph ./internal/... \| dot -Tsvg > deps.svg` |
| **6. PR checklist 加一项** | 🟡 待加 | "新引入的 `import "hify/internal/<domain>"` 是否经过 §5 接口模式" |

---

## 六、放心 import 矩阵

> 行 = 想 import 的人;列 = 被 import 的包。✅ 允许、❌ 禁止、⚠️ 仅限接口/类型契约
> **PR 自检 / Code Review 时直接对照此表**。

|  | platform | llm | user | apikey | provider | mcp | rag | agent | chat | workflow |
|---|---|---|---|---|---|---|---|---|---|---|
| **platform** | — | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ |
| **llm** | ❌ | — | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ |
| **user** | ✅ | ❌ | — | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ |
| **apikey** | ✅ | ❌ | ⚠️ | — | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ |
| **provider** | ✅ | ✅ | ❌ | ❌ | — | ❌ | ❌ | ❌ | ❌ | ❌ |
| **mcp** | ✅ | ✅ | ❌ | ❌ | ❌ | — | ❌ | ❌ | ❌ | ❌ |
| **rag** | ✅ | ✅ | ❌ | ❌ | ⚠️ | ❌ | — | ❌ | ❌ | ❌ |
| **agent** | ✅ | ✅ | ❌ | ❌ | ⚠️ | ⚠️ | ⚠️ | — | ❌ | ❌ |
| **chat** | ✅ | ✅ | ❌ | ❌ | ⚠️ | ❌ | ⚠️ | ⚠️ | — | ❌ |
| **workflow** | ✅ | ✅ | ❌ | ❌ | ⚠️ | ⚠️ | ⚠️ | ❌(MVP) | ❌ | — |

> ⚠️ 表示:**只能 import 类型(Chunk / Tool 等)和接口契约,不能 import Service struct**。
> 矩阵右上三角全是 ❌,这就是无循环的形式化保证。

---

## 七、结论

✅ **当前架构无循环依赖**,且做了 5 个关键规避:
1. `agent` 不依赖 `workflow`(workflow 节点不含 Agent 节点)
2. `rag` 不依赖 `agent`(查询改写若做,放在 chat 编排)
3. `chat` 不依赖 `workflow`(应用类型分发放在 HTTP handler 层或单独 app 域)
4. `middleware` 不直接 import `user`(通过接口注入)
5. 业务域间一律走"调用方声明的 interface"

⚠️ **三条边界已写入 architecture.md §10**(防止后期失控):
1. `apps` 表归属 chat,**禁止 agent/workflow 读 apps 表**
2. 应用类型分发位置在 HTTP handler 层 OR 单独 app 域,**禁止下沉到 chat**
3. 二期 Agent 节点的方向只允许 workflow → agent,**禁止反向**;若需 agent → workflow,经 MCP 协议间接调用

---

## 八、变更记录

- **2026-06-16**:首版创建,基于 architecture.md 中已确立的 8 业务域 + 2 共享包,梳理 5 层依赖结构、5 类循环风险、3 条边界硬约束、放心 import 矩阵。
