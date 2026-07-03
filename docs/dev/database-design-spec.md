# Hify 数据库设计规范

> 适用范围：Hify 后端所有 PostgreSQL 表结构、索引、分页查询、pgvector 向量检索相关设计。
>
> 本文目标：让 AI 在创建表、迁移、Repository 查询时有明确可执行的数据库层规范，避免“能跑但后期难查、难扩、难优化”的表设计。

---

## 1. 数据库选型与总体原则

Hify 使用：

```text
PostgreSQL 16 + pgvector
```

数据库承担：

- 用户、应用、模型、知识库、工作流、会话日志等关系数据。
- Workflow DSL、应用配置、模型配置等半结构化 JSONB 数据。
- 知识库 chunk embedding 向量数据。

总体原则：

1. **Postgres 是主数据库**：MVP 和中期阶段不引入 MySQL、MongoDB、ClickHouse。
2. **pgvector 是默认向量检索方案**：不提前引入 Qdrant、Milvus、Weaviate。
3. **大表从建表时预判**：`messages`、`document_chunks`、`workflow_runs`、`workflow_run_steps`、调用日志类表必须按大表设计。
4. **所有查询路径必须有索引解释**：新增列表页、详情页、检索页时，必须同步设计索引。
5. **禁止无边界查询**：禁止不带 `LIMIT` 的列表查询；禁止在大表上做无索引模糊搜索。
6. **默认软删除**：业务主表默认使用 `deleted_at`，日志和流水表通常不软删，采用归档或 TTL 策略。

---

## 2. 核心表与关系

本节只定义核心表名和关系，不展开完整字段。

### 2.1 用户与权限

```text
users
  ├─ 1:N apps
  ├─ 1:N datasets
  ├─ 1:N api_keys
  ├─ 1:N conversations
  └─ 1:N messages
```

```text
api_keys
  N:1 users
```

### 2.2 模型管理

```text
model_providers
  └─ 1:N provider_models
```

```text
provider_models
  ├─ N:1 model_providers
  ├─ 1:N apps
  ├─ 1:N agent_configs
  ├─ 1:N workflows
  └─ 1:N datasets
```

MVP 可以在 `model_providers` 中用 JSONB 保存 enabled models；但长期建议拆出 `provider_models`，便于建立外键、状态控制和模型级指标统计。

### 2.3 应用核心

```text
apps
  ├─ N:1 users
  ├─ N:1 provider_models
  ├─ 1:1 agent_configs
  ├─ 1:N workflows
  ├─ 1:N conversations
  ├─ 1:N messages
  ├─ N:M datasets
  └─ N:M mcp_tools
```

中间表：

```text
app_datasets
  ├─ N:1 apps
  └─ N:1 datasets
```

```text
app_mcp_tools
  ├─ N:1 apps
  └─ N:1 mcp_tools
```

### 2.4 对话与会话日志

```text
conversations
  ├─ N:1 apps
  ├─ N:1 users
  └─ 1:N messages
```

```text
messages
  ├─ N:1 conversations
  ├─ N:1 apps
  └─ N:1 users
```

可选调用日志：

```text
llm_call_logs
  ├─ N:1 messages
  ├─ N:1 apps
  ├─ N:1 users
  └─ N:1 provider_models
```

### 2.5 Agent

```text
agent_configs
  ├─ 1:1 apps
  ├─ N:1 provider_models
  ├─ N:M datasets
  └─ N:M mcp_tools
```

中间表：

```text
agent_datasets
  ├─ N:1 agent_configs
  └─ N:1 datasets
```

```text
agent_mcp_tools
  ├─ N:1 agent_configs
  └─ N:1 mcp_tools
```

工具调用日志：

```text
tool_call_logs
  ├─ N:1 messages
  ├─ N:1 apps
  ├─ N:1 users
  └─ N:1 mcp_tools
```

### 2.6 Workflow

```text
workflows
  ├─ N:1 apps
  ├─ N:1 provider_models
  └─ 1:N workflow_runs
```

```text
workflow_runs
  ├─ N:1 workflows
  ├─ N:1 apps
  ├─ N:1 users
  └─ 1:N workflow_run_steps
```

```text
workflow_run_steps
  ├─ N:1 workflow_runs
  ├─ N:1 provider_models
  ├─ N:1 datasets
  └─ N:1 mcp_tools
```

Workflow 需要绑定知识库或工具时，可增加：

```text
workflow_datasets
  ├─ N:1 workflows
  └─ N:1 datasets
```

```text
workflow_mcp_tools
  ├─ N:1 workflows
  └─ N:1 mcp_tools
```

### 2.7 知识库与 RAG

```text
datasets
  ├─ N:1 users
  ├─ N:1 provider_models
  ├─ 1:N documents
  ├─ 1:N document_chunks
  ├─ N:M apps
  ├─ N:M agent_configs
  └─ N:M workflows
```

```text
documents
  ├─ N:1 datasets
  └─ 1:N document_chunks
```

```text
document_chunks
  ├─ N:1 documents
  └─ N:1 datasets
```

检索日志可选：

```text
retrieval_logs
  ├─ N:1 apps
  ├─ N:1 users
  ├─ N:1 messages
  └─ N:M document_chunks
```

```text
retrieval_log_chunks
  ├─ N:1 retrieval_logs
  └─ N:1 document_chunks
```

### 2.8 MCP 工具

```text
mcp_servers
  ├─ N:1 users
  └─ 1:N mcp_tools
```

```text
mcp_tools
  ├─ N:1 mcp_servers
  ├─ N:M apps
  ├─ N:M agent_configs
  └─ N:M workflows
```

---

## 3. 表关联关系图

### 3.1 总体 ER 关系图

```mermaid
erDiagram
    users ||--o{ api_keys : owns
    users ||--o{ apps : owns
    users ||--o{ datasets : owns
    users ||--o{ conversations : starts
    users ||--o{ messages : sends

    model_providers ||--o{ provider_models : provides
    provider_models ||--o{ apps : default_model
    provider_models ||--o{ agent_configs : agent_model
    provider_models ||--o{ workflows : workflow_model
    provider_models ||--o{ datasets : embedding_model

    apps ||--o| agent_configs : has_agent_config
    apps ||--o{ workflows : has_versions
    apps ||--o{ conversations : has_conversations
    apps ||--o{ messages : has_messages

    conversations ||--o{ messages : contains

    apps ||--o{ app_datasets : binds
    datasets ||--o{ app_datasets : bound_by

    apps ||--o{ app_mcp_tools : enables
    mcp_tools ||--o{ app_mcp_tools : enabled_by

    datasets ||--o{ documents : contains
    datasets ||--o{ document_chunks : contains
    documents ||--o{ document_chunks : split_into

    workflows ||--o{ workflow_runs : runs
    workflow_runs ||--o{ workflow_run_steps : has_steps

    mcp_servers ||--o{ mcp_tools : exposes
    mcp_tools ||--o{ tool_call_logs : called_by
    messages ||--o{ tool_call_logs : triggers

    messages ||--o{ llm_call_logs : triggers
    provider_models ||--o{ llm_call_logs : used_by

    messages ||--o{ retrieval_logs : triggers
    retrieval_logs ||--o{ retrieval_log_chunks : hits
    document_chunks ||--o{ retrieval_log_chunks : referenced_by
```

### 3.2 MVP 推荐最小核心表图

```mermaid
erDiagram
    users ||--o{ api_keys : owns
    users ||--o{ apps : owns
    users ||--o{ datasets : owns

    model_providers ||--o{ provider_models : provides
    provider_models ||--o{ apps : default_model
    provider_models ||--o{ datasets : embedding_model

    apps ||--o| agent_configs : has_agent_config
    apps ||--o{ conversations : has_conversations
    conversations ||--o{ messages : contains

    apps ||--o{ app_datasets : binds
    datasets ||--o{ app_datasets : bound_by
    datasets ||--o{ documents : contains
    documents ||--o{ document_chunks : split_into

    apps ||--o{ workflows : has_versions
    workflows ||--o{ workflow_runs : runs
    workflow_runs ||--o{ workflow_run_steps : has_steps

    mcp_servers ||--o{ mcp_tools : exposes
    apps ||--o{ app_mcp_tools : enables
    mcp_tools ||--o{ app_mcp_tools : enabled_by
```

---

## 4. 索引设计原则

### 4.1 AI 建表时必须遵守的索引规则

创建新表时，AI 必须按以下顺序检查索引：

1. **主键索引**：所有表必须有 `id` 主键。
2. **外键索引**：所有 `*_id` 外键字段必须单独建索引，除非已经位于合适的联合索引最左侧。
3. **列表页索引**：所有列表接口的过滤条件和排序条件必须有联合索引。
4. **唯一约束**：业务唯一性必须用数据库唯一索引表达，不能只靠 Go 代码判断。
5. **软删除索引**：软删除表常用查询必须带 `deleted_at IS NULL` 的部分索引。
6. **大表索引必须克制**：日志表、消息表、chunk 表禁止为“可能会用”的查询随意加索引。
7. **JSONB 查询必须明确路径**：只有高频 JSONB 条件才允许加 GIN 或表达式索引。
8. **向量索引必须按 dataset 维度设计查询路径**：RAG 检索必须先过滤 `dataset_id` 再做相似度排序。

### 4.2 标准主键规范

所有业务表默认使用：

```sql
id BIGSERIAL PRIMARY KEY
```

除非有明确分布式 ID 需求，否则不要提前使用 UUID 作为主键。

原因：

- BIGSERIAL 更适合 Postgres BTree 索引局部性。
- 内部系统不需要公开不可猜测 ID。
- 对单机和中小规模部署更简单。

若对外暴露需要不可猜测标识，可额外增加：

```sql
public_id TEXT UNIQUE NOT NULL
```

不要用 `public_id` 替代内部主键。

### 4.3 外键索引规范

只要出现外键字段，例如：

```text
user_id
app_id
dataset_id
document_id
conversation_id
workflow_id
workflow_run_id
provider_model_id
mcp_tool_id
```

必须至少存在一个以该字段开头的索引。

示例：

```sql
CREATE INDEX idx_apps_owner_id ON apps(owner_id);
CREATE INDEX idx_documents_dataset_id ON documents(dataset_id);
CREATE INDEX idx_document_chunks_document_id ON document_chunks(document_id);
CREATE INDEX idx_messages_conversation_id ON messages(conversation_id);
```

如果常用查询是：

```sql
WHERE app_id = ?
ORDER BY created_at DESC
LIMIT ?
```

则应使用联合索引：

```sql
CREATE INDEX idx_messages_app_created ON messages(app_id, created_at DESC, id DESC);
```

此时不一定需要额外的 `idx_messages_app_id`，除非存在大量只按 `app_id` 过滤且不排序的查询。

### 4.4 列表页联合索引规范

列表页索引必须匹配：

```text
等值过滤字段在前
范围过滤字段在中
排序字段在后
id 作为稳定排序兜底
```

示例：应用列表

```sql
-- 管理员查全部应用，按创建时间倒序
CREATE INDEX idx_apps_created ON apps(created_at DESC, id DESC)
WHERE deleted_at IS NULL;

-- 普通用户查自己的应用，按创建时间倒序
CREATE INDEX idx_apps_owner_created ON apps(owner_id, created_at DESC, id DESC)
WHERE deleted_at IS NULL;
```

示例：会话消息列表

```sql
CREATE INDEX idx_messages_conversation_created
ON messages(conversation_id, created_at ASC, id ASC);
```

示例：日志筛选

```sql
CREATE INDEX idx_messages_app_created
ON messages(app_id, created_at DESC, id DESC);

CREATE INDEX idx_messages_user_created
ON messages(user_id, created_at DESC, id DESC);
```

### 4.5 唯一索引规范

业务唯一性必须落到数据库。

示例：

```sql
-- 用户名唯一，软删除后仍不允许复用，降低复杂度
CREATE UNIQUE INDEX uq_users_username ON users(username);

-- 同一供应商下模型名唯一
CREATE UNIQUE INDEX uq_provider_models_provider_name
ON provider_models(provider_id, model_name);

-- 同一 app 只能有一个 agent config
CREATE UNIQUE INDEX uq_agent_configs_app_id
ON agent_configs(app_id);

-- 同一 app 绑定同一 dataset 只能一次
CREATE UNIQUE INDEX uq_app_datasets_app_dataset
ON app_datasets(app_id, dataset_id);

-- 同一 app 绑定同一 tool 只能一次
CREATE UNIQUE INDEX uq_app_mcp_tools_app_tool
ON app_mcp_tools(app_id, mcp_tool_id);
```

### 4.6 软删除部分索引规范

有 `deleted_at` 的业务主表，默认列表查询都只查未删除数据：

```sql
WHERE deleted_at IS NULL
```

因此索引应优先使用部分索引：

```sql
CREATE INDEX idx_datasets_owner_created
ON datasets(owner_id, created_at DESC, id DESC)
WHERE deleted_at IS NULL;
```

不要为软删除表的常规列表只建普通索引：

```sql
-- 不推荐
CREATE INDEX idx_datasets_owner_created
ON datasets(owner_id, created_at DESC);
```

### 4.7 JSONB 索引规范

JSONB 字段适合存：

- app config
- workflow dsl
- provider config
- node config
- document metadata

但禁止把高频过滤字段只放 JSONB。

如果字段会频繁用于：

- 列表过滤
- 权限过滤
- 状态过滤
- 排序
- join

必须提升为普通列。

允许的 JSONB GIN 索引：

```sql
CREATE INDEX idx_documents_metadata_gin
ON documents USING GIN (metadata);
```

仅当存在明确查询：

```sql
WHERE metadata @> '{"source":"upload"}'
```

才加 GIN 索引。

对 JSONB 内固定路径的高频查询，应优先使用表达式索引：

```sql
CREATE INDEX idx_workflows_dsl_version
ON workflows ((dsl->>'version'));
```

但表达式索引必须有明确业务查询，不允许预先乱加。

### 4.8 pgvector 索引规范

`document_chunks.embedding` 使用 pgvector。

建表前必须明确 embedding 维度，例如：

```sql
embedding vector(1536)
```

维度必须来自 `datasets.embedding_dim`，并且同一 dataset 创建后不可修改 embedding 模型和维度。

基础索引：

```sql
CREATE INDEX idx_document_chunks_dataset_id
ON document_chunks(dataset_id);

CREATE INDEX idx_document_chunks_document_id
ON document_chunks(document_id);
```

向量索引示例：

```sql
CREATE INDEX idx_document_chunks_embedding_ivfflat
ON document_chunks
USING ivfflat (embedding vector_cosine_ops)
WITH (lists = 100);
```

RAG 查询必须包含 dataset 过滤：

```sql
SELECT id, content
FROM document_chunks
WHERE dataset_id = $1
ORDER BY embedding <=> $2
LIMIT $3;
```

多知识库检索：

```sql
SELECT id, content
FROM document_chunks
WHERE dataset_id = ANY($1)
ORDER BY embedding <=> $2
LIMIT $3;
```

禁止全库向量检索：

```sql
-- 禁止
SELECT id, content
FROM document_chunks
ORDER BY embedding <=> $1
LIMIT 10;
```

### 4.9 索引命名规范

统一命名：

```text
idx_<table>_<columns>
uq_<table>_<columns>
fk_<table>_<ref_table>
```

示例：

```text
idx_messages_app_created
idx_document_chunks_dataset_id
uq_provider_models_provider_name
fk_messages_conversations
```

---

## 5. 大表预判和应对策略

### 5.1 大表定义

满足任一条件即视为大表：

- 行数预计超过 100 万。
- 每日新增超过 10 万行。
- 查询频率高且参与在线请求。
- 存在大字段或向量字段。
- 数据增长不可逆，只增不减。

### 5.2 Hify 预判大表清单

| 表 | 增长来源 | 风险 | 策略 |
|---|---|---|---|
| `messages` | 每轮对话持续写入 | 日志查询拖慢在线库 | 按 app/user/time 建索引；后期按时间分区或归档 |
| `document_chunks` | 文档切片和 embedding | 向量检索、存储膨胀 | dataset 过滤；pgvector 索引；达到阈值后调参 |
| `workflow_runs` | 每次 Workflow 执行 | 调试查询和历史记录膨胀 | 按 workflow/app/time 建索引；后期分区 |
| `workflow_run_steps` | 每个节点执行记录 | 行数比 runs 放大 N 倍 | 按 run_id 查询；按时间归档 |
| `llm_call_logs` | 每次模型调用 | 写入量大、统计慢 | 可选表；异步写；后期归档 |
| `tool_call_logs` | 每次 MCP 工具调用 | 调试日志膨胀 | 按 app/message/time 建索引；后期归档 |
| `retrieval_logs` | 每次 RAG 检索 | 写入量大 | MVP 可不建；需要排障时再引入 |
| `retrieval_log_chunks` | 每次检索命中 topK | 行数放大 | 只保存必要 topK；后期归档 |

### 5.3 大表建表规则

大表必须遵守：

1. 主查询路径必须在建表时明确。
2. 必须有 `created_at`。
3. 必须避免宽行。
4. 大文本、大 JSON、大错误堆栈应谨慎存储。
5. 不使用软删除，优先归档或按时间清理。
6. 列表查询必须使用 keyset pagination。
7. 禁止后台统计直接扫全表。

### 5.4 `messages` 应对策略

主查询路径：

```text
按 conversation_id 拉消息
按 app_id 查日志
按 user_id 查日志
按 created_at 做时间范围过滤
```

必备索引：

```sql
CREATE INDEX idx_messages_conversation_created
ON messages(conversation_id, created_at ASC, id ASC);

CREATE INDEX idx_messages_app_created
ON messages(app_id, created_at DESC, id DESC);

CREATE INDEX idx_messages_user_created
ON messages(user_id, created_at DESC, id DESC);
```

当 `messages` 超过 1000 万行，或日志查询明显影响在线请求时，评估：

```text
按月分区
历史消息归档
统计报表走异步汇总表
```

### 5.5 `document_chunks` 应对策略

主查询路径：

```text
按 document_id 查询 chunk
按 dataset_id 做向量检索
按 dataset_id 统计 chunk 数
```

必备索引：

```sql
CREATE INDEX idx_document_chunks_document_id
ON document_chunks(document_id);

CREATE INDEX idx_document_chunks_dataset_id
ON document_chunks(dataset_id);

CREATE INDEX idx_document_chunks_embedding_ivfflat
ON document_chunks
USING ivfflat (embedding vector_cosine_ops)
WITH (lists = 100);
```

触发条件：

- 单 dataset chunk < 10 万：pgvector 默认方案。
- 单 dataset chunk 接近 30 万：启动索引调参评审。
- 单 dataset chunk 远超 30 万且检索延迟不可接受：评估 HNSW、Postgres 升级或独立向量库。

### 5.6 `workflow_runs` / `workflow_run_steps` 应对策略

主查询路径：

```text
按 workflow_id 查运行历史
按 app_id 查运行历史
按 user_id 查个人运行记录
按 run_id 查 step 明细
```

必备索引：

```sql
CREATE INDEX idx_workflow_runs_workflow_created
ON workflow_runs(workflow_id, created_at DESC, id DESC);

CREATE INDEX idx_workflow_runs_app_created
ON workflow_runs(app_id, created_at DESC, id DESC);

CREATE INDEX idx_workflow_runs_user_created
ON workflow_runs(user_id, created_at DESC, id DESC);

CREATE INDEX idx_workflow_run_steps_run_order
ON workflow_run_steps(workflow_run_id, step_index ASC, id ASC);
```

当运行历史超过千万级时，优先：

```text
按 created_at 分区
保留近 90 天热数据
历史数据归档
```

### 5.7 统计类查询策略

禁止在线请求直接执行：

```sql
SELECT count(*) FROM messages;
SELECT count(*) FROM workflow_runs WHERE created_at > now() - interval '30 days';
SELECT user_id, count(*) FROM messages GROUP BY user_id;
```

应改为：

```text
后台任务定时汇总
管理后台读取汇总表
大范围统计走只读副本或异步任务
```

---

## 6. 分页查询注意事项

### 6.1 默认禁止深分页

禁止在大表上使用深分页：

```sql
-- 禁止用于大表
SELECT *
FROM messages
ORDER BY created_at DESC
LIMIT 20 OFFSET 100000;
```

原因：Postgres 仍需扫描并丢弃前 100000 行，数据越大越慢。

### 6.2 默认使用 Keyset Pagination

大表列表必须使用 keyset pagination。

倒序分页模板：

```sql
SELECT *
FROM messages
WHERE app_id = $1
  AND (created_at, id) < ($2, $3)
ORDER BY created_at DESC, id DESC
LIMIT $4;
```

第一页：

```sql
SELECT *
FROM messages
WHERE app_id = $1
ORDER BY created_at DESC, id DESC
LIMIT $2;
```

对应索引：

```sql
CREATE INDEX idx_messages_app_created
ON messages(app_id, created_at DESC, id DESC);
```

### 6.3 正序分页模板

会话消息通常按时间正序显示：

```sql
SELECT *
FROM messages
WHERE conversation_id = $1
  AND (created_at, id) > ($2, $3)
ORDER BY created_at ASC, id ASC
LIMIT $4;
```

对应索引：

```sql
CREATE INDEX idx_messages_conversation_created
ON messages(conversation_id, created_at ASC, id ASC);
```

### 6.4 小表允许 OFFSET

以下场景可以使用 OFFSET：

- 表规模确定很小，例如模型供应商列表。
- 后台配置页，数据量 < 1000。
- 非高频查询。

但 API 默认仍要限制：

```text
page_size <= 100
```

### 6.5 排序必须稳定

所有分页排序必须带唯一兜底字段：

```text
ORDER BY created_at DESC, id DESC
ORDER BY created_at ASC, id ASC
ORDER BY step_index ASC, id ASC
```

禁止只按非唯一字段分页：

```sql
-- 禁止
ORDER BY created_at DESC
```

---

## 7. 通用字段约定

### 7.1 业务主表通用字段

业务主表默认包含：

```sql
id BIGSERIAL PRIMARY KEY,
created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
deleted_at TIMESTAMPTZ NULL
```

适用表：

```text
users
apps
datasets
documents
model_providers
provider_models
agent_configs
workflows
mcp_servers
mcp_tools
api_keys
```

### 7.2 日志 / 流水表通用字段

日志和流水表默认包含：

```sql
id BIGSERIAL PRIMARY KEY,
created_at TIMESTAMPTZ NOT NULL DEFAULT now()
```

通常不包含：

```text
updated_at
deleted_at
```

适用表：

```text
messages
workflow_runs
workflow_run_steps
llm_call_logs
tool_call_logs
retrieval_logs
retrieval_log_chunks
```

如果日志记录需要状态流转，例如 `workflow_runs`，可以增加 `updated_at`，但不默认软删除。

### 7.3 所有权字段约定

用户拥有的资源统一使用：

```sql
owner_id BIGINT NOT NULL REFERENCES users(id)
```

适用：

```text
apps
datasets
mcp_servers
```

日志中记录操作者统一使用：

```sql
user_id BIGINT NOT NULL REFERENCES users(id)
```

适用：

```text
conversations
messages
workflow_runs
llm_call_logs
tool_call_logs
retrieval_logs
```

不要混用 `creator_id`、`created_by`、`user_id`、`owner_user_id`。

约定：

```text
owner_id = 资源归属，用于权限判断
user_id  = 行为发生者，用于日志和审计
```

### 7.4 状态字段约定

状态字段统一使用小写字符串：

```sql
status TEXT NOT NULL
```

常见状态：

```text
pending
running
succeeded
failed
cancelled
```

文档处理状态：

```text
pending
parsing
chunking
embedding
indexed
failed
```

状态字段必须配合业务检查约束：

```sql
ALTER TABLE documents
ADD CONSTRAINT chk_documents_status
CHECK (status IN ('pending', 'parsing', 'chunking', 'embedding', 'indexed', 'failed'));
```

不要使用无约束的任意字符串状态。

### 7.5 JSONB 字段约定

JSONB 字段命名统一：

```text
config
metadata
dsl
input
output
error_detail
```

使用场景：

- `config`：应用、模型、Agent 配置。
- `metadata`：文档、chunk 附加信息。
- `dsl`：Workflow 定义。
- `input` / `output`：运行记录输入输出。
- `error_detail`：结构化错误。

禁止把以下字段只放 JSONB：

- `owner_id`
- `app_id`
- `dataset_id`
- `status`
- `type`
- `created_at`
- `provider_model_id`
- 高频过滤字段
- 高频排序字段

### 7.6 类型字段约定

类型字段统一使用：

```sql
type TEXT NOT NULL
```

并加 CHECK 约束。

示例：

```sql
ALTER TABLE apps
ADD CONSTRAINT chk_apps_type
CHECK (type IN ('chat', 'agent', 'workflow'));
```

MVP 不强制使用 PostgreSQL enum。原因：enum 后续变更不如 CHECK 灵活。

### 7.7 金额、token、耗时字段约定

Token 数：

```sql
prompt_tokens INTEGER NOT NULL DEFAULT 0,
completion_tokens INTEGER NOT NULL DEFAULT 0,
total_tokens INTEGER NOT NULL DEFAULT 0
```

耗时：

```sql
latency_ms INTEGER NOT NULL DEFAULT 0
```

成本：

```sql
cost_microusd BIGINT NOT NULL DEFAULT 0
```

不要用浮点数存金额。

### 7.8 API Key 与敏感信息字段约定

API Key 只存哈希：

```sql
key_hash TEXT NOT NULL
```

禁止存明文 key。

模型供应商密钥如必须可再次使用，应存加密密文：

```sql
api_key_ciphertext TEXT NOT NULL
```

禁止字段命名为：

```text
api_key
secret
password
```

除非明确是 hash 或 ciphertext。

密码字段统一：

```sql
password_hash TEXT NOT NULL
```

### 7.9 时间字段约定

统一使用：

```sql
TIMESTAMPTZ
```

禁止使用：

```sql
TIMESTAMP WITHOUT TIME ZONE
```

所有服务端时间由数据库或 Go 服务以 UTC 处理，前端按本地时区展示。

---

## 8. AI 建表前置检查清单

AI 在新增或修改表结构前，必须逐项自检：

1. 这张表是业务主表、关系表，还是日志流水表？
2. 是否需要 `created_at`、`updated_at`、`deleted_at`？
3. 是否有明确 owner 或 user 语义？字段是否使用 `owner_id` / `user_id`？
4. 所有外键是否有索引？
5. 所有列表页查询是否有对应联合索引？
6. 是否存在业务唯一性？是否用唯一索引表达？
7. 是否可能成为大表？如果会，是否避免软删除和深分页？
8. 是否有 JSONB？JSONB 内是否藏了高频过滤字段？
9. 是否有状态字段？是否有 CHECK 约束？
10. 是否涉及 pgvector？是否明确 embedding 维度和 dataset 过滤路径？
11. 是否涉及敏感信息？是否只存 hash 或 ciphertext？
12. 是否有不带 LIMIT 的列表查询风险？
13. 是否有 `ORDER BY created_at` 但缺少 `id` 兜底？
14. 是否新增了中间件或超出 CLAUDE.md 的技术边界？

未通过以上检查，不应生成迁移文件。

---

## 9. 推荐 MVP 表清单

MVP 建议优先保留：

```text
users
api_keys

model_providers
provider_models

apps
agent_configs

conversations
messages

datasets
documents
document_chunks
app_datasets

workflows
workflow_runs
workflow_run_steps

mcp_servers
mcp_tools
app_mcp_tools
tool_call_logs
```

可延后：

```text
agent_datasets
agent_mcp_tools
workflow_datasets
workflow_mcp_tools
llm_call_logs
retrieval_logs
retrieval_log_chunks
```

MVP 可以先让 `apps` 直接绑定知识库和 MCP 工具；等 Agent / Workflow 的差异化配置变复杂后，再拆出更细的绑定表。

---

## 10. 一句话结论

Hify 的数据库设计应坚持：

```text
Postgres 承担主业务数据
pgvector 承担 MVP 和中期 RAG 检索
大表从第一天按增长路径设计
所有列表查询先设计索引再写代码
所有分页默认 keyset
所有通用字段统一命名和语义
```
