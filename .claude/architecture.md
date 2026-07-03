# Hify 后端架构约束(Architecture Constraints)

> 本文件是 Hify Go 后端代码组织的"硬约束",所有提交的代码必须满足。
> 与 CLAUDE.md 同为项目宪法,违反需先更新本文档并通过自审。
> 适用范围:`backend/` 下的全部 Go 代码。
>
> **配套文档**:
> - [.claude/code-organization.md](code-organization.md) —— **代码组织规范**(操作级):文件清单、各层职责、跨域调用三步骤、错误/日志/事务/SSE/测试模板、AI 编码前置自检。本文件定"规则与边界",code-organization.md 定"具体怎么写"。
> - [.claude/llm-reliability.md](llm-reliability.md) —— **LLM 调用稳定性方案**:`internal/llm/` 可靠性中间件设计(Timeout / Retry / Breaker / Bulkhead / Metrics 装饰器叠加)、错误分类、默认参数、可观测性、LLM 调用专项 Code Review 清单。本文件 §8 的实施附录。
> - [docs/dev/review-architecture.md](../docs/dev/review-architecture.md) —— 模块依赖关系评审,提供分层图、依赖表、循环风险评估、放心 import 矩阵。
>
> 四份文件必须同步更新,以本文件 + code-organization.md + llm-reliability.md 为约束源,review-architecture.md 为评审实例。

---

## 一、架构定位

Hify 是 **Go 单体应用 + 模块化分包(Modular Monolith)**,不是微服务、不是 Clean Architecture、不是 DDD 完整版。

**选型理由(摘自架构方案对比)**:
- 6 个业务域(provider / agent / chat / rag / workflow / mcp)各自闭包,域内简单三层
- 既保持单人项目速度,又为"未来某个域单独拆服务"留好缝
- 在"找代码、抗循环依赖、未来拆服务、单人理解负担"四个维度都体面,没有任何一项垫底

**演化路径**:
- 阶段 1(MVP—12 个月,50 人):单二进制 + docker-compose,**不动结构**
- 阶段 2(几百人):垂直扩 + 读写分离 + 多副本,**不动结构**
- 阶段 3(千人,选择性):按域决定是否拆,**整目录搬走 + app.go 改一行接口注入**

⚠️ **不要做的事**:
- MVP 阶段就把每个域单独建 module / repo
- MVP 阶段就上 gRPC / Protobuf / message queue
- "为了将来好拆所以现在先拆"——拆早了你就同时背了单体和微服务的代价

---

## 二、目录骨架(强制)

```
backend/
├── cmd/
│   ├── server/main.go              # HTTP 入口
│   └── worker/main.go              # asynq 异步任务入口(二期再加)
├── internal/
│   ├── app.go                      # ⭐ 组装根:所有 NewService(...) 集中在此
│   ├── router.go                   # ⭐ 路由聚合:遍历各域的 handler.Register
│   │
│   ├── provider/                   # 域:模型供应商管理
│   ├── agent/                      # 域:Agent 配置 + Function Calling runner
│   ├── chat/                       # 域:对话引擎(应用 + 会话 + 消息)
│   ├── rag/                        # 域:知识库 + 检索
│   ├── workflow/                   # 域:工作流引擎
│   │   └── nodes/                  #   各节点实现
│   ├── mcp/                        # 域:MCP 工具接入
│   ├── user/                       # 域:用户 + 鉴权
│   ├── apikey/                     # 域:API Key 管理
│   │
│   ├── llm/                        # 跨域共享:LLM 供应商抽象 interface(非业务域)
│   └── platform/                   # 平台基础设施(非业务域)
│       ├── db/                     #   GORM 初始化
│       ├── redis/
│       ├── logger/                 #   slog 封装
│       ├── config/                 #   Viper
│       ├── httpx/                  #   通用 HTTP 客户端 / 错误响应
│       └── middleware/             #   鉴权、限流、recover、CORS
├── migrations/
├── go.mod
├── Makefile
└── Dockerfile
```

**新加业务功能时**:优先扩展现有域;若不属于任何现有域且大小超过 ~200 行,新建一个域包。
**禁止**:在 `internal/` 根目录下放业务代码;`pkg/` 目录默认不建(没有外部 import 需求)。

---

## 三、域内文件分层(强制)

每个业务域(`internal/<domain>/`)目录下必须按以下文件组织:

| 文件 | 职责 | 是否强制 |
|---|---|---|
| `model.go` | GORM 模型(DB 视图) | ✅ |
| `repo.go` | 数据访问层(SQL / GORM 调用) | ✅ |
| `service.go` | 业务逻辑 + 对外暴露的 `Service` struct | ✅ |
| `handler.go` | Gin HTTP handler + `Register(group)` | ✅(若域有 HTTP 接口) |
| `dto.go` | API 请求 / 响应结构(API 视图) | ✅(若域有 HTTP 接口) |
| `*_test.go` | 测试文件 | 推荐 |
| 其他 `.go` | 域特有的逻辑(如 `agent/runner.go`、`workflow/engine.go`) | 按需 |

**不再按层分子目录**(不建 `service/`、`repo/` 子目录),单文件 200-500 行是 Go 的舒适区。
**模型与 DTO 必须分离**:`model.go` 是 DB 视图,`dto.go` 是 API 视图,service 层做转换。原因:DB 字段变更不破坏 API、敏感字段天然不暴露、利于 swag 生成 OpenAPI。

---

## 四、依赖方向(强制)

### 4.1 层级图

```
cmd/server  →  internal/app.go  →  各业务域  →  llm + platform
                                       ↑
                              业务域之间不直接 import struct
                              只通过调用方声明的 interface 通信
```

**依赖只能向下,不许循环**。具体规则:

1. **业务域之间**:**禁止** `import` 对方的具体类型(`provider.Service` 等);只能通过本包声明的 interface 引用对方能力。
2. **业务域 → `llm/`、`platform/`**:✅ 允许。
3. **`llm/`、`platform/`**:**禁止** import 任何业务域。它们是叶子。
4. **`cmd/`**:只 import `internal/app.go` 与 `internal/router.go`,不直接碰业务域。

### 4.2 检测手段

- 提交前跑 `go vet ./...` 与 `golangci-lint run`
- 用 `go list -deps` 或 `goda` 检查无循环 import
- code review 时重点看新增的 `import "hify/internal/<domain>"` 是否合规

---

## 五、域间通信:接口在调用方声明(强制)

Go 习惯用法 **"accept interfaces, return structs"**。

### 5.1 规则

- ❌ **禁止**:被调用方域 `export` 一个对外的 `XxxInterface` 给别人用
- ✅ **必须**:调用方域内声明它需要的 interface,被调用方的 `Service` 结构自然实现该接口
- 接口尽量**小**(1-3 个方法),只暴露调用方真正用到的能力

### 5.2 示例(规范模板)

```go
// internal/agent/service.go
package agent

import (
    "context"
    "encoding/json"
    "hify/internal/llm"
)

// agent 域只声明它需要什么,不关心是 provider/rag/mcp 谁来提供
type ProviderGetter interface {
    Get(ctx context.Context, name string) (llm.Provider, error)
}
type Retriever interface {
    Retrieve(ctx context.Context, datasetIDs []int64, query string, k int) ([]Chunk, error)
}
type ToolRegistry interface {
    ListForAgent(ctx context.Context, agentID int64) ([]llm.Tool, error)
    Call(ctx context.Context, name string, args json.RawMessage) (string, error)
}

type Service struct {
    repo     *repo
    provider ProviderGetter   // 接口
    rag      Retriever        // 接口
    tools    ToolRegistry     // 接口
}

func NewService(db *gorm.DB, p ProviderGetter, r Retriever, t ToolRegistry) *Service {
    return &Service{repo: newRepo(db), provider: p, rag: r, tools: t}
}
```

`provider.Service`、`rag.Service`、`mcp.Service` 不需要任何额外代码就能"满足"这些接口——Go 的结构鸭子类型在 `internal/app.go` 里完成自然装配。

---

## 六、组装根:`internal/app.go`(强制)

`internal/app.go` 是**唯一**知道全图的文件。所有 `NewXxxService(...)` 调用集中在此,看一眼就能掌握依赖图。

### 6.1 模板

```go
// internal/app.go
package internal

import (
    "hify/internal/agent"
    "hify/internal/apikey"
    "hify/internal/chat"
    "hify/internal/mcp"
    "hify/internal/platform/config"
    "hify/internal/platform/db"
    "hify/internal/platform/redis"
    "hify/internal/provider"
    "hify/internal/rag"
    "hify/internal/user"
    "hify/internal/workflow"
)

type App struct {
    Provider *provider.Service
    Agent    *agent.Service
    Chat     *chat.Service
    RAG      *rag.Service
    Workflow *workflow.Service
    MCP      *mcp.Service
    User     *user.Service
    APIKey   *apikey.Service
}

func NewApp(cfg *config.Config) (*App, error) {
    gdb := db.New(cfg)
    rdb := redis.New(cfg)

    // 业务域装配:依赖只能向下传,具体类型只在这里出现
    providerSvc := provider.NewService(gdb)
    ragSvc      := rag.NewService(gdb, providerSvc)              // rag 需要 embedding,依赖 provider
    mcpSvc      := mcp.NewService(gdb, rdb)
    agentSvc    := agent.NewService(gdb, providerSvc, ragSvc, mcpSvc)
    chatSvc     := chat.NewService(gdb, agentSvc, providerSvc, ragSvc)
    workflowSvc := workflow.NewService(gdb, providerSvc, ragSvc, mcpSvc)
    userSvc     := user.NewService(gdb)
    apiKeySvc   := apikey.NewService(gdb)

    return &App{
        Provider: providerSvc, Agent: agentSvc, Chat: chatSvc,
        RAG: ragSvc, Workflow: workflowSvc, MCP: mcpSvc,
        User: userSvc, APIKey: apiKeySvc,
    }, nil
}
```

### 6.2 路由聚合:`internal/router.go`

```go
// internal/router.go
package internal

import (
    "github.com/gin-gonic/gin"
    "hify/internal/platform/middleware"
)

func (a *App) RegisterRoutes(r *gin.Engine) {
    api := r.Group("/api", middleware.Auth(a.User))
    a.Provider.Handler.Register(api.Group("/providers"))
    a.Agent.Handler.Register(api.Group("/agents"))
    a.Chat.Handler.Register(api.Group("/chat"))
    a.RAG.Handler.Register(api.Group("/datasets"))
    a.Workflow.Handler.Register(api.Group("/workflows"))
    a.MCP.Handler.Register(api.Group("/mcp"))
    a.User.Handler.Register(api.Group("/users"))
    a.APIKey.Handler.Register(api.Group("/api-keys"))
}
```

---

## 七、可见性约束(强制)

### 7.1 域 export 清单(白名单)

每个业务域**只允许**对外 export 以下符号,其他一律小写包内私有:

| Export 项 | 说明 |
|---|---|
| `Service`(struct) | 主入口,内嵌 repo + 依赖接口 |
| `NewService(...)` | 构造函数 |
| `Handler`(struct)+ `Handler.Register(group)` | HTTP handler 注册 |
| 必要的 DTO 类型 | 跨域传递的请求/响应结构(若有) |
| 必要的实体类型 | 如 `rag.Chunk`,被其他域 interface 用作参数/返回值 |

### 7.2 严禁 export

- `repo` / `Repo`(数据访问只在域内用)
- 内部辅助 struct / func
- SQL 语句、表名常量

### 7.3 验证手段

- `go doc ./internal/<domain>` 看到的应该是上面白名单
- 出现不在白名单内的大写符号 → 改成小写或解释为什么需要 export

---

## 八、`internal/llm/` 的边界(跨域共享)

`internal/llm/` 是**跨域共享的非业务包**,定义所有域共用的 LLM 通用类型。

**包含**:
- `types.go`:`Message` / `Tool` / `ToolCall` / `StreamChunk` / `EmbedRequest` 等通用结构
- `provider.go`:`type Provider interface { Chat / Stream / Embed }`
- `openai.go`:OpenAI 兼容协议实现(覆盖通义/智谱/DeepSeek/Kimi/Ollama/vLLM 等 8+ 厂商)
- `anthropic.go`、`gemini.go`:其他官方 SDK 适配

**不包含**:
- 任何与 `provider` 域(`model_providers` 表)相关的 DB 代码 —— 那属于 `internal/provider/`
- 任何业务编排 —— 编排归 `chat`、`agent`、`workflow` 域

**调用关系**:
- `provider.Service.Get(name)` 返回 `llm.Provider`(**已经包装好可靠性中间件**:Timeout / Breaker / Bulkhead / Retry / Metrics)
- `agent.Runner` / `workflow.nodes/llm.go` / `chat.Service` 拿到 `llm.Provider` 后直接 `.Chat()` / `.Stream()`
- `llm/` 永远是叶子,**不 import 任何业务域**

**可靠性中间件设计**(超时 / 重试 / 熔断 / Bulkhead / 错误分类 / 流式特殊规则等)详见 [.claude/llm-reliability.md](llm-reliability.md)。业务域**禁止**绕过 `provider.Service.Get(...)` 直接 `llm.NewOpenAICompatible(...)`,否则会绕过装饰器栈。

---

## 九、`internal/platform/` 的边界

平台基础设施,**不是业务域**。包含 DB、Redis、日志、配置、HTTP 中间件等通用工程能力。

**规则**:
- 任何业务域可以 import platform 子包
- platform **不能** import 任何业务域(否则破坏分层)
- 中间件中需要的"用户态"(如解析 JWT 后注入 user 信息)只放上下文 Key 与解析逻辑;具体的用户存在性校验通过函数参数(传入 `user.Service`)注入,不直接 import

---

## 十、跨域调用的真实示例(代码模板)

### 10.1 `chat` 调 `agent` + `rag`

```go
// internal/chat/service.go
package chat

import (
    "context"
    "hify/internal/llm"
    "hify/internal/rag"
)

type AgentRunner interface {
    Run(ctx context.Context, agentID int64, msgs []llm.Message) (<-chan llm.StreamChunk, error)
}
type Retriever interface {
    Retrieve(ctx context.Context, datasetIDs []int64, query string, k int) ([]rag.Chunk, error)
}

type Service struct {
    repo      *repo
    agent     AgentRunner
    retriever Retriever
}

func (s *Service) SendMessage(ctx context.Context, appID int64, userMsg string) (<-chan llm.StreamChunk, error) {
    app, _ := s.repo.GetApp(ctx, appID)

    var ragCtx string
    if len(app.DatasetIDs) > 0 {
        chunks, _ := s.retriever.Retrieve(ctx, app.DatasetIDs, userMsg, 5)
        ragCtx = formatChunks(chunks)
    }

    msgs := buildMessages(app.SystemPrompt, ragCtx, userMsg)
    return s.agent.Run(ctx, app.AgentID, msgs)
}
```

### 10.2 `agent` runner 调 `mcp` 工具(关键路径)

```go
// internal/agent/runner.go
package agent

func (r *Runner) Run(ctx context.Context, agentID int64, msgs []llm.Message) (<-chan llm.StreamChunk, error) {
    cfg, _    := r.repo.GetAgent(ctx, agentID)
    provider, _ := r.providers.Get(ctx, cfg.ProviderName)
    tools, _    := r.tools.ListForAgent(ctx, agentID)   // ⭐ 通过接口调 mcp 域

    for i := 0; i < cfg.MaxSteps; i++ {
        resp, _ := provider.Chat(ctx, msgs, tools)
        if len(resp.ToolCalls) == 0 {
            return streamFinal(resp), nil
        }
        for _, tc := range resp.ToolCalls {
            result, _ := r.tools.Call(ctx, tc.Name, tc.Args)  // ⭐ 通过接口调 mcp 域
            msgs = append(msgs, llm.ToolResult(tc.ID, result))
        }
    }
    return nil, ErrMaxStepsExceeded
}
```

`agent` 域不知道 MCP 工具是怎么实现的,**只知道有 `ToolRegistry` 接口**。MCP 域以后改插件机制、改远程调用,agent 域代码一行不动。

### 10.3 `workflow` 引擎复用三个域

`workflow.engine` 执行节点时:
- `LLM 节点` → 调 `provider.Get` + `llm.Provider.Chat`
- `知识检索节点` → 调 `rag.Retrieve`
- `Agent 节点`(二期) → 调 `agent.Run`

`workflow` 域同样**只通过接口依赖**这三个外部域,本身就是个 DAG 编排器。

---

## 十一、跨域边界硬约束(防循环依赖)

> 本节是对前面规则在具体业务边界上的"特殊约束",每条都是为了**预先消除可能产生循环依赖的路径**。详细评审过程见 [docs/dev/review-architecture.md §4](../docs/dev/review-architecture.md)。

### 10.1 数据表归属与读取边界

| 表 | 归属域 | 写入方 | 谁能读 |
|---|---|---|---|
| `apps`(应用元数据) | `chat` | `chat` | **仅 `chat`** —— `agent` / `workflow` 不准读 apps 表 |
| `messages`(会话日志) | `chat` | `chat` | `chat` |
| `agent_configs`(Agent 配置) | `agent` | `agent` | `agent`(`chat` 通过 `agent.AgentRunner` 接口间接获得能力) |
| `workflows` / `workflow_runs` | `workflow` | `workflow` | `workflow` |
| `datasets` / `documents` / `document_chunks` | `rag` | `rag` | `rag` |
| `model_providers` | `provider` | `provider` | `provider` |
| `mcp_servers` / `mcp_tools` | `mcp` | `mcp` | `mcp` |
| `users` / `api_keys` | `user` / `apikey` | 各自 | 各自 + `middleware` 通过接口 |

**约束**:`agent` / `workflow` 在被调用时只接收 `app_id` 与运行时参数,**配置由 `chat` 提前查好,通过函数参数传入**。
**违反 = 立刻产生循环**(如 agent 想读 apps 表 → agent 依赖 chat → chat 又依赖 agent)。

### 10.2 应用类型分发位置

聊天 / Agent / Workflow 三种应用类型的运行时分发**禁止下沉到 `chat`**。允许的两种实现:
- ✅ HTTP handler 层根据 `app.type` 路由到不同 endpoint(`/chat/...` vs `/workflow/run`)—— **MVP 默认方式**
- ✅ 新增独立 `app` 域(L4 同级),由 `app` 域同时依赖 `chat` / `agent` / `workflow` 做编排

**违反 = chat 依赖 workflow,产生兄弟域循环**。

### 10.3 二期 Agent 节点的依赖方向

如二期为 Workflow 引入"Agent 节点":
- ✅ **只允许** `workflow` → `agent`(workflow 节点 import agent 接口)
- ❌ **禁止** `agent` → `workflow`
- 若 Agent 也想调 Workflow,**通过 MCP 协议把 Workflow 包装成工具**注册到 `mcp` 域,agent 经 `mcp.ToolRegistry.Call` 间接调用

**违反 = agent 与 workflow 互相 import,Go 编译不过**。

### 10.4 `platform/middleware` 不准 import 业务域

- 中间件需要的"用户存在性校验"通过参数注入 `UserVerifier interface`,不直接 import `internal/user`
- 鉴权所用的用户结构(如 `AuthedUser{ID, Role}`)定义在 `middleware` 包内,与 `user.User` 是两个独立类型
- 在 `app.go` 写 5 行 adapter 把 `user.Service.GetByID` 适配成 `UserVerifier`

---

## 十二、放心 import 矩阵(PR 自检表)

> 行 = 想 import 的人;列 = 被 import 的包。✅ 允许、❌ 禁止、⚠️ 仅限接口/类型契约(如 `rag.Chunk` / `llm.Tool`),不准 import 对方的 `Service` struct。
> **新引入的 `import "hify/internal/<domain>"` 必须先对照此表自检**。完整解读见 [docs/dev/review-architecture.md §6](../docs/dev/review-architecture.md)。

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

> 矩阵右上三角全是 ❌,这是"无循环依赖"的形式化保证。
> ⚠️ 单元只允许 import 类型与接口契约(参数/返回值/error),**不允许 import 对方的 `Service` 具体类型**。

---

## 十三、未来拆服务的"单点改动"模式

模块化单体相对经典三层最大的红利:**拆一个域只动两个地方**。

### 11.1 步骤(以 RAG 拆出去为例)

1. 把 `internal/rag/` 整个目录搬到新 repo / 新 module(代码无需改)
2. 在原 backend 写一个 RAG HTTP/gRPC 客户端,**实现各调用方域里声明的 `Retriever` 接口**
3. `internal/app.go` 把 `rag.NewService(gdb, providerSvc)` 改成 `rag.NewHTTPClient(cfg.RAGServiceURL)`

```go
// 改动只在 app.go:
- ragSvc := rag.NewService(gdb, providerSvc)
+ ragSvc := rag.NewHTTPClient(cfg.RAGServiceURL)
// 其他域无需任何修改 —— 它们只 import "hify/internal/rag" 取 Chunk 类型与接口契约
```

### 11.2 拆分触发条件(写在这里防止过早拆)

| 何时拆某个域 | 触发指标 |
|---|---|
| RAG | 索引重 / 引入 GPU embedding / chunk 量过 30 万 |
| Workflow | 长任务多 / 资源吃紧 / 单次执行超过 5 分钟成为常态 |
| MCP | 工具调用爆炸 / 需要按工具进程隔离故障 |
| Agent | runtime 需要独立扩缩,与 chat 流量错峰 |

未达到指标 = **不准拆**。

---

## 十四、强制清单(Code Review 必查)

提交代码前自检 / Review 时逐项打勾(具体每项的判断标准见 [code-organization.md §11](code-organization.md)):

- [ ] **已对照 [.claude/code-organization.md §11 AI 编码前置自检清单](code-organization.md) 全项打勾**
- [ ] **涉及 LLM 调用的 PR 已对照 [.claude/llm-reliability.md §8 Code Review 强制清单](llm-reliability.md) 全项打勾**(超时注入、可靠性装饰器、错误分类、流式规则)
- [ ] 新代码所在的包是 `internal/<domain>/` 或 `internal/{llm,platform}/`,没有放在 `internal/` 根目录
- [ ] 域内文件命名遵循 `model/repo/service/handler/dto` 模板
- [ ] 没有跨域 import 对方 `Service` / `repo` / 内部 struct
- [ ] 跨域调用通过调用方域内声明的 interface 完成
- [ ] **新增的 `import "hify/internal/<domain>"` 已对照 §12 放心 import 矩阵自检**
- [ ] **未触碰 §11 跨域边界硬约束**(apps 表归属、应用类型分发、agent↔workflow 方向、middleware 不 import user)
- [ ] 域 export 列表只包含 `Service`、`NewService`、`Handler`、必要 DTO/实体
- [ ] `internal/llm/` 与 `internal/platform/` 没有 import 任何业务域
- [ ] 所有 `NewXxxService(...)` 调用集中在 `internal/app.go`,业务域代码里不出现别的域的具体 struct
- [ ] `model.go` 与 `dto.go` 分离,API 响应不直接返回 GORM model
- [ ] `go vet ./...` 与 `golangci-lint run` 全部通过
- [ ] 没有循环 import(`go list -deps ./... > /dev/null` 不报错)

---

## 十五、变更记录

- **2026-06-16(首版)**:确立"模块化单体 + 按业务域分包 + 域内三层文件分层 + 接口在调用方声明 + 集中组装根"五条核心原则。
- **2026-06-16(增订)**:新增 §11「跨域边界硬约束」、§12「放心 import 矩阵」;原 §10/§11/§12/§13 顺延为 §13/§14/§15;在文档头部引用 [docs/dev/review-architecture.md](../docs/dev/review-architecture.md) 作为依赖关系评审配套文档。
- **2026-06-16(代码规范)**:新增 [.claude/code-organization.md](code-organization.md) 作为操作级代码组织规范配套文档;§14 强制清单首项指向 code-organization.md §11 AI 编码前置自检清单。本文件继续聚焦"边界与红线",具体代码模板由 code-organization.md 承载。
- **2026-06-16(LLM 可靠性)**:新增 [.claude/llm-reliability.md](llm-reliability.md) 作为 §8(`internal/llm/` 边界)的实施附录,定义装饰器五层叠加(Timeout/Breaker/Bulkhead/Retry/Metrics)、三层超时模型、错误分类决策表、容错四件套、默认参数与 LLM 调用专项 Code Review 清单;§8 增订"业务域禁止绕过 `provider.Service.Get` 直接 `llm.NewOpenAICompatible`";§14 强制清单新增"LLM 调用 PR 必须对照 llm-reliability.md §8"。
