# Hify 目录规范

> 适用范围：仓库顶层目录、Go 后端、Vue 前端、Parser、部署、脚本、测试资产与开发文档。  
> 参考原则：吸收社区 Go 项目目录实践，但以 `CLAUDE.md`、`.claude/architecture.md`、`.claude/code-organization.md` 为更高优先级。  
> 核心判断：目录用于表达边界和职责，不用于提前占位或展示“架构感”。

## 1. 设计原则

- **Hify 约束高于通用模板**：社区常见目录可以参考，但不得突破 Hify 的模块化单体、单人维护、Docker Compose、本地部署边界。
- **只创建有真实使用者的目录**：没有代码、脚本、生成物或明确维护者时，不创建空目录。
- **目录表达职责边界**：看到目录名应能判断“这里放什么、不放什么、由谁使用”。
- **业务优先按域组织**：Go 后端业务代码以 `backend/internal/<domain>/` 为核心，不按 controller/service/repository 横向切大目录。
- **可选目录按需启用**：`api/`、`configs/`、`scripts/`、`tools/`、`test/`、`examples/` 只有满足准入条件才创建。
- **目录变更要同步文档**：影响产品边界、部署形态、中间件、后端架构时，先更新 `CLAUDE.md` 或对应 `.claude/*.md`。

## 2. 仓库顶层目录

```text
Hify/
├── backend/        # Go 主服务：API、SSE、Agent、Workflow、RAG
├── web/            # Vue3 前端
├── parser/         # Python 文档解析服务，可选但独立
├── deployments/    # Docker Compose、Caddyfile、部署样例
├── docs/           # 面向人类的设计、评审、运维文档
├── .claude/        # 面向 AI 的项目规则、规范、skills
├── scripts/        # 可选：跨组件开发/运维脚本
├── tools/          # 可选：开发工具声明或安装辅助
├── test/           # 可选：跨服务端到端测试资产
├── CLAUDE.md       # 产品宪法与最高约束
└── README.md       # 项目概览与快速开始
```

### 顶层目录规则

- `backend/`、`web/`、`parser/`、`deployments/`、`docs/`、`.claude/` 是 Hify 的主目录。
- `scripts/` 只放跨组件脚本，如本地启动、备份、生成证书、批量检查；单个 Go 服务内部脚本优先放 `backend/scripts/`。
- `tools/` 只放开发工具相关内容，如工具版本说明、安装脚本、`tools.go`；不得放业务代码。
- `test/` 只放跨服务 E2E 测试资产、测试数据生成器、黑盒测试脚本；普通 Go 单元测试仍与源码同目录。
- 顶层不创建 `pkg/`、`api/`、`configs/`、`build/`、`examples/`，除非满足本文第 6 节准入条件。

## 3. Go 后端目录

```text
backend/
├── cmd/
│   ├── server/main.go       # HTTP API / SSE 服务入口
│   └── worker/main.go       # asynq worker 入口
├── internal/
│   ├── app.go               # 组装根：集中 NewService(...) 和依赖注入
│   ├── router.go            # 路由聚合：只调用各域 Handler.Register
│   ├── provider/            # 模型供应商管理
│   ├── agent/               # Agent 配置与 Function Calling runner
│   ├── chat/                # 对话、会话、消息
│   ├── rag/                 # 知识库、文档、chunk、检索
│   ├── workflow/            # 工作流引擎
│   │   └── nodes/           # 唯一允许的域内子目录：工作流节点实现
│   ├── mcp/                 # MCP 工具接入
│   ├── user/                # 用户、登录、角色
│   ├── apikey/              # API Key 管理
│   ├── llm/                 # 跨域共享：LLM Provider 抽象与可靠性装饰器
│   └── platform/            # 基础设施：DB、Redis、config、logger、middleware、httpx
├── migrations/              # Postgres SQL 迁移
├── api/                     # 可选：OpenAPI 生成物或协议描述
├── configs/                 # 可选：配置样例，不放真实密钥
├── scripts/                 # 可选：后端专用开发/迁移/生成脚本
├── go.mod
├── Makefile
└── Dockerfile
```

### `cmd/`

- 只放可执行程序入口，每个二进制一个子目录。
- `main.go` 只负责读取配置、初始化基础设施、调用 `internal/app.go`、启动进程。
- 禁止在 `cmd/` 写业务逻辑、SQL、HTTP handler、LLM 调用细节。

### `internal/`

- Hify 后端私有应用代码全部放在 `internal/`。
- 业务功能优先进入既有域；新建域必须符合 `.claude/code-organization.md` 的“新建域标准流程”。
- 业务域之间不得 import 对方具体 `Service`；跨域能力由调用方声明 interface，在 `app.go` 注入实现。

### `migrations/`

- 只放 Postgres 迁移文件。
- 命名、字段、索引、分页相关规则遵循 `docs/dev/database-design-spec.md`。
- 迁移脚本不得依赖运行时业务代码。

## 4. `internal/` 业务域规范

每个业务域默认平铺文件，不按 `controller/`、`service/`、`repository/` 再拆子目录：

```text
backend/internal/<domain>/
├── model.go       # GORM 模型，数据库视图
├── repo.go        # 数据访问，GORM / SQL
├── service.go     # 业务编排，对外 Service
├── handler.go     # Gin handler 与 Register
├── dto.go         # 请求/响应 DTO
├── errors.go      # 域错误
└── *_test.go      # 单元测试
```

## 5. 共享目录边界

### `backend/internal/platform/`

只能放技术基础设施：

- `db/`：GORM/Postgres 初始化。
- `redis/`：Redis client 初始化。
- `config/`：Viper/godotenv 配置读取。
- `logger/`：`slog` 初始化与字段工具。
- `middleware/`：Gin middleware，如 recover、CORS、鉴权、限流。
- `httpx/`：统一响应、错误映射、HTTP 辅助。

禁止放业务规则、业务 DTO、业务 service。

### `backend/internal/llm/`

只能放 LLM 抽象、厂商适配和可靠性装饰器：

- Provider interface。
- OpenAI compatible / Claude / Gemini / Ollama 适配。
- Timeout / Retry / Breaker / Bulkhead / Metrics 装饰器。
- 错误分类与流式抽象。

业务域不得绕过 provider 服务直接 new 裸 LLM client。

## 6. 可选目录准入条件

### `pkg/`

默认不创建。只有同时满足以下条件才允许：

- 代码确实要被仓库外部 Go module import。
- API 稳定，愿意承担兼容性成本。
- 无法放在 `internal/` 或独立仓库中更合理。

Hify 当前阶段通常不需要 `pkg/`。

### `api/`

可用于：

- OpenAPI 生成文件。
- API schema 或协议描述。
- 与后端代码生成相关的输入/输出。

禁止把 handler、DTO、业务实现放进 `api/`。

### `configs/`

可用于：

- 配置样例，如 `config.example.yaml`。
- 本地开发默认配置模板。

禁止放真实密钥、生产配置、用户私有配置。Hify 默认优先环境变量。

### `scripts/`

可用于：

- 可重复执行的开发、构建、迁移、备份、检查脚本。
- 脚本必须幂等或在注释中说明副作用。

禁止把长期业务逻辑藏在脚本里。

### `tools/`

可用于：

- 开发工具版本锁定。
- 工具安装辅助。
- Go 项目可用 `tools.go` 管理代码生成工具依赖。

禁止成为杂物目录。

### `test/`

可用于：

- 跨服务 E2E 测试。
- 黑盒测试脚本。
- 测试数据生成器。

普通 Go 单元测试必须与源码同目录；repo 集成测试按 Go build tag 或命名约定隔离。

### `examples/`

默认不创建。仅当需要给内部用户提供可运行示例时使用，且示例不得包含真实密钥、真实文档、内部数据。

## 7. 前端目录

```text
web/
├── src/
│   ├── api/          # 后端接口封装，禁止页面直接写 raw endpoint
│   ├── components/   # 通用组件
│   ├── views/        # 页面级视图，按业务模块分组
│   ├── stores/       # Pinia store
│   ├── router/       # Vue Router
│   └── utils/        # 通用工具函数
├── vite.config.ts
└── package.json
```

- 业务页面放 `views/<module>/`。
- 可复用 UI 放 `components/`。
- API 请求只从 `src/api/` 暴露。
- 不因单个页面方便而新建全局目录；三个以上模块复用再抽公共组件或工具。

## 8. Parser 与部署目录

### `parser/`

- 只负责文档解析：PDF、Word、Markdown、TXT 等转文本/块。
- 不连接主数据库，不承载用户、应用、Workflow、RAG 检索业务。
- 与 Go 主服务通过 HTTP API 通信。

### `deployments/`

- 默认只维护 Docker Compose、Caddyfile、环境变量样例。
- 新增 Helm、K8s、Ingress、Prometheus 等部署体系前，必须先更新 `CLAUDE.md`。
- 部署文件不得内嵌真实密钥。

## 9. 禁止事项

- 禁止照搬通用 Go layout 模板创建一批空目录。
- 禁止用目录拆分替代架构设计；先明确职责，再建目录。
- 禁止在 `backend/internal/` 根目录直接放业务代码。
- 禁止业务代码进入 `cmd/`、`platform/`、`llm/`、`migrations/`、`api/`。
- 禁止按技术层横向拆业务目录，如全局 `controllers/`、`services/`、`repositories/`。
- 禁止在未更新 `CLAUDE.md` 前新增中间件、部署平台或独立服务目录。
- 禁止提交真实 `.env`、密钥、dump、上传文件样本。

## 10. AI 建目录决策树

新增目录前按顺序判断：

1. 这是业务能力吗？
   - 是：优先放入 `backend/internal/<existing-domain>/`。
   - 否：继续判断。
2. 这是基础设施能力吗？
   - 是：放入 `backend/internal/platform/` 或 `backend/internal/llm/`，且不得包含业务规则。
   - 否：继续判断。
3. 这是可执行入口吗？
   - 是：放入 `backend/cmd/<binary>/`。
   - 否：继续判断。
4. 这是迁移、脚本、配置、协议、测试资产吗？
   - 迁移：`backend/migrations/`。
   - 脚本：`scripts/` 或 `backend/scripts/`。
   - 配置样例：`configs/` 或 `backend/configs/`。
   - API schema：`api/` 或 `backend/api/`。
   - E2E 资产：`test/`。
5. 是否需要新中间件、部署组件、服务边界？
   - 是：先更新 `CLAUDE.md` 并通过自审。
6. 是否只是为了“以后可能用”？
   - 是：不要创建。

## 11. AI 执行检查清单

- [ ] 新目录有明确使用者和职责说明。
- [ ] 没有创建空目录或模板化占位目录。
- [ ] 业务代码仍按 `backend/internal/<domain>/` 组织。
- [ ] 没有新增全局 `controllers/`、`services/`、`repositories/`。
- [ ] `cmd/` 只放入口，`platform/` 和 `llm/` 不含业务规则。
- [ ] `pkg/`、`api/`、`configs/`、`scripts/`、`tools/`、`test/` 满足准入条件。
- [ ] 新部署组件或中间件已先更新 `CLAUDE.md`。
- [ ] 示例、配置、脚本不包含真实密钥或内部数据。
