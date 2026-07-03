# RAG 模块设计(阶段 0 · TASKS.md §1.6)

> 对应 `TASKS.md` P0-RAG-001..008 + P0-WEB-006 + P0-JOINT-004。
> 上位约束:`CLAUDE.md`(宪法 §2.1 RAG / §3.5 embedding 硬约束 / §7 红线 6 向量规模)、
> `docs/dev/stage0-api-contracts.md §7`、`docs/dev/database-design-spec.md §2.7`、
> `.claude/architecture.md §11/§12`(rag 域边界)。
> 交付节奏遵循 `.claude/skills/module-delivery.md` 六阶段。

---

## 1. 范围

### 做(阶段 0)

- **dataset CRUD**:创建时绑定 embedding model(`provider_models.id`)+ embedding_dim,**创建后不可修改**(§3.5 硬约束)。
- **Markdown/TXT 上传**:`.md` / `.txt`,≤50MB,本地磁盘存储,document 状态流转 `pending → indexed | failed`。
- **固定分段**:800 字符/chunk + 100 重叠,自研 splitter。
- **embedding 生成 + pgvector 入库**:走 `provider.ResolveByModelID` 装饰器栈(红线 10),批量调用。
- **dataset-filtered 向量检索**:`WHERE dataset_id=? ORDER BY embedding <=> $1 LIMIT k`,**禁止全库检索**。
- **接入 chat**:`ChatStreamReq.dataset_ids` 非空 → 检索 chunk → 拼 system prompt → 流式回答。

### 不做(不做清单)

- PDF/Word/HTML 解析(走 parser Python 微服务,二期;§3.6)。
- 混合检索 / Rerank / 元数据过滤(§2.3 砍)。
- 父子分段 / 问答分段(§2.3 砍,固定分段解决 80% 场景)。
- `app_datasets` 绑定表(阶段 0 chat 请求临时传 `dataset_ids`;P0-RAG-008 验收明示)。
- `retrieval_logs` / `retrieval_log_chunks` 检索日志(database-design-spec 标注"可选",阶段 0 不做)。
- 异步任务队列(阶段 0 同步处理;asynq worker 二期)。
- 向量索引(IVFFlat/HNSW):阶段 0 顺序扫描,触及 30 万 chunk 再评审(红线 6)。

---

## 2. 功能模块

| 模块 | 职责 | 实现 |
|---|---|---|
| 知识库管理 | dataset CRUD + 权限(owner/admin) | `rag/service.go` + `repo.go` |
| 文件上传 + 存储 | MD/TXT 接收、落盘、document 记录 | `rag/service.go` + 本地磁盘 `data/uploads/` |
| 分段 | 固定字符切分 + 重叠 | `rag/splitter.go`(纯函数,单测) |
| embedding 入库 | 批量向量化 + dim 校验 + pgvector 写入 | `rag/service.go` 经 `EmbeddingModelResolver` |
| 向量检索 | dataset 过滤 + `<=>` 余弦排序 | `rag/repo.go` |
| chat 接入 | chat 声明 `Retriever`,rag 实现,拼 prompt | `chat/service.go` + `app.go` 注入 |

### 模块协作时序(上传 → 检索 → 问答)

```
上传:
  POST /api/datasets/:id/documents (multipart file)
    → 校验类型/大小 → 落盘 data/uploads/<dataset_id>/<doc_id>/<filename>
    → document 记录 status=pending
    → 读文本(MD/TXT 直接读) → splitter 切 chunk
    → EmbeddingModelResolver.ResolveByModelID(dataset.embedding_model_id) → llm.Provider
    → provider.Embedding(batch chunks) → 校验返回 dim == dataset.embedding_dim
    → 批量写 document_chunks(status=indexed) → 更新 document.status=indexed
    → 失败任一环节:document.status=failed(不抛半成品)

检索:
  chat.StreamChat(dataset_ids 非空)
    → Retriever.Retrieve(ctx, dataset_ids, query, k=5)
    → repo.Search: WHERE dataset_id IN (...) ORDER BY embedding <=> query_emb LIMIT 5
    → 返回 []rag.Chunk{content, score, document_id, filename}
    → chat 拼 system prompt: "依据以下资料回答...\n\n{chunks}"
```

---

## 3. 数据模型(DDL)

### 3.1 表结构(迁移 000005)

```sql
-- datasets:知识库元数据。业务主表,软删除。
CREATE TABLE datasets (
    id                BIGSERIAL    PRIMARY KEY,
    name              VARCHAR(128) NOT NULL,
    description       TEXT         NOT NULL DEFAULT '',
    embedding_model_id BIGINT      NOT NULL REFERENCES provider_models(id),
    embedding_dim     INTEGER      NOT NULL,
    owner_id          BIGINT       NOT NULL REFERENCES users(id),
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at        TIMESTAMPTZ  NULL,
    CONSTRAINT chk_datasets_dim CHECK (embedding_dim > 0)
);
-- embedding_model_id / embedding_dim 创建后不可改:service 层 UPDATE 不含这两列(DB 层不加强制,因阶段0无 ALTER 锁;靠 service 拦截 + §3.5 文档约束)。

-- documents:文档记录。硬删除 + CASCADE chunks。
CREATE TABLE documents (
    id          BIGSERIAL    PRIMARY KEY,
    dataset_id  BIGINT       NOT NULL REFERENCES datasets(id) ON DELETE CASCADE,
    filename    VARCHAR(255) NOT NULL,
    size_bytes  BIGINT       NOT NULL,
    status      VARCHAR(16)  NOT NULL DEFAULT 'pending',
    error_msg   TEXT         NOT NULL DEFAULT '',
    storage_path TEXT        NOT NULL,           -- 相对路径,不暴露给用户
    chunk_count INTEGER      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT chk_documents_status CHECK (status IN ('pending','indexing','indexed','failed'))
);

-- document_chunks:向量数据。大表(§5.4),不软删。
--   embedding 用变长 vector 列(不指定 N):不同 dataset dim 不同,同表混存。
--   pgvector 变长 vector 支持 <=> 只要两两同维(同 dataset 绑定单模型保证)。
--   阶段0 顺序扫描,不上 IVFFlat/HNSW(索引需固定维度)。红线 6:触及 30 万再评审。
CREATE TABLE document_chunks (
    id          BIGSERIAL    PRIMARY KEY,
    document_id BIGINT       NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    dataset_id  BIGINT       NOT NULL REFERENCES datasets(id) ON DELETE CASCADE,
    content     TEXT         NOT NULL,
    chunk_index INTEGER      NOT NULL,
    embedding   vector       NOT NULL,
    metadata    JSONB        NOT NULL DEFAULT '{}'::jsonb,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now()
);
```

### 3.2 索引

```sql
-- dataset 列表:owner 过滤 + 时间倒序(部分索引,仅未软删)。
CREATE INDEX idx_datasets_owner_created ON datasets (owner_id, created_at DESC, id DESC) WHERE deleted_at IS NULL;
-- provider/model 删除时反查引用(provider.ReferenceChecker.ModelInUse 用,§11 rag 不读 apps/datasets 表)。
CREATE INDEX idx_datasets_embedding_model_id ON datasets (embedding_model_id);

-- 文档列表:按 dataset 倒序。
CREATE INDEX idx_documents_dataset_created ON documents (dataset_id, created_at DESC, id DESC);
-- 文档状态查询(轮询 indexing/failed)。
CREATE INDEX idx_documents_status ON documents (status) WHERE status IN ('pending','indexing');

-- 检索主路径:先按 dataset 过滤再相似度排序。**禁止全库检索**(service 强制传 dataset_ids)。
CREATE INDEX idx_chunks_dataset ON document_chunks (dataset_id);
-- 文档删除时连带删 chunk(FK CASCADE 已管,此索引供反查/统计)。
CREATE INDEX idx_chunks_document ON document_chunks (document_id);
```

### 3.3 关键决策(阶段 2 已锁定)

| 决策 | 取值 | 理由 |
|---|---|---|
| 向量列维度 | 变长 `vector`(不指定 N) | 不同 embedding 模型 dim 不同(768/1536/3072),同表混存;同 dataset 绑定单模型保证 `<=>` 两两同维 |
| 向量索引 | 阶段0 不上 | 顺序扫描,<10 万 chunk 毫秒级;IVFFlat/HNSW 需固定维度,与变长列冲突;红线 6 触及 30 万再评审 |
| dataset → model 引用 | `embedding_model_id` REFERENCES `provider_models(id)` | 与 `apps.provider_model_id` 一致;db-design-spec §2.7 N:1;删 provider/model 时可 in_use 检查 |
| embedding_dim 不可改 | service 层 UPDATE 不含该列 | §3.5 硬约束;切模型 = 全量重建(删 chunks 重 embedding) |
| documents 软删 | 硬删除 + CASCADE chunks | 文档是数据载体,删即清;无业务需保留软删行 |
| datasets 软删 | 软删除 | 业务主表,防误删;name 不设唯一(允许同名) |
| document_chunks 软删 | 不软删,FK CASCADE | 大表,日志性质 |
| FK ON DELETE | datasets CASCADE → documents → chunks | 删知识库连带清文档+向量 |
| embedding_model_id ON DELETE | RESTRICT(默认) | 有文档引用时禁止删 model;service 层先做 in_use 检查返回 409 |

---

## 4. API 接口设计(对齐 stage0-api-contracts §7)

### 4.1 端点总览

| Method | Path | 鉴权 | 说明 |
|---|---|---|---|
| GET | `/api/datasets` | JWT | 列表(自己的;admin 全部) |
| POST | `/api/datasets` | JWT | 创建(绑 embedding_model_id + dim) |
| GET | `/api/datasets/:id` | JWT | 详情 + 文档计数 |
| DELETE | `/api/datasets/:id` | JWT | 删除(owner/admin,CASCADE) |
| GET | `/api/datasets/:id/documents` | JWT | 文档列表 |
| POST | `/api/datasets/:id/documents` | JWT | 上传(multipart,MD/TXT,≤50MB) |
| DELETE | `/api/datasets/:id/documents/:doc_id` | JWT | 删文档(owner/admin) |

### 4.2 契约偏离修正

stage0-api-contracts §7 原写 `embedding_model`(字符串)+ `embedding_dim`。本设计改为引用 `provider_models.id`:

- **请求** `POST /api/datasets`:`{ "name", "description", "embedding_model_id": <int64> }`(`embedding_dim` 由 service 从 `provider_models.embedding_dim` 取,**不允许前端传**,防篡改)。
- **响应** dataset item:`{ "id", "name", "description", "embedding_model_id", "embedding_model": "<model_name>", "embedding_dim", "owner_id", "created_at" }`(`embedding_model` 字符串是 join 出来的展示名)。
- 落地时同步修订 `stage0-api-contracts.md §7`。

### 4.3 错误码(对齐 §9)

| code | HTTP | 触发 |
|---|---|---|
| `dataset_not_found` | 404 | dataset id 不存在 |
| `document_not_found` | 404 | document id 不存在 |
| `model_not_found` | 404 | embedding_model_id 不存在 |
| `validation_failed` | 400 | DTO 校验失败 / model 不是 embedding 能力 |
| `unsupported_file_type` | 400 | 非 md/txt |
| `payload_too_large` | 413 | >50MB |
| `embedding_unavailable` | 503 | embedding 调用失败(dim 不符 / provider 故障) |

---

## 5. 跨域接口(rag / chat / provider / llm)

### 5.1 依赖关系

```
chat ──(Retriever 接口,⚠️ rag.Chunk 类型)──> rag
rag  ──(EmbeddingModelResolver 接口,⚠️)──> provider
rag  ──(EmbedReq/EmbedResp/Provider)──> llm  ✅
rag  ──(UserIDGetter)──> [router 注入 user.CurrentUserID]  ❌ 不 import user
```

### 5.2 接口 1 · `rag.EmbeddingModelResolver`(rag 声明,provider 实现)

```go
// rag/service.go
// 把 dataset.embedding_model_id 解析为「已包装装饰器的 llm.Provider + model name」。
// 签名与 chat.ProviderModelResolver 相同;rag 独立声明(接口在调用方,§architecture)。
type EmbeddingModelResolver interface {
    ResolveByModelID(ctx context.Context, modelID int64) (llm.Provider, string, error)
}
```

`provider.Service.ResolveByModelID` 已实现(model_id → provider_models + model_providers → `s.Get(name)` → 装饰器栈),能力无关(LLM/embedding 通用)。rag 调 `provider.Embedding(ctx, EmbedReq{Model, Inputs})`。

### 5.3 接口 2 · `chat.Retriever`(chat 声明,rag 实现)

```go
// chat/service.go
// chat 调 rag 的检索能力。chat 不 import rag.Service(§12 ❌),但可 import rag.Chunk 类型(§9 ⚠️ 类型契约)。
type Retriever interface {
    Retrieve(ctx context.Context, datasetIDs []int64, query string, k int) ([]rag.Chunk, error)
}

// rag/service.go
type Chunk struct {
    DocumentID int64
    DatasetID  int64
    Content    string
    Score      float64
    Filename   string
}
func (s *Service) Retrieve(ctx context.Context, datasetIDs []int64, query string, k int) ([]Chunk, error)
```

### 5.4 接口 3 · `provider.ReferenceChecker`(provider 已声明,rag 实现)

provider 删 model 时需检查 datasets 是否引用。rag 实现 `ModelInUse(ctx, modelID) (bool, error)`(查 datasets.embedding_model_id),`app.go` 注入 `providerSvc.SetReferenceChecker`。当前 chat 已实现 `ModelInUse`/`ProviderInUse`;rag 接入后需**扩展** provider 的 reference checker 链(chat + rag 都查)。决策点见阶段 3。

### 5.5 app.go 装配(解循环)

```go
ragSvc := rag.NewService(gdb, providerSvc, opts...)          // rag 依赖 provider(经接口)
providerSvc.SetReferenceChecker(ragSvc)                      // rag 反向满足 provider 的 in_use 检查
chatSvc := chat.NewService(gdb, providerSvc, WithRetriever(ragSvc))  // chat 依赖 rag(经接口)
```

---

## 6. 决策汇总(已锁定,阶段 1 用户确认)

1. ✅ 向量列:变长 `vector` + 顺序扫描,阶段0 不上索引。
2. ✅ dataset → model:`embedding_model_id` REFERENCES `provider_models(id)`,`embedding_dim` service 从 model 取,前端不传。
3. ✅ 分段:固定 800 字符 + 100 重叠。
4. ✅ 上传:同步 + 批量 embedding,status pending→indexed/failed。
5. ✅ chat 接入:chat 声明 `Retriever` 返回 `[]rag.Chunk`(architecture §10.1)。
6. ✅ 文件存储:`data/uploads/<dataset_id>/<doc_id>/<filename>`,删文档删文件。
7. ✅ 检索 k=5;50MB 上限;MD/TXT 直接读文本(不调 parser)。
8. ✅ embedding 走 `provider.ResolveByModelID` 装饰器栈(红线 10)。

---

## 7. 任务拆分(对齐 TASKS.md)

| 任务 | 阶段 | 产出 |
|---|---|---|
| P0-RAG-001 | 2 | 000005 迁移(datasets/documents/document_chunks)+ 集成测试 |
| P0-RAG-002 | 3 | dataset CRUD API |
| P0-RAG-003 | 3 | 上传存储策略(本地磁盘 + 路径规则) |
| P0-RAG-004 | 3 | MD/TXT 上传 API + document 状态流转 |
| P0-RAG-005 | 3 | splitter(800/100)+ chunk 入库 |
| P0-RAG-006 | 3 | embedding 批量调用 + dim 校验 + pgvector 写入 |
| P0-RAG-007 | 3 | dataset-filtered 检索 repo |
| P0-RAG-008 | 3 | chat.Retriever 注入 + StreamChat 拼 prompt |
| P0-WEB-006 | 4 | datasets API 封装 + 知识库页 + 聊天页选 dataset |
| P0-JOINT-004 | 5 | smoke 09-12 + joint-004 记录 |

---

## 变更记录

- **2026-07-03**:首版创建。阶段 1 咨询确认 4 项关键决策(向量列变长 + 顺序扫描 / dataset 引用 provider_models.id / 固定 800+100 分段 / 同步批量 embedding)。契约偏离 §7(embedding_model 字符串 → embedding_model_id)待落地时同步修订。
