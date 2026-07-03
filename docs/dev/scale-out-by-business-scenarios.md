# Hify 从 50 人到几千人的业务场景驱动扩展路径

> 本文从 Hify 的核心业务场景出发，分析当用户规模从 50 人扩展到几百人、几千人时，当前架构应如何分阶段演进。
>
> 核心判断：**不要从“组件清单”出发扩架构，而要从“哪些业务路径开始承压”出发扩架构。**

---

## 1. 背景

Hify 当前定位是团队内部 AI Agent 平台，当前基础架构为：

```text
Vue + Caddy
Go 模块化单体
Postgres + pgvector
Redis
Python parser
Docker Compose
```

该架构支撑 50 人内部使用是合理的。扩展到几千人时，主要挑战不是 Go 单体本身，而是不同业务场景的压力会逐步分化：

| 业务场景 | 50 人阶段 | 几百人阶段 | 几千人阶段 |
|---|---|---|---|
| 在线聊天 | 偶发并发 | 高峰明显 | 需要多实例承载 |
| Agent / Workflow | 少量使用 | 长任务变多 | 需要任务隔离和调度 |
| 知识库上传 | 少量文档 | 批量文档导入 | 索引链路独立扩容 |
| RAG 检索 | pgvector 足够 | 需要索引治理 | 可能评估独立检索层 |
| 会话日志 | 简单查询 | 数据增长快 | 需要分区、归档、分析隔离 |
| LLM 调用 | 手动配置即可 | 需要熔断、限流、并发控制 | 需要统一网关化治理 |

因此，Hify 的扩展路径应遵循：

```text
先按业务场景拆运行路径
再按压力拆部署形态
最后才考虑选择性拆服务
```

---

## 2. 扩展判断原则

### 2.1 先拆运行时，再拆服务

优先级应是：

```text
单 server 进程
  → server / worker 分运行时
  → server / worker 多副本
  → Kubernetes 平台化部署
  → 按业务瓶颈选择性拆服务
```

不要在早期直接拆成：

```text
provider-service
rag-service
workflow-service
agent-service
chat-service
```

这会让项目同时承担单体和微服务的复杂度，不符合 Hify 单人维护友好的目标。

### 2.2 在线路径和后台路径分离

在线路径追求：

```text
低延迟、快失败、少重试、保护 SSE 体验
```

后台路径追求：

```text
可重试、可恢复、可暂停、可观察、可限速
```

文档解析、embedding、批量索引、长耗时 Workflow 不应长期和在线聊天挤在同一个运行路径中。

### 2.3 状态先外置，代码后拆分

多副本和 K8s 的前提是状态外置：

- 登录态不依赖本地内存。
- 上传文件不依赖单机本地盘。
- 队列任务不依赖某个 server 进程。
- 配置、密钥、日志、指标可由平台统一管理。
- 数据库连接受控。

### 2.4 Postgres + pgvector 继续作为默认主路径

扩容不等于立即引入独立向量库。只有当 pgvector 明确成为瓶颈时，才评估 Qdrant、Milvus、Elasticsearch 等新组件。

评估独立向量库的触发条件包括：

- 单数据集 chunk 远超 30 万并持续增长。
- pgvector 调优后仍无法满足检索延迟。
- RAG 成为最高频核心路径，而不是辅助能力。
- metadata filter、hybrid search、rerank pipeline 成为刚需。
- 向量检索明显拖累主库事务。

---

## 3. 阶段一：50 → 200 人

### 3.1 阶段目标

从“能用”演进到“在线业务不被后台任务拖慢”。

这一阶段的重点不是水平扩容，而是把在线请求和后台重任务拆开。

### 3.2 业务触发条件

出现以下任一现象，即应进入阶段一：

1. **用户上传知识库文档时，聊天变慢**
   - 文档解析、embedding、入库占用了 Go server 的 CPU、内存、数据库连接或外部 LLM 调用额度。
   - 在线聊天和后台索引混在同一个请求路径里。

2. **Agent / Workflow 执行时间变长**
   - 一个 Workflow 连续调用 LLM、RAG、HTTP 节点。
   - 用户等待时间明显变长。
   - 某些执行失败后无法清晰定位失败步骤。

3. **知识库从个人试用变成团队批量导入**
   - 开始上传几十、几百个文档。
   - 文档处理状态、失败重试、处理进度变成刚需。

4. **模型调用开始不稳定**
   - 外部 LLM 偶发超时、限流、失败。
   - 单个供应商故障会影响所有用户体验。

### 3.3 扩展路径

阶段一的核心是：

```text
在线请求路径 和 后台处理路径 分离
```

当前形态：

```text
Go server
  ├── 登录 / CRUD / 聊天 / SSE
  ├── 文档解析
  ├── embedding
  ├── Workflow 执行
  └── 日志写入
```

演进后：

```text
Go server
  ├── 登录 / CRUD
  ├── 在线聊天 / Agent / Workflow 触发
  └── SSE 流式响应

Go worker
  ├── 文档解析任务
  ├── chunk 切片
  ├── embedding
  ├── 知识库索引
  └── 失败重试 / 状态更新
```

仍然是同一个 Go 模块化单体代码库，只是部署成 `server` 和 `worker` 两种运行时。

### 3.4 修改什么

#### 3.4.1 文档入库改成异步业务流程

上传文件后，不再在 HTTP 请求里直接完成完整处理，而是改为：

```text
上传文件
  ↓
documents.status = pending
  ↓
写入 Redis / asynq 任务
  ↓
worker 后台处理
  ↓
pending → parsing → chunking → embedding → indexed / failed
```

前端展示文档状态：处理中、已完成、失败可重试。

这是 Hify 从 50 人扩展到更大规模的第一个关键分水岭。

#### 3.4.2 Worker 独立部署

新增 worker 运行入口：

```text
backend/cmd/worker/main.go
```

部署从：

```text
caddy
api
postgres
redis
parser
```

演进为：

```text
caddy
api-server
api-worker
postgres
redis
parser
```

#### 3.4.3 LLM 调用全面走可靠性装饰器

在线场景采用：

```text
快失败、短超时、少重试
```

后台场景采用：

```text
可重试、长超时、失败可恢复
```

所有外部 LLM 调用仍必须通过 `provider.Service.Get(ctx, name)` 获取已包装的 `llm.Provider`，遵循 `.claude/llm-reliability.md` 的 Timeout、Retry、Breaker、Bulkhead、Metrics 设计。

#### 3.4.4 Workflow 执行状态持久化

Workflow 不应只在请求内存中跑完。至少应记录：

```text
workflow_runs
workflow_run_steps
status
started_at
finished_at
error
token_usage
```

用户需要能看到：

- 哪一步失败。
- 是否可以重跑。
- 每一步耗时。
- token 消耗。
- 调试输出。

### 3.5 不改什么

阶段一不要做：

- 不上 Kubernetes。
- 不拆微服务。
- 不拆 provider / rag / workflow / agent 包。
- 不引入独立向量库。
- 不引入 Kafka / RabbitMQ。
- 不做多租户。
- 不把 Caddy 换成复杂网关。
- 不改变模块化单体架构。

阶段一的结论：

> 不是系统架构重写，而是把后台重任务从在线请求里拿出去。

---

## 4. 阶段二：200 → 1000 人

### 4.1 阶段目标

从“单实例业务系统”演进到“业务路径可水平扩展”。

这一阶段的重点是让在线服务、后台任务、文档解析和数据查询各自具备扩展空间。

### 4.2 业务触发条件

出现以下任一现象，即应进入阶段二：

1. **在线对话并发明显上升**
   - 高峰时多个用户同时聊天。
   - SSE 长连接数量变多。
   - 单个 api-server 重启会影响大量用户。

2. **Agent / Workflow 使用变成常态**
   - 长耗时任务变多。
   - Workflow 调试和运行日志增长快。
   - 某些 Workflow 会连续调用多个 LLM 或 HTTP 节点。

3. **知识库变成多人共用资产**
   - 文档数量和 chunk 数量增长。
   - RAG 检索延迟开始影响聊天体验。
   - 文档索引队列出现堆积。

4. **管理后台查询变慢**
   - 会话日志、Workflow 运行记录、token 统计越来越多。
   - 管理员按用户、应用、时间筛选日志时影响主库。

### 4.3 扩展路径

阶段二的核心是：

```text
应用服务水平扩容，状态全部外置
```

从：

```text
api-server x1
api-worker x1
本地 uploads
Postgres
Redis
```

演进到：

```text
api-server xN
api-worker xN
parser xN
对象存储
Postgres
Redis
```

业务上拆成三条路径：

```text
在线路径：
用户 → api-server → LLM / RAG → SSE 返回

索引路径：
上传文档 → worker → parser → embedding → pgvector

查询路径：
日志 / 统计 / 调试 → Postgres 分区、索引、必要时读副本
```

### 4.4 修改什么

#### 4.4.1 api-server 多副本

聊天、Agent、Workflow 触发可以落到任意 server。

前提是 server 必须无状态：

- 登录态靠 JWT。
- API Key 查 DB / Redis。
- 应用配置查 DB / 缓存。
- SSE 只维持在当前实例，不要求跨实例迁移。
- 本地内存不保存关键业务状态。

#### 4.4.2 上传文件迁出本地磁盘

多副本后，本地 `uploads` 会出问题：

```text
用户上传到 server-1
worker 在 server-2 找不到文件
```

因此文件需要迁到：

```text
对象存储 / MinIO / S3 兼容存储
```

业务表只保存文件引用信息：

```text
file_key
filename
size
mime_type
status
```

文件内容不再依赖某台机器。

> 注意：这一步会新增对象存储组件，需同步更新 CLAUDE.md 或架构约束，并通过自审。

#### 4.4.3 Worker 按业务队列拆分

不是拆微服务，而是同一个 worker 程序按队列启动不同副本：

```text
worker-document
  └── 文档解析 / chunk

worker-embedding
  └── embedding / pgvector 写入

worker-workflow
  └── 长耗时 Workflow 后台执行，视需要启用

worker-maintenance
  └── 清理 / 统计 / 归档
```

这样可以避免：

```text
大量 embedding 任务堵住文档解析
大量日志归档影响用户上传
```

#### 4.4.4 数据库进入治理阶段

阶段二仍优先治理当前 Postgres，而不是立刻换数据库：

- `messages` 按时间分区或归档。
- `workflow_runs` / `workflow_run_steps` 建索引或分区。
- `document_chunks` 按 dataset_id 建索引。
- pgvector IVFFlat / HNSW 策略调优。
- 引入 PgBouncer 控制连接数。
- 开启慢查询分析。

目标是继续让 Postgres + pgvector 扛住主业务，而不是过早引入 Qdrant / Elasticsearch。

#### 4.4.5 RAG 检索链路变成明确的业务能力

RAG 不能只是一段 service 内部逻辑，应变成可观测、可调优的业务链路：

```text
Retrieve(query, datasetIDs, topK)
  ├── query embedding
  ├── pgvector search
  ├── chunk assemble
  └── prompt context build
```

至少记录：

- 检索耗时。
- 命中 chunk。
- dataset_id。
- topK。
- embedding model。
- 是否为空结果。

否则 RAG 出问题很难排查。

### 4.5 不改什么

阶段二仍然不做：

- 不拆 provider-service。
- 不拆 rag-service。
- 不拆 workflow-service。
- 不引入分布式事务。
- 不做多租户。
- 不强行上独立向量库。
- 不把 Agent 和 Workflow 改成复杂框架。
- 不改变 Go 代码的模块化单体组织。

阶段二的结论：

> 要解决的是“同一业务系统如何多实例运行”，不是“如何拆成很多服务”。

---

## 5. 阶段三：1000 → 几千人

### 5.1 阶段目标

从“模块化单体部署”演进到“平台化部署 + 选择性服务拆分”。

这一阶段先做 Kubernetes 化部署，再根据业务瓶颈选择性拆服务，而不是一步到位全面微服务化。

### 5.2 业务触发条件

出现以下任一现象，即应进入阶段三：

1. **在线业务需要弹性伸缩**
   - 高峰和低谷差异明显。
   - 固定实例数浪费或不够。
   - 需要滚动发布、灰度发布、快速回滚。

2. **Workflow / Agent 成为重业务**
   - Workflow 执行时间长。
   - 节点多。
   - 调试态事件多。
   - 某些 Workflow 失败会拖累在线服务。

3. **知识库索引成为独立重负载**
   - 大量文档批量导入。
   - embedding 任务持续排队。
   - parser CPU 压力大。
   - pgvector 写入和在线检索互相影响。

4. **模型供应商治理复杂**
   - 多家供应商。
   - 多模型。
   - 多 API Key。
   - 成本统计、限流、熔断、降级策略复杂。
   - 某个供应商故障会造成大面积影响。

5. **运维要求上升**
   - 需要标准监控告警。
   - 需要 Secret 管理。
   - 需要资源隔离。
   - 需要多环境发布。
   - 需要自动扩缩容。

### 5.3 扩展路径

阶段三分两步：

```text
先 Kubernetes 化部署
再按业务瓶颈选择性拆服务
```

目标形态：

```text
Ingress
  ├── hify-server xN
  ├── hify-worker-document xN
  ├── hify-worker-embedding xN
  ├── hify-worker-workflow xN
  ├── parser xN
  └── web 静态资源

外部状态：
  ├── Postgres / 托管数据库
  ├── Redis / 托管 Redis
  ├── 对象存储
  └── LLM Providers
```

当某些业务路径压力持续独立增长，再选择性拆出：

```text
indexer-service
llm-gateway
workflow-runner
```

### 5.4 修改什么

#### 5.4.1 部署形态改为 Kubernetes

将现有运行时映射为 K8s workload：

```text
hify-server Deployment
hify-worker-document Deployment
hify-worker-embedding Deployment
hify-worker-workflow Deployment
parser Deployment
web Deployment 或对象存储静态托管
Ingress
ConfigMap
Secret
HPA
CronJob
```

这只是部署形态变化。代码仍可保持一个仓库、一个 Go module、一个模块化单体。

#### 5.4.2 优先拆 indexer-service

对应业务场景：

```text
知识库文档解析、切片、embedding、向量入库
```

优先拆它的原因：

- 和在线聊天关系弱。
- 耗时长。
- 失败可重试。
- 资源消耗大。
- 扩容策略独立。
- 适合队列驱动。

拆出后：

```text
hify-server
  └── 只负责上传、记录 document、投递任务

indexer-service
  ├── 消费任务
  ├── 调 parser
  ├── 调 embedding
  └── 写 document_chunks
```

#### 5.4.3 视模型治理复杂度拆 llm-gateway

对应业务场景：

```text
所有模型调用统一治理
```

当模型调用变复杂时，可以拆：

```text
llm-gateway
  ├── OpenAI-compatible
  ├── Claude
  ├── Gemini
  ├── Ollama / vLLM
  ├── timeout / retry / breaker / bulkhead
  ├── 成本统计
  ├── provider 限流
  └── 调用审计
```

它解决的是：

- 多供应商策略复杂。
- 成本统计复杂。
- 限流熔断复杂。
- 业务域不想关心各模型差异。

但不要太早拆，因为一拆就引入网络调用和网关可用性问题。

#### 5.4.4 视 Workflow 负载拆 workflow-runner

对应业务场景：

```text
长耗时 Workflow 执行
```

当 Workflow 变成重业务时：

```text
hify-server
  └── 创建 run，返回 run_id

workflow-runner
  ├── 执行 DAG
  ├── 持久化 step 状态
  ├── 发送调试事件
  └── 处理重试 / 取消
```

它能避免长 Workflow 占用在线 server 资源。

#### 5.4.5 观测系统从辅助变成基础设施

阶段三必须能按业务场景观察系统。

在线对话：

- 当前 SSE 连接数。
- Chat 延迟。
- 首 token 时间。
- LLM 错误率。
- 用户取消率。

RAG：

- query embedding 耗时。
- vector search 耗时。
- topK 命中率。
- 空结果比例。
- dataset 维度延迟。

文档索引：

- pending 文档数。
- embedding 队列长度。
- 单文档处理耗时。
- 失败率。
- 重试次数。

Workflow：

- run 数量。
- step 平均耗时。
- 失败节点类型。
- 运行中任务数。
- 取消 / 超时数量。

模型供应商：

- provider 成功率。
- 熔断次数。
- 限流次数。
- token 消耗。
- 成本。

#### 5.4.6 数据层按业务冷热分离

几千人阶段，最大数据增长通常来自：

- `messages`
- `workflow_runs`
- `workflow_run_steps`
- `document_chunks`
- LLM 调用日志

处理方式：

```text
在线热数据留主库
历史日志归档
统计分析走异步表或只读副本
向量检索继续 pgvector，除非明确触发迁移条件
```

### 5.5 不改什么

即使到几千人，也不要机械改这些：

- 不把所有业务域都拆成微服务。
- 不做“每个 Go package 一个服务”。
- 不拆 user / apikey / app 管理这类轻业务。
- 不引入分布式事务。
- 不为了规模改掉 Function Calling Agent 模式。
- 不为了规模引入复杂 Agent 框架。
- 不让 workflow 和 agent 互相强耦合。
- 不改变“Postgres 是主业务数据库”的定位，除非有明确瓶颈。
- 不改变内部团队平台的产品边界，不因为规模变大就做插件市场、多租户生态、复杂审计等偏离目标的功能。

阶段三的结论：

> 不是全面微服务化，而是 Kubernetes 平台化之后，只拆最重、最独立、最值得隔离的业务路径。

---

## 6. 三阶段总结表

| 阶段 | 业务规模 | 主要业务矛盾 | 扩展路径 | 修改什么 | 不改什么 |
|---|---:|---|---|---|---|
| 阶段一 | 50-200 人 | 后台任务拖慢在线聊天 | server / worker 分离 | 文档索引异步化、Workflow 状态化、LLM 可靠性治理 | 不拆服务、不上 K8s、不换向量库 |
| 阶段二 | 200-1000 人 | 单实例无法承载多业务并发 | 多副本 + 状态外置 | api 多副本、对象存储、worker 队列化、Postgres 治理、RAG 可观测 | 不拆业务域、不做微服务、不引入复杂 MQ |
| 阶段三 | 1000-几千人 | 重业务路径需要独立扩容和治理 | K8s + 选择性拆服务 | K8s 化、indexer / llm-gateway / workflow-runner 选择性拆分、观测体系 | 不全面微服务化、不拆轻业务、不改变产品边界 |

---

## 7. 与现有架构约束的关系

本文不替代 `CLAUDE.md`、`.claude/architecture.md`、`.claude/code-organization.md` 和 `.claude/llm-reliability.md`，而是补充“当业务规模增长时，部署架构如何演进”。

需要特别保持一致的约束：

1. **模块化单体仍是主线**
   - 阶段一、阶段二都不拆服务。
   - 阶段三也只做选择性服务拆分。

2. **业务域边界不因部署变化而混乱**
   - provider、rag、agent、workflow、chat 等域仍按现有代码组织约束演进。
   - 即使拆出 indexer 或 workflow-runner，也应从现有域边界平滑迁移，而不是重写业务模型。

3. **LLM 调用可靠性必须前置**
   - 用户规模扩大后，LLM 调用稳定性会先于 Go 服务性能成为瓶颈。
   - 所有调用必须继续走 provider + llm 装饰器栈。

4. **新增中间件必须有业务触发条件**
   - 对象存储、PgBouncer、K8s、独立向量库、llm-gateway 等都不是默认起步组件。
   - 只有当对应业务场景触发时才引入。

5. **产品边界不随规模膨胀**
   - 从 50 人到几千人，扩的是承载能力，不是产品野心。
   - 不因此引入插件市场、多租户生态、复杂审计、资源配额等偏离 Hify 原始定位的能力。

---

## 8. 一句话结论

Hify 从 50 人扩展到几千人的正确路径不是“从单体直接跳微服务”，而是：

```text
50-200 人：把后台重任务从在线请求里拆出去。
200-1000 人：让在线、索引、查询三条业务路径都能水平扩展。
1000-几千人：Kubernetes 平台化后，只拆最重、最独立、最值得隔离的业务路径。
```
