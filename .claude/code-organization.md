# Hify 后端代码组织规范(Code Organization Spec)

> 本文件是 Hify Go 后端的**操作级规范**,定义"每个文件应该长什么样、每行代码该放哪、跨域调用怎么写"。
> 与 [.claude/architecture.md](architecture.md) 配套使用:
> - **architecture.md** 定"边界与红线"(允许做什么 / 禁止做什么)
> - **本文件** 定"代码模板与执行细节"(具体怎么写)
> - 二者冲突时,以 **architecture.md** 为准并修复本文件。
>
> AI Assistant 在生成 / 修改 Go 代码前,**必须**先对照本文件 §11 的"AI 编码前置自检"。

---

## 一、域内文件清单(强制)

每个业务域 `internal/<domain>/` 目录下,**必须且只能**包含以下文件(按职责切分,文件名固定):

| 文件名 | 是否必须 | 职责(单一) | 严禁出现 |
|---|---|---|---|
| `model.go` | ✅ | GORM 模型(数据库视图);`TableName()`;实体类型(`Chunk` 等被跨域用到的实体) | 业务逻辑、HTTP 处理、外部包调用 |
| `repo.go` | ✅ | 数据访问层;`type repo struct{ db *gorm.DB }`;所有 SQL / GORM 查询 | 业务规则、HTTP、外部域调用 |
| `service.go` | ✅ | `Service` struct + `NewService(...)`;业务编排;**调用方接口声明** | 直接用 `*gorm.DB`、解析 HTTP 参数、`c.JSON()` |
| `handler.go` | ✅(若有 HTTP) | `Handler` struct + `Handler.Register(rg *gin.RouterGroup)`;参数绑定与响应 | 业务规则、SQL、调用其他域 |
| `dto.go` | ✅(若有 HTTP) | API 请求 / 响应结构(`XxxReq` / `XxxResp`)+ `binding` tag | GORM tag、表名、内部状态字段 |
| `errors.go` | 推荐 | 域错误常量:`ErrXxxNotFound`、`ErrXxxConflict` 等(`errors.New` / `fmt.Errorf` 包装) | 业务流程、HTTP 状态码 |
| `<feature>.go` | 按需 | 域内子能力实现(如 `agent/runner.go`、`workflow/engine.go`、`rag/splitter.go`)。**不允许**新建子目录除 `workflow/nodes/` 外 | 跨域调用具体 struct |
| `*_test.go` | 推荐 | 单元测试;依赖通过接口 mock | 真实数据库/网络调用(放 integration_test 里) |

**子目录例外**:仅 `workflow/nodes/` 允许建子目录(每个节点一个文件)。其他域**禁止**建子目录。

---

## 二、各层职责边界(强制)

### 2.1 `model.go`

```go
package rag

import (
    "time"
    "github.com/pgvector/pgvector-go"
    "gorm.io/gorm"
)

// Document 是 GORM 模型。⚠️ 仅在域内使用,绝不作为 HTTP 响应直接返回。
type Document struct {
    ID        int64          `gorm:"primaryKey"`
    DatasetID int64          `gorm:"index;not null"`
    Filename  string         `gorm:"size:255;not null"`
    Status    string         `gorm:"size:32;not null"`
    RawText   string         `gorm:"type:text"`
    CreatedAt time.Time
    UpdatedAt time.Time
    DeletedAt gorm.DeletedAt `gorm:"index"`
}

func (Document) TableName() string { return "documents" }

// Chunk 是跨域可见的实体类型(被 chat / agent / workflow 通过接口契约引用)。
// ✅ 这种"跨域共用值类型"允许 export。
type Chunk struct {
    ID         int64
    DocumentID int64
    Content    string
    Score      float32        // 检索得分,DB 里没有这列
    Embedding  pgvector.Vector `gorm:"type:vector(1536)"`
    Metadata   map[string]any  `gorm:"serializer:json"`
}

func (Chunk) TableName() string { return "document_chunks" }
```

**硬约束**:
- ❌ `model.go` 中不允许 `import "github.com/gin-gonic/gin"`、不允许任何 HTTP 相关逻辑
- ❌ 不允许调用其他域的包
- ✅ 字段命名遵循 Go 风格(`UserID` 而非 `user_id`),DB 列名通过 GORM tag 控制
- ✅ 所有时间字段统一用 `time.Time`,DB 端用 `TIMESTAMPTZ`
- ✅ 软删除统一用 `gorm.DeletedAt`(而非自定义 `deleted` 布尔)

### 2.2 `repo.go`

```go
package rag

import (
    "context"
    "errors"
    "gorm.io/gorm"
)

// repo 必须小写,域内私有。其他域永远拿不到它。
type repo struct {
    db *gorm.DB
}

func newRepo(db *gorm.DB) *repo { return &repo{db: db} }

// 方法签名规则:
// 1. 第一参数永远是 ctx context.Context(并通过 db.WithContext(ctx) 传给 GORM)
// 2. 返回 (Model, error) 或 ([]Model, error),不要返回 nil 配对的奇怪签名
// 3. 找不到统一返回 ErrNotFound(在 errors.go 定义),不要把 gorm.ErrRecordNotFound 漏出去
func (r *repo) GetDocumentByID(ctx context.Context, id int64) (*Document, error) {
    var d Document
    if err := r.db.WithContext(ctx).First(&d, id).Error; err != nil {
        if errors.Is(err, gorm.ErrRecordNotFound) {
            return nil, ErrDocumentNotFound
        }
        return nil, err
    }
    return &d, nil
}

func (r *repo) SearchChunksByEmbedding(ctx context.Context, datasetIDs []int64, vec pgvector.Vector, k int) ([]Chunk, error) {
    var chunks []Chunk
    err := r.db.WithContext(ctx).
        Select("id, document_id, content, metadata, embedding <=> ? AS score", vec).
        Where("dataset_id IN ?", datasetIDs).
        Order("embedding <=> ?", vec).
        Limit(k).
        Find(&chunks).Error
    return chunks, err
}
```

**硬约束**:
- ❌ `repo` 类型必须小写、域内私有
- ❌ repo 方法**不允许**含业务逻辑(权限判断、限额、组合调用),只做 CRUD + 简单查询组合
- ❌ repo 方法**不允许** import `gin` / 其他业务域
- ❌ 不允许在 repo 里 `panic` 或 `log.Fatal`,所有错误向上 return
- ✅ SQL/查询全部走 GORM,有特殊性能需求才允许 `r.db.Raw(...)`
- ✅ `gorm.ErrRecordNotFound` 必须转换为本域 `ErrXxxNotFound`(不让 GORM 错误穿透到 service)
- ✅ 涉及多表写入时 repo 暴露 `WithTx(tx *gorm.DB) *repo` 让 service 控制事务边界

### 2.3 `service.go`

```go
package rag

import (
    "context"
    "hify/internal/llm"
)

// Embedder 是本域(rag)对外部能力的"需求声明"。
// 由调用方(rag)定义,被调用方(provider)自然实现 —— 接口在调用方。
type Embedder interface {
    Embed(ctx context.Context, model string, texts []string) ([][]float32, error)
}

type Service struct {
    repo     *repo
    embedder Embedder         // 接口字段,具体实现由 app.go 注入
    parser   ParserClient     // 同样是接口
}

// 构造函数签名固定:NewService(<基础设施> , <跨域接口...>) *Service
// 不允许返回 (*Service, error) —— 构造期错误意味着配置有问题,在 app.go 里直接 panic 即可
func NewService(db *gorm.DB, e Embedder, p ParserClient) *Service {
    return &Service{repo: newRepo(db), embedder: e, parser: p}
}

// 业务方法签名规则:
// 1. 参数:context.Context + 业务参数(int64 ID、DTO 入参 已经被 handler 校验过)
// 2. 返回:业务实体 / DTO + error
// 3. 业务规则在这里实现:权限、限额、状态机、组合查询
func (s *Service) Retrieve(ctx context.Context, datasetIDs []int64, query string, k int) ([]Chunk, error) {
    if k <= 0 || k > 50 {
        return nil, ErrInvalidTopK   // 业务校验 → 返回域错误
    }
    vecs, err := s.embedder.Embed(ctx, "default", []string{query})
    if err != nil {
        return nil, fmt.Errorf("embed query: %w", err)
    }
    return s.repo.SearchChunksByEmbedding(ctx, datasetIDs, pgvector.NewVector(vecs[0]), k)
}
```

**硬约束**:
- ✅ `Service` 是域**唯一**对外 export 的核心 struct
- ✅ 跨域依赖必须用**调用方域内声明的 interface**,通过构造函数注入(详见 §4)
- ❌ service 方法**不允许**直接 `import "github.com/gin-gonic/gin"`,不允许接收 `*gin.Context`
- ❌ service **不允许**直接 `import` 其他业务域的 `Service` / 具体类型(只能 import 接口契约用到的类型,如 `rag.Chunk`)
- ❌ service 不允许 export 任何字段(struct field 全小写),通过方法操作
- ✅ 错误用 `fmt.Errorf("...: %w", err)` 包装并保留链;预期错误返回 `errors.go` 的常量
- ✅ 所有方法第一参数为 `ctx context.Context`,用于追踪、超时、取消

### 2.4 `handler.go`

```go
package rag

import (
    "net/http"
    "github.com/gin-gonic/gin"
)

type Handler struct {
    svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Register 是 handler 的统一入口名称,所有域必须叫这个。
func (h *Handler) Register(rg *gin.RouterGroup) {
    rg.POST("/retrieve", h.retrieve)
    rg.POST("/datasets", h.createDataset)
    rg.GET("/datasets/:id", h.getDataset)
}

func (h *Handler) retrieve(c *gin.Context) {
    var req RetrieveReq
    if err := c.ShouldBindJSON(&req); err != nil {
        httpx.BadRequest(c, err)             // 平台统一错误响应
        return
    }
    chunks, err := h.svc.Retrieve(c.Request.Context(), req.DatasetIDs, req.Query, req.K)
    if err != nil {
        httpx.WriteError(c, err)             // 域错误 → HTTP 状态码统一映射
        return
    }
    c.JSON(http.StatusOK, toRetrieveResp(chunks))   // model → DTO 转换
}
```

**硬约束**:
- ✅ handler 方法名小写、私有(只通过 `Register` 暴露路由)
- ❌ handler **不允许**写 SQL、不允许直接用 `*gorm.DB`、不允许调用其他域(只调本域 `svc`)
- ❌ handler **不允许**直接返回 GORM model;**必须**经 `dto.go` 中 `toXxxResp(...)` 转换
- ✅ HTTP 错误响应统一走 `internal/platform/httpx`(在那里完成域错误 → 状态码映射)
- ✅ `c.Request.Context()` 必须传给 service,**禁止**用 `context.Background()`
- ✅ 入参绑定优先 `ShouldBindJSON` / `ShouldBindQuery`(返回 error 而非 panic)

### 2.5 `dto.go`

```go
package rag

type RetrieveReq struct {
    DatasetIDs []int64 `json:"dataset_ids" binding:"required,min=1,dive,gt=0"`
    Query      string  `json:"query"       binding:"required,max=2000"`
    K          int     `json:"k"           binding:"required,min=1,max=50"`
}

type ChunkDTO struct {
    ID         int64          `json:"id"`
    DocumentID int64          `json:"document_id"`
    Content    string         `json:"content"`
    Score      float32        `json:"score"`
    Metadata   map[string]any `json:"metadata,omitempty"`
}

type RetrieveResp struct {
    Chunks []ChunkDTO `json:"chunks"`
}

// toXxxResp:GORM model / 实体 → DTO 转换。
// 所有"暴露给前端"的转换都在这里集中,绝不在 handler 里散写。
func toRetrieveResp(cs []Chunk) RetrieveResp {
    out := make([]ChunkDTO, 0, len(cs))
    for _, c := range cs {
        out = append(out, ChunkDTO{
            ID: c.ID, DocumentID: c.DocumentID,
            Content: c.Content, Score: c.Score, Metadata: c.Metadata,
        })
    }
    return RetrieveResp{Chunks: out}
}
```

**硬约束**:
- ✅ DTO 命名:请求 `XxxReq`,响应 `XxxResp`,内嵌实体 `XxxDTO`
- ✅ JSON tag 统一 snake_case(`document_id`),Go 字段统一驼峰(`DocumentID`)
- ✅ 所有入参字段都要写 `binding` tag(必填、长度、范围),不靠 service 兜底
- ❌ DTO **禁止**含 GORM tag(`gorm:"primaryKey"` 等)
- ❌ DTO **禁止**含敏感字段(密码哈希、API Key 明文、内部状态枚举)

### 2.6 `errors.go`

```go
package rag

import "errors"

var (
    ErrDatasetNotFound  = errors.New("rag: dataset not found")
    ErrDocumentNotFound = errors.New("rag: document not found")
    ErrInvalidTopK      = errors.New("rag: top-k out of range")
    ErrEmbeddingDimMismatch = errors.New("rag: embedding dim mismatch")
)
```

**硬约束**:
- ✅ 所有域错误用 `errors.New("<domain>: ...")` 前缀,便于日志排查
- ✅ 在 `internal/platform/httpx` 中集中映射 `errors.Is(err, rag.ErrDatasetNotFound) → 404`
- ❌ 不允许把 `gorm.ErrRecordNotFound` 直接 return 给 service —— repo 层必须翻译

---

## 三、各层调用方向矩阵(强制)

> 同一个域内,谁可以调谁:

| 调用方 ↓ \ 被调用方 → | model | repo | service | handler | dto | errors |
|---|---|---|---|---|---|---|
| **model** | — | ❌ | ❌ | ❌ | ❌ | ✅ |
| **repo** | ✅ | — | ❌ | ❌ | ❌ | ✅ |
| **service** | ✅ | ✅ | — | ❌ | ⚠️(只读 Req,转 DTO 在 dto.go) | ✅ |
| **handler** | ❌ | ❌ | ✅ | — | ✅ | ✅ |
| **dto.go**(转换函数) | ✅ | ❌ | ❌ | ❌ | — | ❌ |
| **errors.go** | ❌ | ❌ | ❌ | ❌ | ❌ | — |

**关键禁令**:
- 🚨 **handler 跳过 service 直接调 repo**:绝对禁止。所有 DB 操作必须经 service。
- 🚨 **service 直接 import gin**:绝对禁止。HTTP 关注点全部留在 handler。
- 🚨 **repo 调 service**:绝对禁止。这是分层倒置。
- 🚨 **model 引入业务依赖**:model 必须是"哑数据结构"。

---

## 四、跨模块(跨域)调用规则(强制)

### 4.1 三步骤(没有第四步)

> 当 A 域需要调 B 域的能力时,**必须**按以下三步走:

**步骤 1**:在 **A 域内** 声明需要的接口(命名按"动词式角色")
```go
// internal/agent/service.go
package agent

// agent 需要 "能拿到 LLM Provider 的人",但不关心具体是 provider 域还是别的
type ProviderGetter interface {
    Get(ctx context.Context, name string) (llm.Provider, error)
}
```

**步骤 2**:**A 域** 把接口作为 `Service` 字段,通过 `NewService` 参数注入
```go
type Service struct {
    repo      *repo
    providers ProviderGetter   // 接口字段
}
func NewService(db *gorm.DB, p ProviderGetter) *Service {
    return &Service{repo: newRepo(db), providers: p}
}
```

**步骤 3**:在 `internal/app.go` 装配时,**B 域的 `*Service`** 作为参数直接传入(Go 鸭子类型自动满足)
```go
// internal/app.go
providerSvc := provider.NewService(gdb)
agentSvc    := agent.NewService(gdb, providerSvc)  // providerSvc 自然实现 agent.ProviderGetter
```

### 4.2 接口位置 / 命名 / 大小

| 维度 | 规则 | 示例 |
|---|---|---|
| **位置** | 接口必须**定义在调用方域**的 `service.go` 顶部(或同域 `interfaces.go`),**禁止**在被调用方域 export 接口给别人 | `agent/service.go` 内 `type ProviderGetter interface{...}` |
| **命名** | 角色式(`-er` 结尾或 `XxxGetter` / `XxxRunner` / `XxxRetriever`),**禁止** `XxxInterface` / `IXxx` / `XxxAPI` | `ProviderGetter`, `Embedder`, `AgentRunner`, `ToolRegistry`, `Retriever` |
| **大小** | 1-3 个方法,只暴露 A 域**真正用到**的能力。**禁止** "胖接口"(把对方 Service 的全部方法照抄一遍) | `Embedder` 只有 `Embed(...)` 一个方法,不要带 `CreateProvider` |
| **可见性** | 接口本身大写 export(给同包的 service struct 字段用),但只在本域内出现 | `agent.ProviderGetter` ✅;**别人 import `agent.ProviderGetter` ❌** |

### 4.3 装配规则(在 `internal/app.go`)

```go
func NewApp(cfg *config.Config) (*App, error) {
    gdb := db.New(cfg)
    rdb := redis.New(cfg)

    // 装配顺序 = 依赖图拓扑序:被依赖的先建
    // L0/L1: 叶子(无业务依赖)
    userSvc     := user.NewService(gdb)
    apiKeySvc   := apikey.NewService(gdb, userSvc)         // apikey 仅依赖 user 类型契约
    providerSvc := provider.NewService(gdb)
    mcpSvc      := mcp.NewService(gdb, rdb)

    // L2: rag 依赖 provider(为 embedding 调用)
    ragSvc      := rag.NewService(gdb, providerSvc, parserClient)

    // L3: agent 依赖 provider/rag/mcp
    agentSvc    := agent.NewService(gdb, providerSvc, ragSvc, mcpSvc)

    // L4: chat / workflow(兄弟,互不依赖)
    chatSvc     := chat.NewService(gdb, agentSvc, providerSvc, ragSvc)
    workflowSvc := workflow.NewService(gdb, providerSvc, ragSvc, mcpSvc)

    return &App{
        User: userSvc, APIKey: apiKeySvc, Provider: providerSvc, MCP: mcpSvc,
        RAG: ragSvc, Agent: agentSvc, Chat: chatSvc, Workflow: workflowSvc,
    }, nil
}
```

**硬约束**:
- ✅ 所有 `NewService(...)` 调用**只能**出现在 `internal/app.go`,业务域代码里**禁止**出现别的域的 `NewService`
- ✅ 装配顺序按依赖层级:L0 → L1 → ... → L4
- ❌ **禁止**在 service 内部 `provider.NewService(...)` —— 这是隐式依赖,跑不过架构 review
- ✅ 若注入失败(配置缺失等),`app.go` 直接 `panic` 或 `os.Exit`,不要让 service 构造期返回 error

### 4.4 完整跨域调用代码模板

```go
// ===== A 域:agent =====
// internal/agent/service.go
package agent

import (
    "context"
    "hify/internal/llm"
    "hify/internal/rag"
)

// 声明:agent 需要的"外部能力"
type ProviderGetter interface {
    Get(ctx context.Context, name string) (llm.Provider, error)
}
type Retriever interface {
    Retrieve(ctx context.Context, datasetIDs []int64, query string, k int) ([]rag.Chunk, error)
}
type ToolRegistry interface {
    ListForAgent(ctx context.Context, agentID int64) ([]llm.Tool, error)
    Call(ctx context.Context, name string, args []byte) (string, error)
}

type Service struct {
    repo      *repo
    providers ProviderGetter
    retriever Retriever
    tools     ToolRegistry
}

func NewService(db *gorm.DB, p ProviderGetter, r Retriever, t ToolRegistry) *Service {
    return &Service{
        repo: newRepo(db), providers: p, retriever: r, tools: t,
    }
}

// ===== B 域:provider =====
// internal/provider/service.go(自然实现 agent.ProviderGetter)
package provider

import (
    "context"
    "hify/internal/llm"
)

type Service struct{ repo *repo }

func NewService(db *gorm.DB) *Service { return &Service{repo: newRepo(db)} }

// 这个方法签名碰巧匹配 agent.ProviderGetter,Go 鸭子类型自动满足
func (s *Service) Get(ctx context.Context, name string) (llm.Provider, error) {
    cfg, err := s.repo.GetByName(ctx, name)
    if err != nil { return nil, err }
    return llm.NewOpenAICompatible(cfg.BaseURL, cfg.APIKey), nil
}

// ===== 组装根:app.go =====
agentSvc := agent.NewService(gdb, providerSvc /* 满足 ProviderGetter */, ragSvc, mcpSvc)
```

### 4.5 跨域**禁止**清单(违反等同于 PR 直接 reject)

| ❌ 禁止 | 原因 | 正确写法 |
|---|---|---|
| `import "hify/internal/provider"` 在 agent 域内,且使用 `*provider.Service` | 直接依赖具体类型,无法替换/拆服务 | 用 agent 域内声明的 `ProviderGetter` 接口 |
| `provider` 域 export `type ProviderInterface interface{...}` 给 agent 用 | 接口在被调用方,违反 Go 习惯,导致接口臃肿 | 接口在调用方(agent 域)声明 |
| service 内部 `mcp.NewService(...)` | 隐式装配,绕开 app.go | 在 `app.go` 装配,通过参数注入 |
| `chat.Service` 直接读 `agent_configs` 表 | 跨域 DB 读,破坏归属 | chat 调 `agent.AgentRunner.Run(...)`,不读对方表 |
| `workflow.Service` import `agent.Service` 双向 | 形成循环,Go 编译失败 | 仅 workflow → agent;若需反向,Workflow 包成 MCP 工具 |

---

## 五、错误处理规范(强制)

```go
// errors.go: 域错误是常量
var ErrDatasetNotFound = errors.New("rag: dataset not found")

// repo: 翻译底层错误
if errors.Is(err, gorm.ErrRecordNotFound) {
    return nil, ErrDatasetNotFound
}

// service: 包装 + 添加上下文
if err != nil {
    return nil, fmt.Errorf("retrieve dataset %d: %w", id, err)
}

// handler: 走 platform/httpx 统一映射
if err != nil {
    httpx.WriteError(c, err)   // 内部 errors.Is 判断映射状态码
    return
}
```

**硬约束**:
- ✅ 用 `errors.Is` / `errors.As` 判错,**禁止** `err.Error() == "..."` 字符串比较
- ✅ 用 `%w` 包装保留错误链,**禁止** `%v` 丢失原始错误
- ✅ 不要在多层重复 log 同一错误(只在最外层 handler 或 platform 层 log 一次)
- ❌ **禁止** `panic` 在请求处理路径(只允许在程序启动期 / 不可恢复配置错误)

---

## 六、上下文与日志(强制)

```go
import "log/slog"

func (s *Service) Retrieve(ctx context.Context, datasetID int64, query string, k int) ([]Chunk, error) {
    // 通过 ctx 传 logger,不要包级全局 logger
    log := slog.With("domain", "rag", "dataset_id", datasetID)
    log.InfoContext(ctx, "retrieve start", "query_len", len(query), "k", k)

    chunks, err := s.repo.SearchChunksByEmbedding(ctx, []int64{datasetID}, vec, k)
    if err != nil {
        log.ErrorContext(ctx, "retrieve failed", "err", err)
        return nil, fmt.Errorf("search chunks: %w", err)
    }
    return chunks, nil
}
```

**硬约束**:
- ✅ 使用标准库 `log/slog`,**禁止**引入 zap / logrus / zerolog
- ✅ 所有 service / repo / 跨域调用第一参数 `ctx context.Context`
- ✅ 通过 `slog.With(...)` 加结构化字段,**禁止** `fmt.Sprintf` 拼日志消息
- ❌ **禁止**记录敏感字段:API Key、密码哈希、完整 Prompt(只记长度)、向量值
- ✅ trace_id / request_id 通过 middleware 注入 ctx,slog handler 自动写入

---

## 七、事务规范(强制)

```go
// repo 暴露 WithTx,让事务边界由 service 控制
func (r *repo) WithTx(tx *gorm.DB) *repo { return &repo{db: tx} }

// service 控制事务:用 GORM 的 Transaction 封装
func (s *Service) PublishWorkflow(ctx context.Context, id int64, dsl []byte) error {
    return s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
        txRepo := s.repo.WithTx(tx)
        if err := txRepo.ArchiveCurrent(ctx, id); err != nil {
            return err
        }
        if err := txRepo.InsertNewVersion(ctx, id, dsl); err != nil {
            return err
        }
        return nil
    })
}
```

**硬约束**:
- ✅ 事务边界**只**在 service 层划定;repo 不知道事务存在
- ❌ **禁止**在事务内部调用其他业务域的 service(网络/IO 操作不能锁住 DB 连接)
- ❌ **禁止**事务跨多个 HTTP 请求(saga / 两阶段提交 50 人量级用不到)
- ✅ 事务回滚仅靠 return error,**禁止**手动 `tx.Rollback()`(让 GORM 处理)

---

## 八、并发与 SSE 规范

```go
// SSE 流式输出:在 handler 里用 c.Stream
func (h *Handler) chatStream(c *gin.Context) {
    var req ChatStreamReq
    if err := c.ShouldBindJSON(&req); err != nil { httpx.BadRequest(c, err); return }

    chunks, err := h.svc.SendMessage(c.Request.Context(), req.AppID, req.Message)
    if err != nil { httpx.WriteError(c, err); return }

    c.Stream(func(w io.Writer) bool {
        select {
        case <-c.Request.Context().Done():
            return false
        case chunk, ok := <-chunks:
            if !ok { return false }
            c.SSEvent("message", chunk)
            return true
        }
    })
}
```

**硬约束**:
- ✅ service 返回 `<-chan llm.StreamChunk`(只读 channel),让 handler 决定怎么消费
- ✅ goroutine 启动必须监听 `ctx.Done()`,**禁止**裸 `go func(){...}()` 不带 ctx
- ✅ channel 由生产者关闭(`defer close(ch)`),消费者只读不关
- ❌ **禁止**在 handler 里写 `time.Sleep`、轮询业务状态

---

## 九、测试规范

```go
// service_test.go: 单元测试 mock 接口
func TestService_Retrieve_OK(t *testing.T) {
    db, _ := gorm.Open(sqlite.Open(":memory:"), nil)
    db.AutoMigrate(&Document{}, &Chunk{})

    mockEmbedder := &fakeEmbedder{vec: []float32{0.1, 0.2}}
    svc := NewService(db, mockEmbedder, nil)

    chunks, err := svc.Retrieve(context.Background(), []int64{1}, "hello", 5)
    require.NoError(t, err)
    require.Len(t, chunks, 0)   // 空库
}

type fakeEmbedder struct{ vec []float32 }
func (f *fakeEmbedder) Embed(_ context.Context, _ string, texts []string) ([][]float32, error) {
    out := make([][]float32, len(texts))
    for i := range texts { out[i] = f.vec }
    return out, nil
}
```

**硬约束**:
- ✅ 单元测试用接口 mock,SQLite in-memory 替 Postgres(只测业务逻辑)
- ✅ 集成测试放 `*_integration_test.go`,build tag `//go:build integration`,跑真 Postgres
- ✅ mock 用手写 fake 或 `uber-go/mock`,**禁止** `gomock` 之外的反射魔法
- ❌ **禁止**测试用 `time.Sleep` 等异步;用 channel / `sync.WaitGroup`

---

## 十、命名速查表

| 对象 | 规则 | 示例 ✅ | 反例 ❌ |
|---|---|---|---|
| 包名 | 全小写,域名一致,单词 | `agent`、`rag`、`apikey` | `Agent`、`api_key`、`ragModule` |
| 文件名 | 全小写 + 下划线 | `service.go`、`runner.go`、`agent_runner_test.go` | `Service.go`、`agentRunner.go` |
| 接口(跨域) | 角色式 + `-er` 或 `Getter` / `Runner` / `Registry` | `Embedder`、`AgentRunner`、`ToolRegistry` | `IEmbedder`、`EmbedderInterface`、`EmbedderAPI` |
| Service | 固定叫 `Service` | `agent.Service` | `agent.AgentService`、`agent.AgentSvc` |
| Repo | 固定叫小写 `repo` | `repo` | `Repository`、`AgentRepo` |
| 构造函数 | `NewXxx` | `NewService`、`NewHandler` | `CreateService`、`InitService` |
| DTO | `XxxReq` / `XxxResp` / `XxxDTO` | `RetrieveReq`、`ChunkDTO` | `RetrieveRequest`、`ChunkVO` |
| 域错误 | `Err<域>已隐含,直接 ErrXxx` | `ErrDatasetNotFound`(消息含 `rag:` 前缀) | `ErrorDataset`、`DatasetNotFoundErr` |
| 路由路径 | 复数 + kebab-case | `/api/datasets/:id`、`/api/api-keys` | `/api/dataset/:id`、`/api/apiKeys` |
| JSON 字段 | snake_case | `dataset_id`、`created_at` | `datasetId`、`createdAt` |
| DB 列名 | snake_case 复数表 | `documents`、`document_chunks` | `Document`、`DocumentChunk` |

---

## 十一、AI 编码前置自检清单(强制)

> AI Assistant 在生成 / 修改任何 Go 代码前,**必须**先在心里走一遍:

- [ ] **新文件位置**:是否落在 `internal/<domain>/` 下,文件名是否在 §1 清单内?
- [ ] **新代码归属层**:这段代码该进 model / repo / service / handler / dto 哪一个?**禁止跨层**(比如 SQL 出现在 service 里)
- [ ] **新引入的 `import`**:是否对照 [.claude/architecture.md §12 import 矩阵](architecture.md#十二放心-import-矩阵pr-自检表)合规?
- [ ] **跨域调用**:是否走"调用方声明接口"模式(§4)?有没有偷偷 import 对方 `Service`?
- [ ] **接口大小**:声明的 interface 是否 ≤3 个方法且只含真正用到的能力?
- [ ] **构造函数**:`NewService(...)` 是否只在 `internal/app.go` 调用?业务域内有没有偷藏 `NewXxxService`?
- [ ] **DB 错误翻译**:repo 是否把 `gorm.ErrRecordNotFound` 翻译成本域 `ErrXxxNotFound`?
- [ ] **HTTP 隔离**:service 有没有 import `gin`?有没有接收 `*gin.Context`?
- [ ] **DTO 转换**:handler 有没有直接返回 GORM model?转换函数是否在 `dto.go`?
- [ ] **可见性**:新 export 的符号是否在 §1.1 / architecture.md §7 白名单内?
- [ ] **跨域硬边界**:有没有违反 architecture.md §11(`agent`/`workflow` 不读 apps 表、chat 不 import workflow、agent↔workflow 单向、middleware 不 import user)?
- [ ] **错误处理**:返回 error 用 `%w` 包装?判错用 `errors.Is`?未在 hot path 里 `panic`?
- [ ] **ctx 透传**:所有 service / repo 第一参数是 `ctx context.Context`?goroutine 是否监听 `ctx.Done()`?
- [ ] **lint**:代码能过 `go vet ./...` 与 `golangci-lint run`?

**任何一项 ❌ → 不要提交,先修改 / 先讨论。**

---

## 十二、新建一个域的标准流程(模板)

> 当确实需要新加业务域(比如二期加 `feedback` 域),按以下顺序执行,缺一不可:

1. **更新 architecture.md**:
   - §2 目录骨架补一行 `├── feedback/`
   - §11 跨域边界硬约束:补充该域的表归属
   - §12 import 矩阵:补一行一列(行权限 + 列权限)

2. **更新本文件**:
   - 如果该域引入新模式(如长任务 / WebSocket),在对应章节补规则

3. **创建目录骨架**:
   ```
   internal/feedback/
     ├─ model.go
     ├─ repo.go
     ├─ service.go
     ├─ handler.go
     ├─ dto.go
     └─ errors.go
   ```

4. **写 migration**:`migrations/YYYYMMDDHHMMSS_create_feedbacks.up.sql`

5. **在 `internal/app.go` 装配**:
   ```go
   feedbackSvc := feedback.NewService(gdb)
   // ... return &App{..., Feedback: feedbackSvc}
   ```

6. **在 `internal/router.go` 注册路由**:
   ```go
   a.Feedback.Handler.Register(api.Group("/feedbacks"))
   ```

7. **Code Review**:对照本文 §11 自检清单 + architecture.md §14 强制清单。

---

## 变更记录

- **2026-06-16(首版)**:从 architecture.md 派生,定义"操作级"代码组织规范——文件清单、各层职责、跨域调用三步骤、错误/日志/事务/SSE/测试规范、AI 前置自检清单。本文件聚焦"AI 直接可执行的模板",architecture.md 聚焦"边界与红线"。
