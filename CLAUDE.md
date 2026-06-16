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
2. **能少一个组件绝不多**:Postgres 一专多能(关系 + 向量),不引入 ES/Qdrant/MongoDB。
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

---

## 三、技术选型

### 3.1 整体架构

```
┌──────────────────────────────────────────────────────────┐
│                     用户浏览器                              │
└──────────────────────────────────────────────────────────┘
                         ↓ HTTPS
┌──────────────────────────────────────────────────────────┐
│       Nginx (反向代理 + 自动 HTTPS + 静态文件托管)            │
└──────────────────────────────────────────────────────────┘
              ↓                              ↓
   ┌──────────────────┐         ┌──────────────────────────┐
   │  Vue3 静态资源     │         │   Go 主服务 (Gin)          │
   │  (Nginx 直接托管)  │         │   - REST API              │
   └──────────────────┘         │   - SSE 流式               │
                                │   - Agent / Workflow 引擎  │
                                │   - RAG 检索                │
                                └──────────────────────────┘
                                  ↓        ↓        ↓
                ┌──────────────┐ ┌──────────────┐ ┌──────────────────┐
                │  Mysql8    │ │   Redis7      │ │ Python 解析服务    │
                │  + PgVector  │ │ (缓存+队列)   │ │ (FastAPI + 文档)  │
                └──────────────┘ └──────────────┘ └──────────────────┘
                                                          ↑
                                              (可选,只解析文档)
```

**3 个容器**: Nginx / Go 主服务  / Python 解析服务(可选)
** 本地服务 mysql 、redis

### 3.2 选型决策记录

- **后端选 Go 而非 FastAPI/Spring Boot**:开发者擅长 Go;Go 在 Workflow 引擎/SSE 流式/部署体积/编译期类型检查上对单人项目更有优势;AI 生态短板(LLM SDK、文档解析)用"OpenAI 兼容协议统一抽象 + Python 微服务委托文档解析"绕过。
- **前端选 Vue 3 而非 React**:中后台场景 Element Plus 比 Antd 更稳;单人维护 Vue 3 心智负担更低。
- **数据库选 Mysql8 + PgVector 而非独立向量库**:少一个组件,关系数据 + 向量统一管理。
- **文档解析独立成 Python 微服务**:Go 生态在复杂 PDF/Word 解析上是真痛点,unstructured 一把梭最省事。

### 3.3 前端技术栈

| 类别 | 选型 |
|---|---|
| 框架 | Vue 3 (3.4+) + Composition API + `<script setup>` |
| 构建 | Vite 5.x |
| 语言 | TypeScript 5.x |
| 包管理 | pnpm 9.x |
| UI 组件库 | **Element Plus** |
| 图标 | @iconify/vue |
| CSS | UnoCSS(或 Tailwind) |
| 状态管理 | Pinia |
| 路由 | Vue Router 4 |
| HTTP | Axios + 自封装拦截器 |
| SSE | @microsoft/fetch-event-source |
| 对话 UI | vue-advanced-chat(或自拼) |
| Markdown | markdown-it + highlight.js + KaTeX |
| **流程图编辑器** | **@vue-flow/core**(Workflow 画布) |
| JSON 编辑器 | vue-json-editor-vue3 |
| Lint | ESLint + Prettier(antfu/eslint-config) |
| Git Hook | simple-git-hooks + lint-staged |
| API 类型 | openapi-typescript(从 Go 后端反推) |

### 3.4 后端技术栈(Go)

| 类别 | 选型 | 备注 |
|---|---|---|
| 语言 | **Go 1.22+** | |
| Web 框架 | **Gin** | 不选 Echo/Fiber 是为了避免冷门坑 |
| 配置 | Viper + godotenv | |
| 日志 | **slog**(标准库)+ lumberjack | 不要再装 zap |
| 校验 | go-playground/validator | |
| ORM | **GORM v2** | 单人项目首选 |
| 迁移 | golang-migrate | |
| Redis | go-redis/v9 | |
| PgVector | pgvector-go + GORM 自定义类型 | |
| JWT | golang-jwt/jwt/v5 | |
| 密码哈希 | crypto/bcrypt | |
| 限流 | uber-go/ratelimit 或 Redis + Lua | |
| **OpenAI 兼容 SDK** | **sashabaranov/go-openai** | ⭐ 通义/智谱/DeepSeek/Kimi/Ollama/vLLM 均通过此 SDK 接入 |
| Anthropic SDK | anthropics/anthropic-sdk-go(官方) | |
| Google Gemini SDK | google/generative-ai-go(官方) | |
| 国产非 OpenAI 兼容 | 自包 HTTP(resty) | 每家半天到一天 |
| Tokenizer | pkoukk/tiktoken-go | |
| 外部 HTTP Client | go-resty/resty/v2 | |
| Agent 引擎 | **自研**(200-300 行 FC loop) | |
| Workflow 引擎 | **自研**(goroutine + channel DAG) | |
| 代码执行沙箱 | 前期用 yaegi(只支持 Go);后期 Docker exec | |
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
| 用户/应用/Prompt/知识库元数据/会话日志/Workflow DSL | **Mysql8** |
| 文档向量 | **Mysql8 + PgVector 扩展** |
| 缓存/异步任务队列/限流计数器 | **Redis 7** |
| 上传文件 | 本地磁盘(二期可换 MinIO) |

> **不引入**:Elasticsearch、Qdrant、Milvus、MongoDB、ClickHouse。

### 3.6 文档解析微服务(Python,可选)

| 类别 | 选型 |
|---|---|
| 框架 | FastAPI + uvicorn |
| 包管理 | uv |
| 解析核心 | **unstructured**(支持 PDF/Word/PPT/HTML/邮件 等 20+ 格式) |
| OCR(可选) | paddleocr 或 tesseract |
| 接口 | `POST /parse` (multipart) → `{ text, metadata, chunks }` |
| 代码量 | 50-100 行 |

### 3.7 核心数据表(草案)

```
users                  apps                    datasets
├─ id                  ├─ id                   ├─ id
├─ username            ├─ name                 ├─ name
├─ password_hash       ├─ type (chat/agent/wf) ├─ embedding_model
└─ role                ├─ config (JSONB)       └─ owner_id
                       └─ owner_id
api_keys               messages(会话日志)       documents
├─ id                  ├─ id                   ├─ id
├─ key_hash            ├─ app_id               ├─ dataset_id
├─ user_id             ├─ user_id              ├─ filename
└─ scope               ├─ input/output         ├─ status
                       ├─ tokens, cost         └─ raw_text
model_providers        └─ created_at
├─ id                  workflows(版本化)        document_chunks
├─ type (openai-like)  ├─ id                   ├─ id
├─ base_url            ├─ app_id               ├─ document_id
├─ api_key (encrypted) ├─ version              ├─ content
└─ enabled_models      └─ dsl (JSONB)          ├─ embedding (vector)
                                               └─ metadata (JSONB)
tools(自定义工具,二期)
├─ id, name
├─ schema (OpenAPI JSON)
└─ auth_config
```

---

## 四、目录结构

### 4.1 后端

```
backend/
├─ cmd/server/main.go        # 入口
├─ internal/
│  ├─ config/                # 配置加载
│  ├─ model/                 # GORM 模型
│  ├─ repository/            # 数据访问层
│  ├─ service/               # 业务逻辑
│  │  ├─ agent/              # Agent 引擎
│  │  ├─ workflow/           # Workflow 引擎
│  │  ├─ rag/                # 检索逻辑
│  │  └─ llm/                # LLM 供应商抽象
│  ├─ handler/               # Gin handlers
│  ├─ middleware/            # 鉴权、日志、限流
│  └─ pkg/                   # 通用工具
├─ migrations/               # SQL 迁移文件
├─ Dockerfile
├─ go.mod
└─ Makefile
```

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
├─ deploy/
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

### 5.3 docker-compose.yml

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
      - ./web/dist:/srv
      - caddy_data:/data
      - caddy_config:/config
    depends_on:
      - api

  api:
    build: ./backend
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
    image: pgvector/pgvector:pg16     # ⭐ 官方镜像直接带 pgvector
    environment:
      POSTGRES_USER: hify
      POSTGRES_PASSWORD: hify
      POSTGRES_DB: hify
    volumes:
      - pg_data:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD", "pg_isready", "-U", "hify"]
      interval: 5s

  redis:
    image: redis:7-alpine
    volumes:
      - redis_data:/data

  parser:
    build: ./parser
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
| 数据库 GUI | DBeaver / TablePlus |
| Redis GUI | RedisInsight |
| API 调试 | Bruno(代替 Postman) |
| Docker 日志 Web UI | dozzle |
| 任务队列监控 | asynq 自带 Web UI |
| 简单监控(后期) | Uptime Kuma |

> **不要前期上**:Prometheus、Grafana、ELK、Jaeger — 50 人内部场景过度工程化。

### 5.6 备份策略

- **Postgres**:每日 `pg_dump` 到本地磁盘,保留 7 天;关键时点手动快照。
- **上传文件**:挂载到宿主机目录,纳入运维侧的目录级备份。
- **Redis**:无需备份(全是缓存与队列,丢了能重建)。

---

## 六、开发节奏与里程碑

### 6.1 工作量预估

| 阶段 | 内容 | 周期(每周 20-30 小时) |
|---|---|---|
| **MVP** | §2.1 全部 🟢 必做 | **3-4 个月** |
| **二期** | §2.2 中选择性补充 | 2-3 个月 |
| **稳定期** | 用户反馈驱动迭代 | 持续 |

### 6.2 第一阶段(2 周)最小可用

**Week 1:打通骨架**
1. Go 项目脚手架 + Gin + GORM + Postgres + 用户登录
2. 接入一个 LLM(OpenAI 兼容)+ 最简对话接口(SSE 流式)
3. Vue3 项目脚手架 + 登录页 + 一个能聊天的页面

**Week 2:跑通 RAG**
4. 知识库 CRUD + 文件上传(只支持 Markdown/TXT)
5. 分段 + Embedding + PgVector 入库
6. 检索 + 拼 Prompt + 流式返回

**两周末交付物**:能登录、能聊天、能传文档问答的雏形。

---

## 七、约束与红线

1. **不引入新中间件**:除 Postgres / Redis / Caddy / 主服务 / 解析服务这 5 个进程外,新增任何中间件(MQ、ES、Qdrant、ClickHouse 等)都需要先更新本文档并通过自审。
2. **不做画布编辑器之外的"重前端"**:复杂前端工作量是单人项目最大陷阱。Workflow 画布之外,坚持表单 + 列表 + 详情的常规交互。
3. **不自研 Agent / RAG 框架**:能用 OpenAI 协议 + 简单 loop 解决,就不引入 LangGraph / eino 这种重型框架。
4. **不为陌生用户设计**:鉴权、限流、审计、配额等"防坏人"特性一律砍到最小。
5. **不追新版本**:Go / Vue / Postgres 都用稳定且广泛使用的小版本,踩坑成本最低。

---

## 八、文档维护

- 任何架构、技术栈、模块边界变更,**先改本文档,再写代码**。
- 每完成一个里程碑,在末尾追加"变更记录"。
- 本文档是 Hify 的"宪法",其他文档(API 文档、部署手册、ADR)从此处派生。

---

## 变更记录

- **2026-06-15**:首版创建,确立产品定位、功能裁剪、Go + Vue 技术栈、Docker Compose 部署方案。
