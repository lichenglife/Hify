# Hify LLM 调用稳定性方案(Reliability Spec)

> Hify 调用 OpenAI / Claude / Gemini / Ollama 等外部 LLM API:慢、不稳定、各厂商姿势各异。
> 本文件给出**线程管理 / 容错 / 超时 / 重试**四个维度的统一工程方案,作为 [.claude/architecture.md](architecture.md) §8(`internal/llm/` 边界)的实施附录。
>
> **职责分工**:
> - architecture.md 定 `internal/llm/` 的"边界"(包含什么、不包含什么)
> - **本文件** 定"内容"——可靠性中间件如何分层、默认参数、错误分类、装饰器叠加顺序
> - [code-organization.md](code-organization.md) 定"代码组织模板"
>
> 三者必须同步更新。

---

## 一、总体设计原则

1. **统一抽象 + 厂商差异下沉**:`internal/llm/` 包定义 `Provider` 接口与可靠性中间件;各厂商客户端只关心协议适配。
2. **可靠性是装饰器,不是侵入**:Timeout / Retry / Breaker / Bulkhead 全部作为 `Provider` 的"包装层",叠加顺序固定,关掉某一层不影响其他。
3. **同步路径 vs 异步路径分开建模**:用户在线对话(`chat`/`agent`)走"快失败 + 短重试 + 高响应";批量任务(文档 embedding、知识库索引)走"asynq + 长重试 + 死信队列"。
4. **一切跑在 ctx 上**:goroutine 必须监听 `ctx.Done()`;超时一律靠 `context.WithTimeout`,不靠业务代码 `time.Sleep`。
5. **错误分类决定一切策略**:`Retryable` / `RateLimited` / `ClientError` / `Fatal` 是判决"要不要重试、要不要熔断、要不要回退"的唯一依据。

### 装饰器叠加顺序(从外到内,**强制**)

```
caller
  └─ MetricsProvider           // 最外层:埋点(成功/失败/延迟)
      └─ TimeoutProvider       // 总超时(请求级 ctx)
          └─ CircuitBreakerProvider  // 熔断(连续失败时直接拒绝)
              └─ BulkheadProvider    // 资源隔离(每厂商并发上限)
                  └─ RetryProvider   // 重试(指数退避 + 抖动)
                      └─ RawProvider // openai/claude/gemini/ollama 客户端
```

**为什么是这个顺序**:
- **重试在熔断内层**:熔断看到的是"重试后仍失败"的事件,避免一次失败被多次计数
- **Bulkhead 在重试外层**:避免重试期间还占着别人的并发槽
- **熔断在 Bulkhead 外层**:熔断打开时直接 short-circuit,不消耗 Bulkhead 槽位
- **超时最外**:用户层面的总耗时不被装饰器自身放大
- **Metrics 最外**:把所有可靠性策略产生的拒绝、降级都计入指标

---

## 二、四个维度的详细方案

### 2.1 线程(Goroutine)管理

#### 路径 A:在线对话(chat / agent / workflow LLM 节点)

- **每请求一个 handler goroutine**(`gin` 自动给)。LLM 调用同步阻塞,**不再额外起 goroutine**(SSE 写流也用主 goroutine,避免 channel 多余编排)。
- **流式专用 goroutine**:当 LLM SDK 返回流式 reader,需要单独 goroutine 把 chunk push 进 `chan StreamChunk`。这个 goroutine 必须:
  - `defer close(ch)` —— 由生产者关闭
  - 监听 `ctx.Done()` 立即退出
  - 监听客户端断开(`c.Request.Context().Done()`)
- **per-provider Bulkhead**:每个 `model_provider` 配一个 buffered channel 当并发闸门,默认 `concurrency=20`。OpenAI 与 Ollama 互不影响,某家挂了不会拖垮其他。

```go
// internal/llm/bulkhead.go
type bulkheadProvider struct {
    inner Provider
    sem   chan struct{}   // buffered channel = concurrency limit
    name  string
}

func (b *bulkheadProvider) Chat(ctx context.Context, req ChatReq) (ChatResp, error) {
    select {
    case b.sem <- struct{}{}:
        defer func() { <-b.sem }()
    case <-ctx.Done():
        return ChatResp{}, ctx.Err()
    case <-time.After(2 * time.Second):
        return ChatResp{}, ErrBulkheadFull   // 闸门满 + 等不到 = 立即拒绝
    }
    return b.inner.Chat(ctx, req)
}
```

#### 路径 B:批量任务(文档解析 + chunk + embedding)

- **统一走 asynq**(CLAUDE.md §3.4 已选型):任务入 Redis,worker 进程出队消费,**一个文档一个任务**。
- **worker 内部 fan-out**:一个文档可能切 1000 个 chunk,worker 内部用**有界 errgroup** 并发 embed,并发度 `min(provider.concurrency, 10)`。
- **goroutine 不裸跑**:统一 `golang.org/x/sync/errgroup` + `WithContext`,任意一个失败 ctx 被 cancel,其他 goroutine 立即收手。

```go
// embedding fan-out 模板
func (s *Service) IndexDocument(ctx context.Context, docID int64) error {
    chunks, _ := s.repo.ListChunks(ctx, docID)

    g, gctx := errgroup.WithContext(ctx)
    g.SetLimit(10)   // 关键:有界 fan-out

    for _, ch := range chunks {
        ch := ch
        g.Go(func() error {
            vec, err := s.embedder.Embed(gctx, "default", []string{ch.Content})
            if err != nil { return err }
            return s.repo.UpdateEmbedding(gctx, ch.ID, vec[0])
        })
    }
    return g.Wait()
}
```

#### 反模式(禁止)

- ❌ `go func() { llm.Chat(...) }()` 不带 ctx
- ❌ `sync.WaitGroup` + 无限 fan-out(N 个 chunk 起 N 个 goroutine 直接打爆 OpenAI 限频)
- ❌ 全局 `MaxGoroutines` 计数(粒度太粗;Bulkhead 必须按 provider 隔离)
- ❌ goroutine 内部 `panic` 不 recover —— 流式 goroutine 必须 `defer recover` 并把 panic 转成 error 写入 channel

---

### 2.2 超时(Timeout)

#### 三层超时模型(强制)

| 层 | 默认值 | 控制点 | 触发后 |
|---|---|---|---|
| **连接超时** `DialTimeout` | 5s | `http.Transport.DialContext` | 立即返回 `*net.OpError`,**可重试** |
| **首字节超时** `ResponseHeaderTimeout` | 30s | `http.Transport` | 返回 `i/o timeout`,**可重试**(请求未被对方处理) |
| **整体调用超时** | 同步 60s / 异步任务 600s | `context.WithTimeout` | `ctx.Err() == DeadlineExceeded`,**只在首字节前可重试** |
| **流式空闲超时** | 30s(两个 chunk 之间) | 自定义 reader 包装 | 关闭流,**不重试**(已经吐出部分内容) |

#### HTTP Client 配置

```go
// internal/llm/httpclient.go
func NewLLMHTTPClient(cfg ProviderCfg) *http.Client {
    return &http.Client{
        // ⚠️ 不在 Client 上设 Timeout,而在 ctx 上控,SSE 流式才能正常拉
        Transport: &http.Transport{
            DialContext: (&net.Dialer{
                Timeout:   5 * time.Second,
                KeepAlive: 30 * time.Second,
            }).DialContext,
            TLSHandshakeTimeout:   5 * time.Second,
            ResponseHeaderTimeout: 30 * time.Second,
            IdleConnTimeout:       90 * time.Second,
            MaxIdleConnsPerHost:   20,
            MaxConnsPerHost:       50,
        },
    }
}
```

#### 整体超时:在调用方注入

```go
// chat 域(在线请求)
ctx, cancel := context.WithTimeout(c.Request.Context(), 60*time.Second)
defer cancel()
resp, err := provider.Chat(ctx, req)

// 异步任务(asynq handler)
ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
defer cancel()
```

#### 流式空闲超时(关键)

普通 `http.Client.Timeout` 在 SSE 下会**直接掐流**,所以不能用。必须包一个 idle reader:

```go
// internal/llm/idletimeout.go
type idleReader struct {
    r       io.Reader
    timeout time.Duration
}

func (ir *idleReader) Read(p []byte) (int, error) {
    type result struct { n int; err error }
    ch := make(chan result, 1)
    go func() {
        n, err := ir.r.Read(p)
        ch <- result{n, err}
    }()
    select {
    case res := <-ch:
        return res.n, res.err
    case <-time.After(ir.timeout):
        return 0, ErrStreamIdleTimeout   // 30s 没新 chunk → 关流
    }
}
```

#### 反模式

- ❌ `http.Client{Timeout: 60s}` —— SSE 会被无差别掐
- ❌ 在 service 里 `time.AfterFunc` 自己造超时 —— 永远用 ctx
- ❌ 只设整体超时不设连接超时 —— 网络抖动会消耗满整个 60s 才失败
- ❌ 异步任务用同步路径的超时(60s)—— embedding 一批 100 条都不止 60s

---

### 2.3 重试(Retry)

#### 错误分类决策表(权威)

| 错误类型 | 例子 | 是否重试 | 备注 |
|---|---|---|---|
| **网络错误** | `connection refused` / `i/o timeout` / TLS 失败 | ✅ 重试 | 请求多半未到对方 |
| **5xx** | `502 Bad Gateway` / `503` / `504` | ✅ 重试 | 上游临时故障 |
| **429** | Rate limit | ✅ 重试 | **必须读 `Retry-After` header** |
| **499 / context canceled** | 客户端断开 | ❌ 不重试 | 用户已走 |
| **400** | 参数错误、prompt 太长、tool schema 错 | ❌ 不重试 | 重试 100 次也是错 |
| **401 / 403** | API Key 失效 | ❌ 不重试 | 触发告警 + 切 Provider |
| **413** | Payload 过大 | ❌ 不重试 | service 层先做 token 计数硬拦 |
| **流式中途断** | 首字节后 EOF / idle timeout | ❌ 不重试 | 部分内容已返回给用户,语义不可重放 |

```go
// internal/llm/errors.go
type Error struct {
    Provider   string
    Status     int
    Code       string
    Msg        string
    Retryable  bool
    RetryAfter time.Duration   // 来自 429 的 Retry-After
}

func (e *Error) Error() string {
    return fmt.Sprintf("llm[%s] %d %s: %s", e.Provider, e.Status, e.Code, e.Msg)
}

func IsRetryable(err error) bool {
    var le *Error
    if errors.As(err, &le) { return le.Retryable }
    // 网络错误一律可重试
    return errors.Is(err, io.ErrUnexpectedEOF) ||
           errors.Is(err, syscall.ECONNRESET) ||
           isNetTimeout(err)
}
```

#### 重试策略:指数退避 + 抖动(Decorrelated Jitter)

```go
// internal/llm/retry.go
type RetryCfg struct {
    MaxAttempts int           // 同步 3 次 / 异步 6 次
    BaseDelay   time.Duration // 500ms
    MaxDelay    time.Duration // 同步 5s / 异步 60s
    Jitter      float64       // 0.5
}

type retryProvider struct {
    inner Provider
    cfg   RetryCfg
}

func (rp *retryProvider) Chat(ctx context.Context, req ChatReq) (ChatResp, error) {
    var lastErr error
    delay := rp.cfg.BaseDelay
    for attempt := 0; attempt < rp.cfg.MaxAttempts; attempt++ {
        resp, err := rp.inner.Chat(ctx, req)
        if err == nil { return resp, nil }
        if !IsRetryable(err) { return resp, err }      // 非可重试错误立即返回
        lastErr = err

        // 429 优先用服务端给的 Retry-After
        wait := delay
        var le *Error
        if errors.As(err, &le) && le.RetryAfter > 0 {
            wait = le.RetryAfter
        }
        wait = jitter(wait, rp.cfg.Jitter)   // Decorrelated jitter

        select {
        case <-time.After(wait):
        case <-ctx.Done():
            return ChatResp{}, ctx.Err()
        }
        if delay < rp.cfg.MaxDelay { delay *= 2 }
    }
    return ChatResp{}, fmt.Errorf("exhausted %d attempts: %w", rp.cfg.MaxAttempts, lastErr)
}
```

#### 流式特殊规则

- **重试只发生在"首字节之前"**:一旦 `ResponseHeader` 收到,不再重试。
- 实现方式:`Stream(ctx)` 拆成两阶段——`openStream(ctx)` 返回 `(io.ReadCloser, error)`,这个阶段可重试;后续的 `Recv()` 不可重试。

#### 重试预算(避免雪崩)

asynq 任务级别加**最大重试次数 + 死信队列**:

```go
asynq.NewTask("doc:embed", payload,
    asynq.MaxRetry(6),
    asynq.Timeout(10*time.Minute),
    asynq.Retention(24*time.Hour),
)
```

- 6 次后进死信(`asynq` 自带 archive),不进无限重试黑洞
- 业务侧可在 admin UI 看到死信、手动 retry

#### 反模式

- ❌ 无脑重试 `for i:=0; i<10; i++ { try() }` —— 把 429 撞成永久封禁
- ❌ 重试参数全局一份 —— Ollama 本地服务和 OpenAI 云的合理参数差一个数量级
- ❌ 在熔断已断开的情况下还在 client 层重试 —— 双重浪费;让 breaker 直接 short-circuit
- ❌ 重试时不重新计算 ctx 剩余时间 —— ctx 已经快过期了还在等 5s 退避

---

### 2.4 容错(Fault Tolerance)

#### 四件套

##### a) 熔断器(Circuit Breaker)—— `sony/gobreaker`

每个 `(provider, model)` 配一个独立 breaker。三态:

| 状态 | 行为 |
|---|---|
| **Closed**(正常) | 透传请求,统计失败率 |
| **Open**(断开) | 直接返回 `ErrBreakerOpen`,**不透传** |
| **Half-Open**(试探) | 放过 N 个请求,成功就 → Closed,失败就 → Open |

```go
// internal/llm/breaker.go
import "github.com/sony/gobreaker"

func newBreaker(name string) *gobreaker.CircuitBreaker {
    return gobreaker.NewCircuitBreaker(gobreaker.Settings{
        Name:        name,
        MaxRequests: 3,                  // half-open 时最多放 3 个试探
        Interval:    60 * time.Second,    // 统计窗口
        Timeout:     30 * time.Second,    // open → half-open 等待
        ReadyToTrip: func(c gobreaker.Counts) bool {
            return c.Requests >= 10 && float64(c.TotalFailures)/float64(c.Requests) >= 0.6
        },
        OnStateChange: func(name string, from, to gobreaker.State) {
            slog.Warn("breaker state change", "name", name, "from", from, "to", to)
        },
    })
}

type breakerProvider struct {
    inner Provider
    cb    *gobreaker.CircuitBreaker
}

func (b *breakerProvider) Chat(ctx context.Context, req ChatReq) (ChatResp, error) {
    out, err := b.cb.Execute(func() (any, error) {
        return b.inner.Chat(ctx, req)
    })
    if err != nil { return ChatResp{}, err }
    return out.(ChatResp), nil
}
```

> ⚠️ 4xx(除 429)**不应该计入失败统计**,否则用户连续传错参数会把 provider 给熔了。可在 inner 返回前过滤:`if !IsRetryable(err) { return resp, nil }` 让 breaker 看不到非重试错误。

##### b) Bulkhead(舱壁)—— 上面 §2.1 已实现

按 `(provider, capability)` 隔离;OpenAI Embedding 和 OpenAI Chat 也建议分开(embedding 通常并发更高),避免大流量批任务把交互式对话的 quota 吃光。

##### c) Fallback(回退)—— 业务层显式选择

LLM 调用失败的回退**不能在 llm 层默认开启**(回退到不同 model 会改变响应内容,违反语义),要在业务层(`agent` / `chat`)显式声明:

```go
// internal/agent/runner.go
func (r *Runner) callLLM(ctx context.Context, msgs []llm.Message) (llm.ChatResp, error) {
    primary  := r.cfg.PrimaryProvider     // 例:openai/gpt-4o
    fallback := r.cfg.FallbackProvider    // 例:claude/claude-3-5-sonnet

    resp, err := r.providers.Get(primary).Chat(ctx, msgs)
    if err == nil { return resp, nil }

    // 仅在熔断开 / 持续超时这种"上游硬故障"才回退;参数错误不回退
    if errors.Is(err, gobreaker.ErrOpenState) || errors.Is(err, context.DeadlineExceeded) {
        if fallback != "" {
            slog.WarnContext(ctx, "fallback to secondary", "primary", primary, "fallback", fallback)
            return r.providers.Get(fallback).Chat(ctx, msgs)
        }
    }
    return resp, err
}
```

> 回退是"配置驱动"而不是"自动"—— MVP 阶段甚至可以不做,先靠用户在 UI 切 model。

##### d) 优雅降级

| 场景 | 降级动作 |
|---|---|
| 所有 LLM provider 全挂 | API 直接返回 `503 Service Unavailable`,前端 toast "AI 服务暂不可用,稍后再试" |
| Embedding provider 挂 | 知识库索引任务停止入队;**已有索引仍可检索**(检索时如果 query embedding 失败,降级到 BM25 / 关键词 LIKE 查询) |
| 单条 chunk embed 失败 6 次 | 标 `chunk.status='embed_failed'`,文档整体仍标 ready(部分可检索胜过全停) |
| 流式中途断 | 已收到 chunks 拼起来作为最终 message 落库,`message.status='partial'`,前端展示"输出被中断" |

#### Hedging(可选,二期)

- 对**短超时 + 高 P99**的请求,可以在等待 X 秒(P95 时长)后并发起第二个请求,先返回的胜出
- MVP 不做:实现复杂、Token 成本翻倍、对幂等性敏感。等真有线上 P99 痛点再做

---

## 三、整合到 Hify 架构

### 3.1 落地位置

```
internal/llm/
├── provider.go         # Provider interface
├── types.go            # Message / Tool / ChatReq / ChatResp / StreamChunk
├── errors.go           # Error 结构 + IsRetryable
├── httpclient.go       # 通用 http.Client 工厂(连接 / 首字节超时)
├── idletimeout.go      # 流式 idle reader
├── retry.go            # retryProvider 装饰器
├── breaker.go          # breakerProvider 装饰器(sony/gobreaker)
├── bulkhead.go         # bulkheadProvider 装饰器
├── timeout.go          # timeoutProvider 装饰器(包 ctx)
├── metrics.go          # metricsProvider 装饰器
├── decorate.go         # ⭐ 入口:WrapWithReliability(p, cfg) 按固定顺序叠加
├── openai.go           # 通义/智谱/DeepSeek/Kimi/Ollama/vLLM 共用
├── anthropic.go
└── gemini.go
```

```go
// internal/llm/decorate.go —— 装饰器叠加入口
func WrapWithReliability(p Provider, cfg ReliabilityCfg) Provider {
    p = newRetryProvider(p, cfg.Retry)             // 内层
    p = newBulkheadProvider(p, cfg.Concurrency)
    p = newBreakerProvider(p, cfg.Breaker)
    p = newTimeoutProvider(p, cfg.Timeout)
    p = newMetricsProvider(p)                      // 最外层:埋点
    return p
}
```

### 3.2 `provider` 域的职责

`provider.Service.Get(ctx, name) (llm.Provider, error)` 返回的不是裸客户端,而是**已经包装好可靠性中间件的 Provider**:

```go
// internal/provider/service.go
func (s *Service) Get(ctx context.Context, name string) (llm.Provider, error) {
    cfg, err := s.repo.GetByName(ctx, name)
    if err != nil { return nil, err }

    raw := llm.NewOpenAICompatible(cfg.BaseURL, cfg.APIKey, llm.NewLLMHTTPClient(cfg))
    // ⭐ 关键:每个 provider 实例的可靠性参数从 DB 配置读
    return llm.WrapWithReliability(raw, cfg.Reliability), nil
}
```

provider 实例**缓存在 service 内存里**(`map[string]llm.Provider` + RWMutex),配置变更时 invalidate;**不要每次请求都重建**,否则 breaker 状态会丢失。

### 3.3 默认参数(写在 `model_providers.config` JSONB 里,UI 可调)

```json
{
  "timeout": {
    "sync_total": "60s",
    "async_total": "10m",
    "stream_idle": "30s",
    "connect": "5s",
    "first_byte": "30s"
  },
  "retry": {
    "max_attempts_sync": 3,
    "max_attempts_async": 6,
    "base_delay": "500ms",
    "max_delay_sync": "5s",
    "max_delay_async": "60s"
  },
  "concurrency": 20,
  "breaker": {
    "min_requests": 10,
    "failure_ratio": 0.6,
    "open_timeout": "30s"
  }
}
```

不同 provider 默认参数可以差异化:
- **Ollama**(本地):超时短一些(连接 1s / 整体 30s),并发可以加大(无限速)
- **OpenAI 海外**:重试给宽一些(海外抖动多)
- **国产 OpenAI 兼容**(通义/智谱/DeepSeek):默认即可

---

## 四、可观测性(必须配套)

可靠性方案不可观测 = 黑盒赌博。最少这 5 个指标(`internal/llm/metrics.go`,先 slog 结构化日志,后期接 Prometheus):

| 指标 | 维度 | 用途 |
|---|---|---|
| `llm_request_total{provider,model,status}` | status: ok / err / retry / breaker_open / bulkhead_full | 故障率告警 |
| `llm_latency_seconds{provider,model,phase}` | phase: connect / first_byte / total | 慢调用归因 |
| `llm_retry_count{provider,model}` | provider/model | 重试爆量 = 上游或参数有问题 |
| `llm_breaker_state{provider,model}` | gauge: 0=closed / 1=half / 2=open | 断路状态可视化 |
| `llm_bulkhead_inflight{provider,model}` | gauge | 是否打满闸门 |

**告警最低门槛(单人项目能接受的)**:
- 任一 provider 5 分钟错误率 > 30% → 通知
- 任一 breaker 进入 open → 通知
- asynq 死信队列 > 100 → 通知

---

## 五、与 Hify 红线的对齐

| 红线 / 约束 | 本方案如何遵守 |
|---|---|
| **零新中间件**(CLAUDE.md §7.1) | 全部用 stdlib + sony/gobreaker + go-resty(已选)+ asynq(已选)+ errgroup,不引入 hystrix-go / resilience4go 这种重型框架 |
| **代码量可控**(单人维护) | 全部装饰器加起来 ~500 行,单人能完整理解 |
| **架构边界**(architecture.md §8) | 可靠性逻辑全在 `internal/llm/`(跨域共享非业务包),业务域(`chat`/`agent`/`workflow`)对它无感,只看到一个稳定的 `llm.Provider` 接口 |
| **未来可扩展** | 加 Hedging、加 Token bucket 限流、加 Cache(同 prompt 缓存),都是新增装饰器,不动既有代码 |

---

## 六、决策与权衡(声明做不到的事)

| 项 | 选择 | 理由 |
|---|---|---|
| 不做 Hedging | 二期再说 | Token 成本翻倍 + 实现复杂 |
| 不做请求级缓存 | 二期 | LLM 输出有时间敏感性,简单 cache 命中率低 |
| 不做客户端侧限流(token bucket) | 暂不需要 | 50 人体量配 OpenAI tier 1 完全够用,Bulkhead 已能避免被服务端封 |
| 不做多 Key 轮询(Key 池) | CLAUDE.md §2.3 已砍 | 50 人量级用不到 |
| 不做请求录制 / 回放 | 二期 | 测试用 mock 接口足够,真实回放等出现"线上诡异 bug 复现"时再做 |

---

## 七、落地里程碑

| 阶段 | 内容 |
|---|---|
| **阶段 0(第 1 周)** | `Provider` 接口 + OpenAI 兼容裸客户端 + `httpclient.go`(三层 timeout)+ ctx 超时 |
| **阶段 0(第 2 周)** | `retry.go` + `errors.go`(分类) —— 跑通"网络抖动自动恢复" |
| **MVP 第 1 月** | `breaker.go` + `bulkhead.go` + `decorate.go` + `metrics.go`(slog) + asynq 死信队列 |
| **MVP 第 2 月** | Anthropic / Gemini 适配 + 流式 idle timeout + fallback provider 选项(UI 可配) |
| **二期** | Prometheus 接入 + Hedging + 同 prompt cache(可选) |

---

## 八、Code Review 强制清单(LLM 调用专项)

凡涉及 LLM 调用的 PR,Review 时必须打勾:

- [ ] 所有 `llm.Provider` 的获取走 `provider.Service.Get(ctx, name)`,**禁止**业务域直接 `llm.NewOpenAICompatible(...)`(绕过可靠性装饰器)
- [ ] 同步调用注入 `context.WithTimeout(ctx, 60s)`;异步调用注入 `10m`
- [ ] 流式 goroutine `defer close(ch)`、`defer recover`、监听 `ctx.Done()`
- [ ] 错误判断用 `errors.As(&Error{})` / `errors.Is(...)`,**禁止**字符串匹配
- [ ] 不在事务内调用 LLM(参考 code-organization.md §7)
- [ ] 不在 4xx(除 429)上重试
- [ ] 流式响应的"首字节后"不重试
- [ ] 新引入的 fan-out 用 `errgroup.WithContext` + `SetLimit(N)`,N 不超过 provider 的 `concurrency`
- [ ] Bulkhead / Breaker / Retry 配置走 DB 配置,**禁止**硬编码

---

## 变更记录

- **2026-06-16(首版)**:确立装饰器五层叠加顺序、三层超时模型、错误分类决策表、四件套容错策略、与 Hify 红线的对齐、落地里程碑、Code Review 专项清单。
