# Hify 项目交接文档

> 写给完全没有上下文的下一个会话。本文档让你在 10 分钟内接手项目。
> 最后更新:2026-07-14。分支:`task-1-1-foundation`。

---

## 一、项目是什么

**Hify** = 团队内部 AI Agent 平台(对标 Dify 简化版)。Go 后端 + Vue3 前端 + Python parser 微服务,本地 Docker Compose 部署,20-50 人内部使用。

**三种应用类型**(核心):
- **chat**:对话 + RAG(已完成)
- **agent**:LLM 自主调工具(Function Calling loop)(已完成)
- **workflow**:节点编排 DAG(已完成,JSON 编辑器降级,非可视化画布)

**技术栈**:Go 1.25 + Gin + GORM + Postgres16+pgvector + Redis + Vue3 + Element Plus + FastAPI(parser)。

**宪法文档**:`CLAUDE.md`(产品边界/技术选型/红线,改前必读)。架构约束:`.claude/architecture.md` + `code-organization.md`。

---

## 二、我们做了什么(已完成 71 任务)

### 阶段 0(§1.1-1.7)全部完成
基础设施 + 登录 + 模型供应商 + Chat + RAG + 联调 + 验收。

### MVP §2 核心模块(已完成)
| 模块 | 状态 | 关键技术 |
|---|---|---|
| **模型管理** | ✅ | provider 域,多供应商(DeepSeek/通义),密文加密,装饰器栈(红线10) |
| **应用管理** | ✅ | apps CRUD + Prompt 调试 + 绑定知识库(app_datasets) |
| **Chat** | ✅ | SSE 流式 + RAG + 自动标题(首条消息提炼) |
| **RAG** | ✅ | pgvector 变长向量 + 固定分段 + 检索调试页 + Python parser(PDF/Word) |
| **Workflow** | ✅ | 自研 DAG 引擎 + JSON 编辑器(红线7降级)+ SSE 执行日志 |
| **Agent** | ✅ | 自研 FC runner + MCP 工具接入(智能客服闭环) |
| **MCP** | ✅ | mcp-go client + 工具发现/调用 + mock server(order/ticket) |
| **运维管理** | ✅ | Dockerfile + 日志查询 + 用户管理 + 备份脚本 + 发布清单 |
| **仪表盘** | ✅ | metrics(apps/datasets/conversations/tokens/providers)+ 最近会话 |

### 放弃的功能(§2.6 API Key + 开放 API)
内部工具,浏览器使用即可,不需外部系统集成。TASKS.md 标 `[~]`。

---

## 三、当前状态

### 工作树(有未提交改动!)
```
M backend/Dockerfile   # 加了 GOPROXY=https://goproxy.cn,direct(go mod download 加速)
M web/Dockerfile       # node:20-alpine -> node:23-alpine(pnpm 兼容)
```
**这两个改动是 compose 构建调试时的修复,需提交。**

### 未完成任务(3 个,都是可选/延后)
| 任务 | 说明 | 优先级 |
|---|---|---|
| MVP-MODEL-002 | 模型配置审计加固(Key 变更日志/脱敏) | 低 |
| MVP-RAG-003 | 文档处理异步化(asynq worker,大文档不阻塞) | 中(大文档场景) |
| MVP-WF-005 | 代码执行节点评估(admin-only,红线8) | 延后 |

### 当前卡在哪里
**compose 部署**:parser Dockerfile 构建曾因 `unstructured[pdf,...]` 依赖失败。已修 requirements.txt(改轻量单独装),但**完整 `make compose-up` 端到端验证未做完**(环境资源限制,构建慢)。下一步需实测 5 容器全起。

---

## 四、下一步计划

### P0(立即)
1. **提交未提交的 Dockerfile 改动**(GOPROXY + node23)
2. **实测 `make compose-up`**:5 容器(caddy/api/postgres/redis/parser/web)全起,浏览器访问验证
3. 若 parser 构建仍失败:`make images-build-parser` 单独排错(可能需调 requirements.txt 版本)

### P1(完善)
4. **MVP-RAG-003 异步化**:asynq worker 进程,大文档上传不阻塞(parser 解析 + embedding 异步)
5. **浏览器端到端冒烟**(P0-QA-002):手动走查 登录->配模型->chat->RAG->workflow->agent 全流程

### P2(可选)
6. MVP-MODEL-002 审计加固
7. MVP-WF-005 代码执行节点
8. 版本发布(tag v0.1.0 + CHANGELOG + README)

---

## 五、如何启动开发

### 一键启动(推荐)
```bash
# 前置:基础设施
cd deployments && docker compose up -d postgres redis

# 一键起前后端 + parser + mcp-mocks(后台)
make dev-all
# 前端 http://localhost:5173  后端 :8080  parser :8000  mcp :9001/9002
# 日志 /tmp/hify-*.log  停止 make dev-stop
```

### 手动分终端
```bash
# 后端(加载 .env + 动态容器 IP)
make dev-backend

# 前端(打真后端)
cd web && VITE_USE_MOCK=false pnpm dev

# parser(RAG PDF/Word 解析)
cd backend && make run-parser

# mock MCP server(Agent 工具)
cd backend && make run-mcp-mocks
```

### Docker Compose 部署
```bash
make images-build         # 构建所有镜像(可单独 images-build-parser 排错)
make compose-up           # 构建镜像 + 启动 5 容器(--build)
make compose-ps           # 看状态
make compose-logs         # 看日志
make compose-down         # 停止
```

### 登录
- admin / admin12345
- LLM key(DeepSeek/通义)在 `deployments/.env`(gitignored,勿提交)

---

## 六、踩过的坑(绝对不要踩)

### 🔴 部署/环境
1. **Postgres/Redis 容器 IP 漂移**:docker compose 重启后内网 IP 变,缓存 IP 会导致后端连接失败。**必须动态取 IP**:
   ```bash
   docker inspect deployments-postgres-1 --format '{{(index .NetworkSettings.Networks "deployments_default").IPAddress}}'
   ```
   `deployments/run-dev.sh` 已处理,别用缓存 IP。

2. **parser unstructured 依赖陷阱**:`unstructured[pdf,docx,pptx,html]` extras 依赖链重/冲突,Docker 构建易失败。**已改为** requirements.txt 用 `unstructured` 基础包 + `pdfminer.six/python-docx/python-pptx/lxml` 单独装。不要改回 extras。

3. **`partition.auto` 会卡死**:unstructured 的 `partition.auto` 首次调用下载 NLTK 模型,无网络/慢则卡死。**parser main.py 已改为按扩展名显式调分区函数**(partition_pdf/docx/...),md/txt 直接 decode 不走 unstructured。不要改回 auto。

4. **`go mod download` 国内网络**:`backend/Dockerfile` 加了 `GOPROXY=https://goproxy.cn,direct`(未提交改动)。生产构建若在国外可去掉,国内必须留。

5. **后端后台进程不稳定**:环境中 `nohup &` 进程易被清理。用 `run_in_background: true` + `exec`(Claude 工具)更稳,或直接 `make dev-backend`(run-dev.sh)。

### 🔴 架构红线(违反需先改 CLAUDE.md)
6. **LLM 调用必须走装饰器栈**(红线10):`provider.Service.Get(ctx, name)` 获取已包装 Provider(Timeout/Retry/Breaker/Bulkhead/Metrics),**禁止业务域裸调 SDK**。

7. **apps 表归 chat 域**(§11):agent/workflow 不直接读 apps 表,经接口(chat.GetAppForAgent / agent.AppResolver)。

8. **跨域依赖经接口**(§12):各域不 import 对方 Service,在调用方声明 interface,app.go 注入。例:chat 不 import provider/rag/agent,声明 ProviderModelResolver/Retriever/AgentRunner 接口。

9. **workflow 画布 6 周红线**(红线7):已降级为 JSON 编辑器(规避画布陷阱)。若要上 @vue-flow 可视化画布,6 周内跑不通则必须降级。

10. **embedding_dim 创建后不可改**(§3.5):切 embedding 模型 = 全量重建数据集。DB 层不强约束,靠 service UPDATE 不含该列。

### 🔴 前端
11. **前后端字段对齐是高频 bug**:后端用 `type`/`capability`/`model_name`,前端曾用 `kind`/`name`(已修)。新增接口前先读后端 `dto.go` 的 json tag,逐字对齐。

12. **axios 上传超时**:默认 15s 不够(parser 解析 + embedding)。`client.ts` 的 `upload` 函数已单独 `timeout: 300_000`(5min)。

13. **listConversations 需 app_id 必填**:仪表盘全局最近会话不能用 listConversations,已加 `GET /conversations/recent` 端点。

### 🔴 测试
14. **集成测试跨包并行竞态**:internal 与 internal/provider 共享 hify_test 库各自 DROP SCHEMA,并行会竞态。**必须 `-p 1` 串行**:`make test-integration`(`backend/Makefile`)。

15. **golang-migrate DownUp Steps**:每加一个迁移文件,所有域的 DownUp 测试 `Steps(-N)` 要 +1。漏改会导致测试失败。

### 🔴 安全
16. **`.env` 绝不提交**:`deployments/.env`(含真实 LLM key)已 gitignored。`docs/dev/api-smoke/08-llm-chat.sh`(含真 DeepSeek key)也 gitignored。

17. **provider api_key 密文加密**:经 API 写入(AES-GCM),DB 只存密文 + hint(`***末4位`)。响应永远不含明文。

---

## 七、关键文件索引

| 用途 | 文件 |
|---|---|
| 产品宪法 | `CLAUDE.md` |
| 架构约束 | `.claude/architecture.md` + `code-organization.md` |
| 任务清单 | `TASKS.md` |
| 模块设计 | `docs/dev/*-design.md`(chat/rag/workflow/mcp/agent/app-crud/rag-parser) |
| API 契约 | `docs/dev/stage0-api-contracts.md` |
| 冒烟脚本 | `docs/dev/api-smoke/`(00-19,`run-all.sh` 一键跑) |
| 发布清单 | `docs/dev/release-checklist.md` |
| 开发启动 | `Makefile`(`dev-all`/`compose-up`/`images-build`) |
| 后端启动脚本 | `deployments/run-dev.sh`(source .env + 动态 IP) |
| 真实 key | `deployments/.env`(gitignored) |

### 后端域结构(internal/)
```
chat/      apps+conversations+messages+日志查询+agent分发
rag/       datasets+documents+chunks+parser_client+检索
workflow/  workflows+versions+runs+steps+engine(DAG)
agent/     agent_configs+FC runner
mcp/       mcp_servers+mcp_tools+工具发现/调用(mcp-go client)
provider/  model_providers+provider_models+装饰器栈
user/      users+JWT+用户管理
llm/       Provider 接口+装饰器+openai 适配器
platform/  config/logger/db/redis/crypto/httpx/middleware
```

### Mock MCP server(cmd/mcp-servers/)
- `order/`(:9001,query_order/refund_order)
- `ticket/`(:9002,create_ticket/query_ticket)
- `sql/`(:9003,只读查 Hify DB) -- 未提交(孤立文件,后续评估)

### Python parser(parser/)
- `main.py`(FastAPI + unstructured,按扩展名显式分区)
- 支持:md/txt(直读)/ pdf/docx/pptx/html(unstructured)

---

## 八、数据迁移状态

当前迁移版本:**000009**(version=9, clean)。
```
000001 enable_extensions(vector)
000002 users
000003 model_providers + provider_models
000004 apps + conversations + messages
000005 datasets + documents + document_chunks
000006 app_datasets
000007 workflows + workflow_versions + workflow_runs + workflow_run_steps
000008 mcp_servers + mcp_tools
000009 agent_configs
```

---

## 九、commit 最近 10 个(按时间倒序)
```
04f4e87 fix(ops): compose-up 构建失败 + 增加镜像构建/启动命令
cfb9c6d fix(dashboard): 仪表盘"今日会话"改"会话总数"
8159d46 fix(chat): 会话标题自动从首条问题提炼
45a4cb6 feat(dashboard): 仪表盘后端接口(metrics + 最近会话)
713697c feat(admin/ops): 用户管理 + 备份脚本 + 发布清单
93e61a4 feat(ops/log): 生产 Dockerfile + 日志查询闭环
34acc19 fix: 一键启动 + 上传超时 + 按钮文案
8bd6620 fix(web): 创建知识库 name 前端校验
7cfe1e5 feat(rag): Python parser 服务 + 多格式解析
6684a60 docs(tasks): 调整优先级 + RAG-002 parser 设计
```

---

## 十、给下一个会话的建议

1. **先提交 Dockerfile 改动**(GOPROXY + node23,未提交)
2. **读 `CLAUDE.md`**(宪法)+ `TASKS.md`(进度)+ 本文档
3. **`make dev-all` 起开发环境**,浏览器走一遍功能
4. **P0 是 compose 端到端验证**(5 容器全起),这是唯一未闭环的
5. 遇到坑先查本文档"踩过的坑"章节,90% 的坑已记录

> 本文档随项目进展更新,完成里程碑后追加。
