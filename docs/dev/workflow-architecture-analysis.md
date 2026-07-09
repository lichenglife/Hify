# Workflow 模块架构分析(代码架构图 + 执行流程图)

> 本文是对 workflow 域**当前代码现状**的图示化分析与技术债记录。
> 上位约束与设计意图见 [workflow-module-design.md](workflow-module-design.md)(单一源头),架构边界见 [.claude/architecture.md](../../.claude/architecture.md) §10/§11/§12,产品红线见 [CLAUDE.md](../../CLAUDE.md) §2.1/§3.4/§7。
> 本文不重复规则,只画图 + 标注代码与设计的偏差。

---

## 0. 现状偏差(读图前必读)

代码与设计文档存在两处偏差,不先说明图会失真:

1. **画布是 JSON 编辑器,非 @vue-flow 可视化画布**。
   [Canvas.vue](../../web/src/views/workflows/Canvas.vue) 当前是 `el-input` 文本框 + 模板插入,这是 [CLAUDE.md](../../CLAUDE.md) §7 红线 7 的"画布 6 周降级预案"已落地(见 [Canvas.vue:10-13](../../web/src/views/workflows/Canvas.vue#L10-L13)、[workflow-module-design.md](workflow-module-design.md) §8 路线 B)。设计文档已对齐,非偏离。

2. **`ExecutionContext` 黑板已写好但未接入引擎**(技术债,见 §7)。
   [context.go](../../backend/internal/workflow/context.go) 定义了线程安全的 immutable 黑板(`Set` 一次性冻结 + `ResolveMap` 递归解析),但 [engine.go](../../backend/internal/workflow/engine.go) 仍用内联 `vars map[string]map[string]any` + `resolveVars()` 函数。即一份"已实现、待接线"的重构,为并行分支做准备。

---

## 1. 代码架构图

```mermaid
flowchart TB
  subgraph FE["前端 · web/src"]
    List["List.vue<br/>工作流列表 CRUD"]
    Canvas["Canvas.vue<br/>DSL 编辑 + 运行调试<br/>(JSON 编辑器降级版)"]
    ApiWF["api/workflows.ts<br/>REST 客户端 + 类型"]
    ApiSSE["api/sse.ts<br/>streamPost / streamPostRaw"]
  end

  subgraph HTTP["HTTP 层 · handler.go"]
    H["Handler<br/>路由注册 · 鉴权回调<br/>SSE 推送(run_start/step_*/done/error)"]
  end

  subgraph SVC["服务层 · service.go"]
    S["Service<br/>CRUD · 版本管理 · StartRun / StartRunStream"]
  end

  subgraph ENG["执行引擎 · engine.go"]
    E["Engine<br/>goroutine + channel DAG 调度"]
    Topo["topoSort()<br/>Kahn 拓扑排序 + 环检测"]
    Exec["execNode()<br/>按 NodeType 分发"]
    RV["resolveVars()<br/>{{node.field}} 变量替换"]
  end

  subgraph CTX["黑板(待接入)· context.go"]
    XC["ExecutionContext<br/>immutable Set / Get / ResolveMap<br/>⚠️ 未被 engine 调用,见 §7"]
  end

  subgraph NODES["节点执行器(engine.go 内)"]
    N1["start 透传 inputs"]
    N2["end collectUpstream"]
    N3["llm -> provider.Chat"]
    N4["retrieval -> rag.Retrieve"]
    N5["if_else 输出 branch"]
    N6["variable_assigner"]
    N7["http -> 外部 API(30s)"]
    N8["code ⛔ 未实现(WF-005)"]
  end

  subgraph EXT["外部域 · 接口注入(app.go 装配)"]
    Prov["ProviderResolver<br/>← provider.Service<br/>(已包可靠性装饰器栈)"]
    Retr["Retriever<br/>← rag.Service"]
    Auth["UserIDGetter / IsAdmin<br/>← router.go(middleware)"]
  end

  subgraph DB["数据层 · repo.go + GORM"]
    R[("repo<br/>4 表 CRUD")]
    PG[("Postgres 16<br/>workflows / versions<br/>runs / steps")]
  end

  Canvas --> ApiWF
  Canvas --> ApiSSE
  List --> ApiWF
  ApiWF -->|REST /api| H
  ApiSSE -->|SSE POST /runs/stream| H
  H --> S
  H -.->|注入| Auth
  S --> E
  S --> R
  E --> Topo
  E --> Exec
  Exec --> RV
  Exec --> NODES
  E -.->|未来接入| XC
  N3 --> Prov
  N4 --> Retr
  E --> R
  R --> PG
```

### 1.1 文件职责清单(后端 [backend/internal/workflow/](../../backend/internal/workflow/))

| 文件 | 职责 | 关键行 |
|---|---|---|
| [model.go](../../backend/internal/workflow/model.go) | 4 张表 GORM 模型 + 枚举(VersionStatus / RunStatus / StepStatus / NodeType) | NodeType §57-65 |
| [dto.go](../../backend/internal/workflow/dto.go) | 请求/响应 DTO + DSL 结构(DSLNode/DSLEdge/DSL) | DSLNode :8,DSLEdge :15,DSL :24,RunReq :51 |
| [repo.go](../../backend/internal/workflow/repo.go) | GORM 数据访问(私有,域内独享) | - |
| [service.go](../../backend/internal/workflow/service.go) | 编排:CRUD + 版本 + 启动运行;声明 `ProviderResolver` / `Retriever` 接口 | 接口 :18/:24,StartRunStream :292 |
| [engine.go](../../backend/internal/workflow/engine.go) | **核心**:DAG 调度 + 7 类节点执行 + `topoSort` / `resolveVars` | Execute :52,execNode :126 |
| [context.go](../../backend/internal/workflow/context.go) | `ExecutionContext` 黑板(immutable 写入)--**待接入**,见 §7 | struct :21 |
| [handler.go](../../backend/internal/workflow/handler.go) | 路由注册 + SSE 流推送 + 鉴权回调 | runWorkflowStream :270 |
| [errors.go](../../backend/internal/workflow/errors.go) | 哨兵错误(NotFound / Forbidden / InvalidDSL / NoActiveVersion) | :8-13 |
| [engine_test.go](../../backend/internal/workflow/engine_test.go) | 引擎单测 | - |

### 1.2 依赖倒置(域间不裸调,接口在消费方声明、app.go 注入)

> 规则源头:[.claude/architecture.md](../../.claude/architecture.md) §12 import 矩阵、[CLAUDE.md](../../CLAUDE.md) §7 红线 10。

| 接口 | 声明处 | 实现处 | 用途 |
|---|---|---|---|
| `ProviderResolver` | [service.go:18](../../backend/internal/workflow/service.go#L18) | provider.Service | LLM 节点按 model_id 取已装饰 Provider(红线 10,不裸调 SDK) |
| `Retriever` | [service.go:24](../../backend/internal/workflow/service.go#L24) | rag.Service | 知识检索节点 |
| `UserIDGetter` / `IsAdmin` | [handler.go:15-18](../../backend/internal/workflow/handler.go#L15-L18) | router.go(middleware) | 鉴权,绕开 import user(架构 §12) |

装配点:[app.go:99-101](../../backend/internal/app.go#L99-L101) `workflow.NewService(deps.DB, WithResolver(app.providerSvc), ...)`;`Retriever` 因装配循环(rag 在 workflow 之后建)经 [service.go:61](../../backend/internal/workflow/service.go#L61) `SetRetriever` 运行时注入。

### 1.3 7 类节点(`execNode` 分发,[engine.go:126-149](../../backend/internal/workflow/engine.go#L126-L149))

| NodeType | 实现 | 读 ctx | 写 ctx(outputs) |
|---|---|---|---|
| `start` | 透传 | - | `run.Inputs` |
| `end` | `collectUpstream` | 全部 | 汇总(=run outputs) |
| `llm` | `execLLM` | `{{}}` 替换 prompt | `content` + `tokens` |
| `retrieval` | `execRetrieval` | query 替换 | `hits[]` + `query` |
| `if_else` | `execIfElse` | condition 替换 | `branch: "true"/"false"` |
| `variable_assigner` | `execVariableAssigner` | 赋值替换 | assignments map |
| `http` | `execHTTP` | url/headers/body 替换 | `status_code`/`body`/`headers` |
| `code` | ⛔ `not implemented` | - | WF-005 延后(管理员专属,红线 8) |

### 1.4 HTTP 路由([handler.go:49-63](../../backend/internal/workflow/handler.go#L49-L63))

| 方法 | 路径 | 用途 |
|---|---|---|
| GET | `/workflows` | 列表 |
| POST | `/workflows` | 新建(同时建 v1 draft) |
| GET/PATCH/DELETE | `/workflows/:id` | 详情/改元数据/删除 |
| GET | `/workflows/:id/versions` | 版本列表 |
| GET | `/workflows/:id/versions/:version` | 取某版本 DSL |
| POST | `/workflows/:id/versions` | 保存新版本 DSL |
| POST | `/workflows/:id/versions/:version/publish` | 发布版本 |
| POST | `/workflows/:id/runs` | 运行(非流式) |
| POST | `/workflows/:id/runs/stream` | 运行(SSE 流式) |
| GET | `/workflow-runs/:run_id` | 运行详情(含 steps) |
| GET | `/workflow-runs/:run_id/steps` | 步骤列表 |

---

## 2. 执行流程图

### 2.1 端到端时序(前端点击"运行" -> SSE -> 渲染)

```mermaid
sequenceDiagram
  participant U as Canvas.vue
  participant SSE as sse.ts (streamPostRaw)
  participant H as Handler.runWorkflowStream
  participant S as Service.StartRunStream
  participant E as Engine.Execute (goroutine)
  participant DB as repo -> Postgres

  U->>SSE: onRun(): POST /workflows/:id/runs/stream {inputs}
  SSE->>H: SSE 请求 + Bearer JWT
  H->>S: StartRunStream(ctx, id, uid, req)
  S->>DB: 取 workflow + 权限校验(owner/admin)
  S->>DB: 解析 version(req.Version 或 active)
  S->>DB: CreateRun(uuid, status=running, inputs)
  S->>DB: 取 version DSL
  S->>E: Execute(ctx, run, dsl)  %% 内部起 goroutine
  E-->>S: 返回 <-chan StepEvent
  S-->>H: run, events
  H-->>SSE: event: run_start {run_id, workflow_id}
  Note over E: goroutine 内: topoSort -> 按拓扑序逐节点执行
  E-->>H: ch <- step_start / step_end / step_error
  H-->>SSE: 逐条 SSEvent(type, ev) + Flush
  Note over U,SSE: onEvent 回调 -> push runEvents[] -> 响应式渲染日志
  E-->>H: ch <- done (或 error)
  H-->>SSE: event: done / error -> 关闭流
  SSE-->>U: 流结束
  opt 用户点"停止"
    U->>SSE: runCtrl.abort()
    SSE->>H: 请求 ctx.Done() -> 停止推送(引擎 ctx 取消,中止后续节点)
  end
```

### 2.2 引擎内部循环(`Engine.Execute`,[engine.go:52-123](../../backend/internal/workflow/engine.go#L52-L123))

```mermaid
flowchart TD
  A(["Execute(ctx, run, dsl)"]) --> B["topoSort(dsl)<br/>Kahn 算法 + 环检测"]
  B -->|err / 有环| B1["UpdateRun(failed, invalid_dsl)<br/>return nil, err"]
  B -->|ok| C["ch := make(chan StepEvent, 32)<br/>go func()"]
  C --> D["vars := {'start': run.Inputs}"]
  D --> F{"遍历 order[ ]<br/>且未 failed?"}
  F -->|否,全部成功| G["out := vars['end']<br/>UpdateRun(succeeded, out)<br/>ch <- done"]
  F -->|是| H["findNode + CreateStep(running)<br/>ch <- step_start"]
  H --> J["execNode(ctx, node, vars)<br/>按类型分发"]
  J --> K{"err ?"}
  K -->|err| L["failed=true<br/>UpdateStep/Run(failed)<br/>ch <- step_error + error<br/>return"]
  K -->|ok| M["vars[nodeID] = out<br/>UpdateStep(succeeded)<br/>ch <- step_end"]
  M --> F
  G --> N(["close(ch)"])
  L --> N
```

### 2.3 节点执行分发(`execNode`,[engine.go:126-149](../../backend/internal/workflow/engine.go#L126-L149))

```mermaid
flowchart LR
  Exec["execNode(node, vars)"] --> Sw{"node.Type"}
  Sw -->|start| S1["return vars['start']<br/>(= run.Inputs)"]
  Sw -->|end| S2["collectUpstream(vars)<br/>汇总所有节点输出"]
  Sw -->|llm| S3["resolveVars(prompt)<br/>-> resolver.ResolveByModelID<br/>-> prov.Chat<br/>-> {content, tokens}"]
  Sw -->|retrieval| S4["resolveVars(query)<br/>-> retriever.Retrieve<br/>-> {hits[], query}"]
  Sw -->|if_else| S5["resolveVars(condition)<br/>非空/非 false -> 'true'<br/>-> {branch}"]
  Sw -->|variable_assigner| S6["resolveVars(assignments)<br/>-> out map"]
  Sw -->|http| S7["resolveVars(url/headers/body)<br/>http.Do(30s)<br/>-> {status_code, body, headers}"]
  Sw -->|code| S8["⛔ not implemented<br/>(WF-005, admin-only)"]
```

---

## 3. 关键设计点

1. **DAG 调度 = 拓扑序串行执行**(非真正并行 goroutine)。
   [engine.go:72](../../backend/internal/workflow/engine.go#L72) 是 `for i, nodeID := range order` 串行跑;`if_else` 靠输出 `branch` 字段 + 边的 `source_handle` 表达路由,但 `topoSort` 目前**未按 handle 裁剪分支**--所有节点都会被执行(简化实现,分支语义不完整,见 §7)。

2. **变量传递**:`{{node_id.field}}` 占位,由 `resolveVars` 在引擎层统一替换([engine.go:402](../../backend/internal/workflow/engine.go#L402));节点执行器只拿纯字符串。`context.go` 的 `ExecutionContext` 是这套机制的线程安全升级版(immutable `Set` + 递归 `ResolveMap`),为并行分支做准备,**但尚未接线**(见 §7)。

3. **SSE 事件协议**:`run_start` -> (`step_start` -> `step_end`|`step_error`)* -> `done`|`error`。
   前端 `streamPostRaw` 透传所有事件名([sse.ts:64](../../web/src/api/sse.ts#L64)),Canvas 据此渲染日志([Canvas.vue:136-151](../../web/src/views/workflows/Canvas.vue#L136-L151))。

4. **ctx 生命周期**:
   - 流式 `StartRunStream` 用**请求 ctx**(客户端断开即停,省 LLM 调用,[service.go:328](../../backend/internal/workflow/service.go#L328))。
   - 非流式 `StartRun` 用 `context.Background()` + 5min 超时([service.go:279](../../backend/internal/workflow/service.go#L279)),且 `cancel` 存在泄漏(注释自述,见 §7)。

5. **LLM 合规**:LLM 节点经 `ProviderResolver` 取已装饰 Provider([engine.go:168](../../backend/internal/workflow/engine.go#L168)),满足 [CLAUDE.md](../../CLAUDE.md) §7 红线 10(不裸调 SDK)。

---

## 4. SSE 事件结构

`StepEvent`([engine.go:39-48](../../backend/internal/workflow/engine.go#L39-L48)):

| 字段 | 说明 |
|---|---|
| `Type` | `step_start` / `step_end` / `step_error` / `done` / `error` |
| `NodeID` / `NodeType` | 节点标识(`done`/`error` 时空) |
| `Outputs` | `step_end` 时节点输出 map |
| `Status` / `Code` / `Message` | 状态/错误码/错误信息 |
| `RunID` | `done`/`error` 时回填 |

Handler 推送:[handler.go:294-306](../../backend/internal/workflow/handler.go#L294-L306),`c.SSEvent(ev.Type, ev)` + `Flush`;收到 `done`/`error` 或 `ctx.Done()`(客户端断开)即停止。

错误码分类:`classifyNodeErr`([engine.go:418](../../backend/internal/workflow/engine.go#L418))--含 "not found"/"missing" -> `validation_failed`,否则 `node_failed`。

---

## 5. 前端架构

```mermaid
flowchart LR
  List["List.vue"] -->|CRUD| ApiWF["api/workflows.ts"]
  Canvas["Canvas.vue"] -->|load/getWorkflow| ApiWF
  Canvas -->|saveVersion/publish| ApiWF
  Canvas -->|onRun 流式| ApiSSE["api/sse.ts<br/>streamPostRaw"]
  ApiWF -->|REST /api| Backend[("Go 后端")]
  ApiSSE -->|SSE POST /runs/stream| Backend
  subgraph CanvasState["Canvas.vue 响应式状态"]
    D["dslText (DSL JSON)"]
    RI["runInput (inputs JSON)"]
    RE["runEvents[] (事件日志)"]
    RC["runCtrl: AbortController"]
  end
  ApiSSE -.->|onEvent push| RE
  RC -.->|abort 中断| ApiSSE
```

- `streamPostRaw`([sse.ts:64](../../web/src/api/sse.ts#L64)):基于 `@microsoft/fetch-event-source`,POST + `Authorization` header + `AbortController` 中断;透传所有 event 名(因 workflow 事件名非 chat 标准集)。
- DSL 序列化:`parseDSL()`([Canvas.vue:94](../../web/src/views/workflows/Canvas.vue#L94))把 textarea 文本 `JSON.parse` 成 `WorkflowDSL`,传 `saveVersion`/`publishWorkflowVersion`。

---

## 6. API 类型契约

> 前后端类型对齐,前端类型源 [web/src/api/workflows.ts](../../web/src/api/workflows.ts),后端 [dto.go](../../backend/internal/workflow/dto.go)。完整 OpenAPI 见 [openapi.yaml](openapi.yaml)。

DSL 结构([dto.go:8-28](../../backend/internal/workflow/dto.go#L8-L28)):

```go
type DSLNode struct {
  ID   string         `json:"id"`
  Type NodeType       `json:"type"`       // start/end/llm/retrieval/http/if_else/variable_assigner/code
  Data map[string]any `json:"data"`       // 节点配置(model_id/prompt/query/url/condition...)
}
type DSLEdge struct {
  ID          string `json:"id,omitempty"`
  Source      string `json:"source"`
  Target      string `json:"target"`
  SourceHandle string `json:"source_handle,omitempty"` // if_else 分支标识
  TargetHandle string `json:"target_handle,omitempty"`
}
type DSL struct {
  Nodes []DSLNode `json:"nodes"`
  Edges []DSLEdge `json:"edges"`
}
```

`RunReq`([dto.go:51](../../backend/internal/workflow/dto.go#L51)):`{ version?: number, inputs?: map }`。

---

## 7. 已知偏差与技术债(含触发条件)

> 遵循 [documentation-standard.md](../../.claude/documentation-standard.md):不写无期限"后续完善",每项给触发条件。

| # | 偏差 | 现状 | 触发修复条件 |
|---|---|---|---|
| T1 | `ExecutionContext` 黑板未接入引擎 | [context.go](../../backend/internal/workflow/context.go) 已实现但 [engine.go](../../backend/internal/workflow/engine.go) 仍用 `vars` map + `resolveVars` | **引入并行分支执行时**必须接线(immutable `Set` 是并行无 data race 的前提);接线时删除 `resolveVars`,改用 `ResolveMap` 在 `execNode` 前统一解析 `node.Data` |
| T2 | `if_else` 分支未裁剪 | `topoSort` 不识别 `source_handle`,所有节点都执行,`branch` 输出仅记录不路由 | **用户实际使用 if_else 构建二分支工作流时**;修复需在 topoSort 后按 `branch` 结果跳过非活跃分支下游 |
| T3 | 非流式 `StartRun` 的 `cancel` 泄漏 | [service.go:285](../../backend/internal/workflow/service.go#L285) 注释自述 `_ = cancel`,5min 后靠 timer 自动 cancel | **接入 `context.AfterFunc` 在引擎 done 后主动 cancel**,或非流式运行统一改走流式内部实现 |
| T4 | `code` 节点未实现 | [engine.go:145](../../backend/internal/workflow/engine.go#L145) 返回 `not implemented` | 按 [workflow-module-design.md](workflow-module-design.md) §9 推进顺序 WF-005;实现须 admin-only([CLAUDE.md](../../CLAUDE.md) §7 红线 8),普通用户不能创建/编辑 |
| T5 | 画布为 JSON 编辑器(非可视化) | [Canvas.vue](../../web/src/views/workflows/Canvas.vue) 文本框 | 设计决策(红线 7 降级),非债;**升级触发条件**:引擎 + 7 节点稳定后,单人有富余带宽再评估 @vue-flow |

---

## 8. 变更记录

- **2026-07-09**:首版。补齐 workflow 域代码架构图、执行流程图(端到端时序 / 引擎循环 / 节点分发)、前端架构图;记录 5 项技术债(T1-T5)及触发条件。规则不重复,链接 [workflow-module-design.md](workflow-module-design.md) / [.claude/architecture.md](../../.claude/architecture.md) / [CLAUDE.md](../../CLAUDE.md)。
