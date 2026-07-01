# Hify — 团队内部 AI Agent 平台

> 本文档是 Hify 项目的"宪法":定义产品边界、功能范围、技术选型与运维方案。
> 所有后续开发决策必须与本文档一致;若需偏离,先更新本文档。

---

## 一、产品定义

### 1.1 一句话定位

**Hify 是一个面向团队内部的、可本地部署的、简化版 AI Agent 开发平台**(对标 Dify,但只保留团队内部真正需要的核心能力)。

### 1.2 核心约束

| 维度 | 取值 |
|---|---|
| 开发人员 | **1 人** |
| 目标用户规模 | **20-50 人**(内部团队、熟人圈) |
| 部署形态 | **本地部署 / 私有化**,Docker Compose 单机起 |
| 开源/闭源 | 内部项目,暂不开源 |
| 商业化 | 无,纯内部生产力工具 |

### 1.3 设计原则

1. **能用成熟轮子绝不造**:LLM SDK、文档解析、向量库、对话组件都用现成的。
2. **能少一个组件绝不多**:Postgres 一专多能(关系数据 + 向量),不引入 ES/Qdrant/MongoDB。
3. **能本地跑通绝不上云**:全栈可在一台开发机 docker-compose 起来。
4. **砍掉一切"为规模、为生态、为陌生用户"的能力**,保留"为内部团队真正解决问题"的能力。
5. **单人维护友好**:类型安全、编译期检查、依赖最小化、文档自动生成。

---

## 二、功能范围(MoSCoW)

> 完整功能规划来自对 Dify 模块的逐项裁剪。

### 2.1 🟢 必做(MVP 核心)

| 模块 | 范围 | 备注 |
|---|---|---|
| **应用类型** | 聊天助手 / Agent / 简化 Workflow | Text Generator 用 Chatbot 单轮替代;Chatflow 不做 |
| **模型管理** | 多供应商接入 + Key 配置(LLM + Embedding 两类) | Rerank/TTS/STT/Moderation 全砍 |
| **知识库 + RAG** | 本地文件上传(PDF/Word/MD/TXT)+ 向量检索 | 不做 Notion/网页同步;不做混合检索/Rerank |
| **Prompt 编辑 + 调试** | 单页编辑器 + 实时预览 | 不做版本管理、不做多模型并排对比 |
| **Agent 工具调用** | **只做 Function Calling 模式** | 不做 ReAct |
| **Workflow 节点** | LLM / 知识检索 / HTTP / IF-ELSE / 代码执行 / 变量赋值 / 开始结束 | 共 7 个节点 |
| **API 服务** | RESTful API + SSE 流式 + API Key 鉴权 | 内部系统集成靠这个 |
| **会话日志** | 输入/输出/Token/耗时/错误,按用户和应用过滤 | 标注、反馈、Langfuse 集成全砍 |
| **用户与登录** | 单工作区 + 用户名密码 + 两个角色(管理员/普通) | 不做多租户、不做 SSO |
| **本地部署** | Docker Compose,5 个容器 | Helm/K8s 不做 |

### 2.2 🟡 二期(MVP 之后看反馈)

- Chatflow(对话工作流)
- 内置工具集合(Web 搜索、HTTP 调用之外的)
- 自定义工具(OpenAPI 导入)
- WebApp 嵌入/分享链接
- 用户反馈(👍/👎 + 标注)
- 多检索模式 / Rerank
- Workflow 高级节点(迭代、并行分支、问题分类、参数提取)
- Prompt 版本管理 / 多模型并排对比

### 2.3 🔴 直接砍掉(永远不做或非常晚期)

| 模块 | 砍掉理由 |
|---|---|
| 插件市场 / Plugin 机制 | 单人无法维护生态,内部团队也不需要"市场" |
| 多租户工作区 | 50 人内部团队是单租户场景 |
| SSO / 审计日志 / 资源配额 | 企业级治理,内部熟人团队不需要 |
| ReAct Agent 模式 | Function Calling 已能覆盖 |
| Speech-to-Text / TTS / Moderation | 内部 Agent 平台几乎用不到 |
| 渠道集成(企微/飞书/Slack/Discord) | 让用户通过 API 自己接,反而更灵活 |
| Langfuse / LangSmith 集成 | 自己的日志够用 |
| 模型负载均衡 / Key 池 | 50 人量级用不到 |
| 复杂分段策略(父子分段、问答分段) | 固定分段已能解决 80% 场景 |
| 知识库元数据过滤 / 细粒度权限 | 内部团队信任度高,所有人能看所有知识库 |

### 2.4 角色权限矩阵

> 仅两个角色,简单到不需要 RBAC 框架,中间件里硬编码即可。

| 能力 | 管理员(admin) | 普通用户(user) |
|---|---|---|
| 用户增删 / 重置密码 | ✅ | ❌ |
| 模型供应商 + API Key 配置 | ✅ | ❌ 只能使用,不能查看 Key |
| 创建 / 编辑 / 删除 应用 | ✅(全部) | ✅ 仅自己创建的 |
| 创建 / 编辑 / 删除 知识库 | ✅(全部) | ✅ 仅自己创建的 |
| 调用任何应用 / 知识库 | ✅ | ✅(内部信任,默认全员可读) |
| **Workflow 代码执行节点**(创建/编辑) | ✅ | ❌(见 §7 红线 8) |
| 查看会话日志 | ✅(全部用户) | ✅ 仅自己 |
| API Key 创建 / 撤销 | ✅(任意用户的) | ✅ 仅自己 |

### 2.5 非功能性目标(显式声明做不到/不追求)

避免后期被自己说服上 K8s / 高可用 / 极致性能:

- ❌ 不追求高可用(单机部署,挂了重启即可)
- ❌ 不追求多机分布式
- ❌ 不追求 P99 < 100ms(LLM 调用本身就秒级)
- ❌ 不追求 5 个 9 数据可靠性(每日 dump 7 天保留够用)
- ✅ 追求"团队内部 95% 时间能用、能查、能改"

---

## 三、技术选型

### 3.1 整体架构

```
┌──────────────────────────────────────────────────────────┐
│                     用户浏览器                              │
└──────────────────────────────────────────────────────────┘
                         ↓ HTTPS
┌──────────────────────────────────────────────────────────┐
│       Caddy (反向代理 + 自动 HTTPS + 静态文件托管)            │
└──────────────────────────────────────────────────────────┘
              ↓                              ↓
   ┌──────────────────┐         ┌──────────────────────────┐
   │  Vue3 静态资源     │         │   Go 主服务 (Gin)          │
   │  (Caddy 直接托管)  │         │   - REST API              │
   └──────────────────┘         │   - SSE 流式               │
                                │   - Agent / Workflow 引擎  │
                                │   - RAG 检索                │
                                └──────────────────────────┘
                                  ↓        ↓        ↓
                ┌──────────────┐ ┌──────────────┐ ┌──────────────────┐
                │  Postgres 16 │ │  Redis 7     │ │ Python 解析服务    │
                │  + PgVector  │ │ (缓存+队列)   │ │ (FastAPI + 文档)  │
                └──────────────┘ └──────────────┘ └──────────────────┘
                                                          ↑
                                              (可选,只解析文档)
```

**5 个容器**:Caddy / Go 主服务 / Postgres / Redis / Python 解析服务(可选)

### 3.2 选型决策记录

- **后端选 Go 而非 FastAPI/Spring Boot**:开发者擅长 Go;Go 在 Workflow 引擎/SSE 流式/部署体积/编译期类型检查上对单人项目更有优势;AI 生态短板(LLM SDK、文档解析)用"OpenAI 兼容协议统一抽象 + Python 微服务委托文档解析"绕过。
- **前端选 Vue 3 而非 React**:中后台场景 Element Plus 比 Antd 更稳;单人维护 Vue 3 心智负担更低。
- **数据库选 Postgres + PgVector 而非 MySQL**:Hify 把 RAG 列为 MVP 必做能力,**向量检索是 PG 相对 MySQL 唯一存在数量级差距的能力**——PG 内一行 SQL 即可做带索引的近似最近邻,MySQL 8 必须 Go 端暴力余弦,且会随知识库增长线性退化。次要收益:JSONB + GIN 索引让 Workflow DSL/应用 config 后期可结构化查询。运维熟悉度的劣势用"docker-compose 当容器、不做 DBA 资产"绕过。
- **不引入独立向量库**:Qdrant/Milvus/Weaviate 在 50 人体量是过度工程化,多一个组件 = 多一份运维负担;PgVector 已能覆盖。
- **文档解析独立成 Python 微服务**:Go 生态在复杂 PDF/Word 解析上是真痛点,unstructured 一把梭最省事。

### 3.3 前端技术栈

| 类别 | 选型 | 备注 |
|---|---|---|
| 框架 | Vue 3 (3.4+) + Composition API + `<script setup>` | |
| 构建 | Vite 5.x | |
| 语言 | TypeScript 5.x | |
| 包管理 | pnpm 9.x | |
| UI 组件库 | **Element Plus** | |
| 图标 | @iconify/vue | |
| CSS 引擎 | UnoCSS | 原子类布局/间距,颜色走 token |
| 状态管理 | Pinia | |
| 路由 | Vue Router 4 | |
| HTTP | Axios + 自封装拦截器 | |
| SSE | @microsoft/fetch-event-source | POST+header+中断 |
| 对话 UI | vue-advanced-chat(或自拼) | |
| Markdown | markdown-it + highlight.js | 对话渲染 |
| 日期 | dayjs | 日志/时间 |
| **流程图编辑器** | **@vue-flow/core**(Workflow 画布) | |
| JSON 编辑器 | vue-json-editor-vue3 | |
| Lint | ESLint + Prettier(antfu/eslint-config) | |
| Git Hook | simple-git-hooks + lint-staged | |
| API 类型 | openapi-typescript(从 Go 后端反推) | |
| Mock | MSW | dev Service Worker 拦截 |

### 3.4 后端技术栈(Go)

| 类别 | 选型 | 备注 |
|---|---|---|
| 语言 | **Go 1.22+** | |
| Web 框架 | **Gin** | 不选 Echo/Fiber 是为了避免冷门坑 |
| 配置 | Viper + godotenv | |
| 日志 | **slog**(标准库)+ lumberjack | 不要再装 zap |
| 校验 | go-playground/validator | |
| ORM | **GORM v2**(postgres dialect) | 单人项目首选 |
| Postgres 驱动 | jackc/pgx/v5(GORM 底层) | |
| 迁移 | golang-migrate(`postgres://` driver) | |
| Redis | go-redis/v9 | |
| **PgVector** | pgvector-go + GORM 自定义类型 | 向量字段直接当成 GORM 字段写 |
| JWT | golang-jwt/jwt/v5 | |
| 密码哈希 | crypto/bcrypt | |
| 限流 | uber-go/ratelimit 或 Redis + Lua | |
| **OpenAI 兼容 SDK** | **sashabaranov/go-openai** | ⭐ 通义/智谱/DeepSeek/Kimi/Ollama/vLLM 均通过此 SDK 接入;统一通过 `llm.WrapWithReliability` 封装超时/重试/熔断/Bulkhead,详见 [.claude/llm-reliability.md](.claude/llm-reliability.md) |
| Anthropic SDK | anthropics/anthropic-sdk-go(官方) | 同样走 [.claude/llm-reliability.md](.claude/llm-reliability.md) 装饰器栈 |
| Google Gemini SDK | google/generative-ai-go(官方) | 同样走 [.claude/llm-reliability.md](.claude/llm-reliability.md) 装饰器栈 |
| **熔断器** | sony/gobreaker | LLM 调用容错四件套之一,见 [.claude/llm-reliability.md](.claude/llm-reliability.md) §2.4 |
| 国产非 OpenAI 兼容 | 自包 HTTP(resty) | 每家半天到一天 |
| Tokenizer | pkoukk/tiktoken-go | |
| 外部 HTTP Client | go-resty/resty/v2 | |
| Agent 引擎 | **自研**(200-300 行 FC loop) | |
| Workflow 引擎 | **自研**(goroutine + channel DAG) | |
| 代码执行沙箱 | 前期用 yaegi(只支持 Go);后期 Docker exec | 仅管理员可创建,见 §7 红线 8 |
| 任务队列 | **hibiken/asynq**(基于 Redis) | 自带 Web UI |
| 定时任务 | robfig/cron/v3 | |
| SSE | Gin 原生 c.Stream() | |
| WebSocket | gorilla/websocket(二期) | |
| Lint | golangci-lint | |
| 测试 | testing + stretchr/testify | |
| Mock | uber-go/mock | |
| API 文档 | swaggo/swag | |
| 热重载 | air | |
| Make 工具 | Makefile | |

> 💡 **关键技巧**:把"模型供应商"抽象成统一 interface,所有 OpenAI 兼容厂商共用一个实现,只换 baseURL + apiKey;这样接 10 家国产模型只要写 1 份代码。

### 3.5 数据存储

| 数据 | 存储 |
|---|---|
| 用户/应用/Prompt/知识库元数据/会话日志/Workflow DSL | **Postgres 16**(`JSONB` 存 DSL/config) |
| 文档向量 | **Postgres 16 + PgVector**:`embedding vector(N)` 类型 + IVFFlat 索引 |
| 缓存/异步任务队列/限流计数器 | **Redis 7** |
| 上传文件 | 本地磁盘(二期可换 MinIO) |

> **不引入**:Elasticsearch、Qdrant、Milvus、MongoDB、ClickHouse、MySQL。

#### Embedding 模型切换的硬约束 ⚠️

- **同一数据集只能绑定一个 embedding 模型**:不同模型产出的向量空间不可通约,混用必出现"看似检索成功、实际全是噪声"的诡异 bug。
- **`datasets.embedding_model` 与 `datasets.embedding_dim` 创建后不可修改**;若必须切模型 = 该数据集**全量重建**(删除所有 chunk,重新切片+ embedding)。
- 这条要在 UI / API 层硬拦,不要靠"用户自觉"。

### 3.6 文档解析微服务(Python,可选)

| 类别 | 选型 |
|---|---|
| 框架 | FastAPI + uvicorn |
| 包管理 | uv |
| 解析核心 | **unstructured**(支持 PDF/Word/PPT/HTML/邮件 等 20+ 格式) |
| OCR(可选) | paddleocr 或 tesseract |
| 接口 | `POST /parse` (multipart) → `{ text, metadata, chunks }` |
| 代码量 | 50-100 行 |

### 3.7 核心数据表(草案,Postgres DDL 风格)

```
users                  apps                    datasets
├─ id                  ├─ id                   ├─ id
├─ username            ├─ name                 ├─ name
├─ password_hash       ├─ type (chat/agent/wf) ├─ embedding_model  (不可改)
└─ role                ├─ config (JSONB)       ├─ embedding_dim    (不可改)
                       └─ owner_id             └─ owner_id

api_keys               messages(会话日志)       documents
├─ id                  ├─ id                   ├─ id
├─ key_hash            ├─ app_id               ├─ dataset_id
├─ user_id             ├─ user_id              ├─ filename
└─ scope(MVP 可砍)     ├─ input/output         ├─ status
                       ├─ tokens, cost         └─ raw_text
model_providers        └─ created_at
├─ id                  workflows(版本化)        document_chunks
├─ type (openai-like)  ├─ id                   ├─ id
├─ base_url            ├─ app_id               ├─ document_id
├─ api_key (encrypted) ├─ version              ├─ dataset_id
└─ enabled_models      └─ dsl (JSONB)          ├─ content
                                               ├─ embedding (vector)
                                               └─ metadata (JSONB)
tools(自定义工具,二期)
├─ id, name
├─ schema (JSONB)
└─ auth_config (JSONB)
```

**索引建议**:
- `document_chunks` 用 PgVector 的 IVFFlat 索引:`USING ivfflat (embedding vector_cosine_ops)`
- `document_chunks(dataset_id)`:检索时先按数据集过滤
- `messages(app_id, created_at DESC)`:日志查询主路径
- `api_keys(key_hash)`:鉴权热路径
- `apps(owner_id)`、`datasets(owner_id)`:权限过滤

---

## 四、目录结构

### 4.1 后端

> ⚠️ **后端代码组织详见**:
> - [.claude/architecture.md](.claude/architecture.md) —— 架构约束(边界与红线)
> - [.claude/code-organization.md](.claude/code-organization.md) —— **代码组织规范**(操作级模板:文件清单、各层职责、跨域调用三步骤、AI 编码前置自检)
>
> 本节只列骨架,所有"按域分包 / 域内文件分层 / 域间接口依赖 / 组装根"等强约束以 architecture.md 为准;具体每个文件该怎么写、import 怎么 import、接口怎么声明,以 code-organization.md 为准。

```
backend/
├── cmd/
│   ├── server/main.go              # HTTP 入口
│   └── worker/main.go              # asynq 异步任务入口(二期)
├── internal/
│   ├── app.go                      # ⭐ 组装根:所有 NewService(...) 集中在此
│   ├── router.go                   # ⭐ 路由聚合
│   │
│   ├── provider/                   # 域:模型供应商
│   ├── agent/                      # 域:Agent 配置 + Function Calling runner
│   ├── chat/                       # 域:对话引擎
│   ├── rag/                        # 域:知识库 + 检索
│   ├── workflow/                   # 域:工作流引擎
│   │   └── nodes/
│   ├── mcp/                        # 域:MCP 工具接入
│   ├── user/                       # 域:用户 + 鉴权
│   ├── apikey/                     # 域:API Key
│   │
│   ├── llm/                        # 跨域共享:LLM 抽象 interface
│   └── platform/                   # 平台基础设施(DB/Redis/log/config/middleware)
├── migrations/                     # SQL 迁移文件(Postgres 方言)
├── go.mod
├── Makefile
└── Dockerfile
```

**每个业务域的内部文件结构**(强制):
`model.go` / `repo.go` / `service.go` / `handler.go` / `dto.go` —— 详见 architecture.md §3。

### 4.2 前端

```
web/
├─ src/
│  ├─ api/                   # 后端接口封装
│  ├─ components/            # 通用组件
│  ├─ views/
│  │  ├─ apps/               # 应用列表/编辑
│  │  ├─ chat/               # 对话页
│  │  ├─ workflow/           # 工作流画布
│  │  ├─ datasets/           # 知识库
│  │  └─ settings/           # 模型配置/用户管理
│  ├─ stores/                # Pinia
│  ├─ router/
│  └─ utils/
├─ vite.config.ts
└─ package.json
```

### 4.3 顶层

```
Hify/
├─ backend/         # Go 主服务
├─ web/             # Vue3 前端
├─ parser/          # Python 文档解析微服务(可选)
├─ deployments/
│  ├─ docker-compose.yml
│  └─ Caddyfile
├─ docs/
└─ CLAUDE.md        # 本文档
```

---

## 五、容器化与运维

### 5.1 Go 主服务 Dockerfile(多阶段构建)

```dockerfile
# ---- Build stage ----
FROM golang:1.22-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o hify ./cmd/server

# ---- Runtime stage ----
FROM alpine:3.19
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=builder /app/hify .
COPY --from=builder /app/migrations ./migrations
EXPOSE 8080
CMD ["./hify"]
```

最终镜像 ~30MB。

### 5.2 Python 解析服务 Dockerfile

```dockerfile
FROM python:3.11-slim
RUN apt-get update && apt-get install -y libmagic1 poppler-utils tesseract-ocr \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY . .
CMD ["uvicorn", "main:app", "--host", "0.0.0.0", "--port", "8000"]
```

### 5.3 deployments/docker-compose.yml

> Compose 文件位于 `deployments/` 目录下，路径均以 `deployments/` 为当前目录计算。

```yaml
version: "3.9"

services:
  caddy:
    image: caddy:2-alpine
    ports:
      - "80:80"
      - "443:443"
    volumes:
      - ./Caddyfile:/etc/caddy/Caddyfile
      - ../web/dist:/srv
      - caddy_data:/data
      - caddy_config:/config
    depends_on:
      - api

  api:
    build: ../backend
    environment:
      DATABASE_URL: postgres://hify:hify@postgres:5432/hify?sslmode=disable
      REDIS_URL: redis://redis:6379
      PARSER_URL: http://parser:8000
    depends_on:
      postgres:
        condition: service_healthy
      redis:
        condition: service_started
    restart: unless-stopped

  postgres:
    image: pgvector/pgvector:pg16     # ⭐ 官方镜像直接带 pgvector 扩展
    environment:
      POSTGRES_USER: hify
      POSTGRES_PASSWORD: hify
      POSTGRES_DB: hify
    volumes:
      - pg_data:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD", "pg_isready", "-U", "hify"]
      interval: 5s
      timeout: 3s
      retries: 10

  redis:
    image: redis:7-alpine
    volumes:
      - redis_data:/data

  parser:
    build: ../parser
    restart: unless-stopped

volumes:
  caddy_data:
  caddy_config:
  pg_data:
  redis_data:
```

### 5.4 Caddyfile

```
hify.local {
    handle /api/stream/* {
        reverse_proxy api:8080 {
            flush_interval -1   # SSE 必须
        }
    }
    handle /api/* {
        reverse_proxy api:8080
    }
    handle {
        root * /srv
        try_files {path} /index.html
        file_server
    }
}
```

### 5.5 运维与开发辅助

| 用途 | 工具 |
|---|---|
| 后端热重载 | air |
| 前端代理后端 | Vite `server.proxy` |
| 数据库 GUI | DBeaver / TablePlus / pgAdmin |
| Redis GUI | RedisInsight |
| API 调试 | Bruno(代替 Postman) |
| Docker 日志 Web UI | dozzle |
| 任务队列监控 | asynq 自带 Web UI |
| 简单监控(后期) | Uptime Kuma |

> **不要前期上**:Prometheus、Grafana、ELK、Jaeger — 50 人内部场景过度工程化。

### 5.6 备份策略

- **Postgres**:每日 `pg_dump -Fc` 到本地磁盘,保留 7 天;关键时点手动快照(版本升级、迁移前)。
- **上传文件**:挂载到宿主机目录,纳入运维侧的目录级备份。
- **Redis**:无需备份(全是缓存与队列,丢了能重建)。

---

## 六、开发节奏与里程碑

### 6.1 工作量预估

| 阶段 | 内容 | 周期(每周 20-30 小时) |
|---|---|---|
| **阶段 0**(2 周) | 骨架 + 单轮对话 + 最简 RAG | 2 周 |
| **MVP**(§2.1 全部 🟢) | 含 Workflow 画布 + Agent + 多模型 + API | **3-4 个月**(从 0 起算) |
| **二期** | §2.2 中选择性补充 | 2-3 个月 |
| **稳定期** | 用户反馈驱动迭代 | 持续 |

> 阶段 0 只是"打通骨架的雏形",不等于 MVP 1.0。MVP 真正的复杂度在 Workflow 画布、Agent 引擎、Function Calling 工具体系上。

### 6.2 阶段 0(2 周)交付物

**Week 1:打通骨架**
1. Go 项目脚手架 + Gin + GORM + Postgres + 用户登录
2. 接入一个 LLM(OpenAI 兼容)+ 最简对话接口(SSE 流式)
3. Vue3 项目脚手架 + 登录页 + 一个能聊天的页面

**Week 2:跑通 RAG**
4. 知识库 CRUD + 文件上传(只支持 Markdown/TXT)
5. 分段 + Embedding + PgVector 入库
6. 检索(SQL `<=>` 余弦距离)+ 拼 Prompt + 流式返回

**两周末**:能登录、能聊天、能传文档问答的雏形。

---

## 七、约束与红线

1. **不引入新中间件**:除 Postgres / Redis / Caddy / 主服务 / 解析服务这 5 个进程外,新增任何中间件(MQ、ES、Qdrant、ClickHouse 等)都需要先更新本文档并通过自审。
2. **不做画布编辑器之外的"重前端"**:复杂前端工作量是单人项目最大陷阱。Workflow 画布之外,坚持表单 + 列表 + 详情的常规交互。
3. **不自研 Agent / RAG 框架**:能用 OpenAI 协议 + 简单 loop 解决,就不引入 LangGraph / eino 这种重型框架。
4. **不为陌生用户设计**:鉴权、限流、审计、配额等"防坏人"特性一律砍到最小。
5. **不追新版本**:Go / Vue / Postgres 都用稳定且广泛使用的小版本(Postgres 锁 16),踩坑成本最低。
6. **向量检索规模上限**:单数据集 chunk 数量预计 <10 万;触及 30 万启动方案升级评审(IVFFlat 调参 / HNSW / 升级到 Postgres 17+),不无声扛着。
7. **Workflow 画布 6 周里程碑**:从"开始做画布"算起 6 周内必须能跑通"开始 → LLM → 结束"最小三节点闭环(增删节点 + 连线 + 执行 + 调试态)。**逾期立刻降级为 YAML/JSON 编辑器 + 节点列表 UI**,不要在画布上无限投入——这是单人项目最常见的死亡陷阱。
8. **代码执行节点 = 管理员专属**:`代码执行` Workflow 节点(yaegi / Docker exec)只允许 admin 角色创建/编辑;普通用户只能调用包含此节点的已发布 Workflow,不能新建。MVP 阶段也可直接将该节点延后到二期。
9. **后端架构约束**:Go 后端代码组织遵循 [.claude/architecture.md](.claude/architecture.md) 与 [.claude/code-organization.md](.claude/code-organization.md) —— 模块化单体、按域分包、域间接口依赖、集中组装根。所有提交必须满足 architecture.md §14「Code Review 强制清单」与 code-organization.md §11「AI 编码前置自检清单」,跨域 import 须对照 architecture.md §12 放心 import 矩阵自检,且不得违反 §11 跨域边界硬约束(apps 表归属、应用类型分发、agent↔workflow 方向、middleware 不 import user)。模块依赖关系评审与风险分析见 [docs/dev/review-architecture.md](docs/dev/review-architecture.md)。违反需先更新对应约束文件并通过自审。
10. **LLM 调用必须走可靠性装饰器栈**:外部 LLM API(OpenAI / Claude / Gemini / Ollama)的所有调用必须通过 `provider.Service.Get(ctx, name)` 获取 `llm.Provider`(已包装 Timeout / Retry / Breaker / Bulkhead / Metrics 五层装饰器),**禁止**业务域直接 `llm.NewOpenAICompatible(...)` / 裸 SDK 调用。装饰器叠加顺序、错误分类决策表、流式特殊规则、默认参数与 LLM 调用专项 Code Review 清单详见 [.claude/llm-reliability.md](.claude/llm-reliability.md)。涉及 LLM 调用的 PR 必须额外打勾该文件 §8 强制清单。

---

## 八、开发规范索引

> 本节索引 Hify 的 AI 可执行开发规范。产品边界仍以本文档前文为准;具体编码时必须同时遵守对应规范文件。

### 8.1 规范文件

- [目录规范](.claude/directory-standard.md) —— 仓库、后端、前端、Parser、部署与文档目录放置规则。
- [编码规范](.claude/coding-standard.md) —— Go / Vue 编码、依赖、上下文、测试与敏感信息规则。
- [API 规范](.claude/api-standard.md) —— REST / SSE 路由、DTO、状态码、分页与 OpenAPI 规则。
- [日志规范](.claude/logging-standard.md) —— `slog` 结构化日志、字段、边界与敏感信息禁令。
- [错误码规范](.claude/error-code-standard.md) —— 统一错误响应、错误码命名与域错误映射。
- [文档规范](.claude/documentation-standard.md) —— 不同变更应更新的文档源头与同步规则。
- [开源规范](.claude/open-source-standard.md) —— 内部项目的开源卫生、许可证与公开前检查。
- [版本规范](.claude/versioning-standard.md) —— SemVer、Git tag、迁移和兼容性规则。
- [Commit 规范](.claude/commit-standard.md) —— 简化 Conventional Commits 与提交说明规则。
- [发布规范](.claude/release-standard.md) —— 发布前检查、发布说明、Tag 与回滚规则。

### 8.2 项目 Skills

> 计划放置于 `.claude/skills/hify-*`;当前会话权限策略会拦截写入 `.claude/skills/`,需在允许该目录写入后补齐。

- `.claude/skills/hify-add-api-endpoint/` —— 新增或修改 REST / SSE 接口时使用。
- `.claude/skills/hify-add-domain/` —— 确认需要新增后端业务域时使用。
- `.claude/skills/hify-review-change/` —— 评审架构、API、数据库、日志、错误和维护性时使用。
- `.claude/skills/hify-update-docs/` —— 架构、API、部署、数据库或规范变化需要同步文档时使用。
- `.claude/skills/hify-prepare-release/` —— 准备版本发布、Tag、发布说明和冒烟验证时使用。

---

## 九、文档维护

- 任何架构、技术栈、模块边界变更,**先改本文档,再写代码**。
- 每完成一个里程碑,在末尾追加"变更记录"。
- 本文档是 Hify 的"宪法",其他文档(API 文档、部署手册、ADR)从此处派生。

---

## 变更记录

- **2026-06-17(开发规范)**:新增 `.claude/*-standard.md` 开发规范文件,覆盖目录、编码、API、日志、错误码、文档、开源、版本、Commit、发布十类规则;新增 §8 开发规范索引;项目 Skills 设计列入索引,待当前环境允许写入 `.claude/skills/` 后补齐。
- **2026-06-15**:首版创建,确立产品定位、功能裁剪、Go + Vue 技术栈、Docker Compose 部署方案。
- **2026-06-16(早)**:数据库由 Postgres + PgVector 切换为 MySQL 8.x。
- **2026-06-16(晚)**:经选型评估**回滚到 Postgres + PgVector**——RAG 是 MVP 必做能力,PG 在向量检索上有数量级优势,运维熟悉度劣势用"docker-compose 当容器、不做 DBA 资产"绕过。同步加入:§2.4 角色权限矩阵、§2.5 非功能性目标、§3.5 embedding 切换硬约束、§7 红线 7(Workflow 画布 6 周降级)、§7 红线 8(代码执行节点权限)。
- **2026-06-16(架构)**:新增 [.claude/architecture.md](.claude/architecture.md) 后端架构约束文件,确立"模块化单体 + 按业务域分包 + 域内三层文件分层 + 接口在调用方声明 + 集中组装根"五条核心原则;§4.1 改为引用 architecture.md;§7 新增红线 9 引用架构约束。
- **2026-06-16(依赖评审)**:新增 [docs/dev/review-architecture.md](docs/dev/review-architecture.md) 模块依赖关系评审,梳理 5 层结构、5 类循环风险、放心 import 矩阵;architecture.md 增订 §11 跨域边界硬约束、§12 import 矩阵;红线 9 同步更新。
- **2026-06-16(代码规范)**:新增 [.claude/code-organization.md](.claude/code-organization.md) 操作级代码组织规范——具体到 AI 直接执行的文件清单、各层职责边界、跨域调用三步骤、错误/日志/事务/SSE/测试模板、新建域标准流程,以及 12 项 AI 编码前置自检清单;§4.1 与红线 9 同步更新。
- **2026-06-16(LLM 可靠性)**:新增 [.claude/llm-reliability.md](.claude/llm-reliability.md) LLM 调用稳定性方案——线程管理 / 超时 / 重试 / 容错四件套(熔断 / Bulkhead / Fallback / 降级)的完整工程方案,装饰器五层叠加(Timeout/Breaker/Bulkhead/Retry/Metrics)、错误分类决策表、流式特殊规则、默认参数 JSON、LLM 调用专项 Code Review 清单;§3.4 技术栈表为 LLM SDK 行加注引用;§7 新增红线 10(LLM 调用必须走装饰器栈,禁止业务域裸调 SDK);architecture.md §8 与 §14 同步更新。
