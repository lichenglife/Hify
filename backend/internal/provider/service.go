package provider

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"gorm.io/gorm"

	"github.com/lichenglife/Hify/backend/internal/llm"
)

// KeyEncryptor 把明文 API Key 加密为可落库密文 + 生成 hint。
// 由调用方(provider 域)声明,被调用方(platform/crypto,P0-PROVIDER-001a)实现。
// 在 001a 落地前注入 NoopKeyEncryptor,Create/Update 返回 ErrEncryptionUnavailable,
// 绝不把明文写进 api_key_ciphertext 字段。
type KeyEncryptor interface {
	// Encrypt 返回 (ciphertext_base64, hint)。
	Encrypt(plaintext string) (ciphertext, hint string, err error)
	// Decrypt 还原明文,供 Service.Get 解密落库密文构造 raw provider。
	Decrypt(ciphertext string) (plaintext string, err error)
}

// ReferenceChecker 判断 provider/model 是否仍被 apps/datasets 引用。
// provider 域不读 apps/datasets 表(归属 chat/rag),通过此接口反向询问。
// chat/rag 域建成后实现并注入;当前注入 NoopReferenceChecker(恒 false)。
type ReferenceChecker interface {
	ProviderInUse(ctx context.Context, providerID int64) (bool, error)
	ModelInUse(ctx context.Context, modelID int64) (bool, error)
}

// Service 是 provider 域唯一对外 export 的核心 struct。
type Service struct {
	repo    *repo
	crypto  KeyEncryptor
	refs    ReferenceChecker
	logger  *slog.Logger

	// 缓存已包装可靠性装饰器的 Provider 实例,避免每次调用重建(breaker/bulkhead
	// 状态会丢失)。key = provider.name。Update/Delete 时 invalidate。
	cache   map[string]llm.Provider
	cacheMu sync.RWMutex
}

// NewService 装配域 service。db 必填;crypto/refs 缺省时用 Noop 实现。
// 真实 crypto(P0-PROVIDER-001a)与 refs(chat/rag)就绪后由 app.go 注入覆盖。
func NewService(db *gorm.DB, opts ...Option) *Service {
	s := &Service{repo: newRepo(db), cache: make(map[string]llm.Provider)}
	for _, o := range opts {
		o(s)
	}
	if s.crypto == nil {
		s.crypto = NoopKeyEncryptor{}
	}
	if s.refs == nil {
		s.refs = NoopReferenceChecker{}
	}
	if s.logger == nil {
		s.logger = slog.Default()
	}
	return s
}

// Option 是 NewService 的可选项,避免构造函数参数爆炸。
type Option func(*Service)

// WithKeyEncryptor 注入真实加密器(P0-PROVIDER-001a)。
func WithKeyEncryptor(e KeyEncryptor) Option {
	return func(s *Service) { s.crypto = e }
}

// WithReferenceChecker 注入引用检查器(chat/rag)。
func WithReferenceChecker(r ReferenceChecker) Option {
	return func(s *Service) { s.refs = r }
}

// WithLogger 注入结构化日志器(用于装饰器栈 metrics 与状态变更)。
func WithLogger(l *slog.Logger) Option {
	return func(s *Service) { s.logger = l }
}

// ── Service.Get:业务域获取 LLM 能力的唯一入口 ───────────────────
//
// 职责(.claude/llm-reliability.md §3.2):
//  1. 从 DB 读 provider(按 name);
//  2. 解密 api_key_ciphertext 拿明文 key;
//  3. 按 type 构造 *裸* raw provider(llm.NewOpenAICompatible ...);
//  4. 套 llm.WrapWithReliability(读 config JSONB,缺失回退 DefaultReliabilityCfg);
//  5. 缓存实例(map[name]Provider + RWMutex),breaker/bulkhead 状态跨调用保持。
//
// 业务域(chat/rag/agent/workflow)禁止直接 llm.NewOpenAICompatible,必须经此方法。

// Get 返回已包装可靠性装饰器的 Provider。实例被缓存,直到 Update/Delete invalidate。
func (s *Service) Get(ctx context.Context, name string) (llm.Provider, error) {
	// 快路径:缓存命中直接返回(同一实例 → breaker 状态保持)。
	s.cacheMu.RLock()
	if p, ok := s.cache[name]; ok {
		s.cacheMu.RUnlock()
		return p, nil
	}
	s.cacheMu.RUnlock()

	// 慢路径:读 DB → 解密 → 构造 → 包装 → 入缓存。
	p, err := s.repo.GetProviderByName(ctx, name)
	if err != nil {
		return nil, err
	}
	if !p.Enabled {
		return nil, ErrProviderDisabled
	}
	apiKey, err := s.crypto.Decrypt(p.APIKeyCiphertext)
	if err != nil {
		return nil, fmt.Errorf("decrypt api key for provider %q: %w", name, err)
	}
	raw, err := s.buildRawProvider(p, apiKey)
	if err != nil {
		return nil, err
	}
	wrapped := llm.WrapWithReliability(raw, s.buildReliabilityCfg(p))

	s.cacheMu.Lock()
	// double-check:并发场景下可能已有别人先入缓存,沿用之(实例唯一性)。
	if existing, ok := s.cache[name]; ok {
		s.cacheMu.Unlock()
		return existing, nil
	}
	s.cache[name] = wrapped
	s.cacheMu.Unlock()
	return wrapped, nil
}

// SetReferenceChecker 运行时注入引用检查器(chat/rag)。
// 用于解装配循环:chat.Service 构造需要 provider.Service(作 ProviderModelResolver),
// 而 provider.Service 构造时 chat 尚未建,故先 Noop,chat 建好后回填。
func (s *Service) SetReferenceChecker(r ReferenceChecker) { s.refs = r }

// ResolveByModelID 按 provider_model_id 解析出「已包装装饰器的 llm.Provider + model name」。
// 由 chat 域的 ProviderModelResolver 接口消费(app.go 注入 provider.Service)。
//
// 边界:把 provider 内部 sentinel(ErrModelNotFound/ErrProviderDisabled)翻译为
// llm 共享 sentinel(llm.ErrResolveModelNotFound 等),调用方(chat/rag)不 import
// provider 即可 errors.Is 判别,遵守架构矩阵 chat→provider ⚠️ 经接口。
func (s *Service) ResolveByModelID(ctx context.Context, modelID int64) (llm.Provider, string, error) {
	m, err := s.repo.GetModelByID(ctx, modelID)
	if err != nil {
		// repo.translateDBError 把 not found 统一映射为 ErrProviderNotFound。
		if errors.Is(err, ErrModelNotFound) || errors.Is(err, ErrProviderNotFound) {
			return nil, "", llm.ErrResolveModelNotFound
		}
		return nil, "", err
	}
	if !m.Enabled {
		return nil, "", llm.ErrResolveModelDisabled
	}
	p, err := s.repo.GetProviderByID(ctx, m.ProviderID)
	if err != nil {
		if errors.Is(err, ErrProviderNotFound) {
			return nil, "", llm.ErrResolveProviderDisabled
		}
		return nil, "", err
	}
	prov, err := s.Get(ctx, p.Name)
	if err != nil {
		if errors.Is(err, ErrProviderDisabled) || errors.Is(err, ErrProviderNotFound) {
			return nil, "", llm.ErrResolveProviderDisabled
		}
		return nil, "", err
	}
	return prov, m.ModelName, nil
}

// ResolveEmbeddingModel 按 model_id 解析 embedding 模型:校验 capability=embedding + enabled,
// 返回「已装饰 llm.Provider + model name + dim」。由 rag 域的 EmbeddingModelResolver 接口消费
// (app.go 注入 provider.Service)。与 ResolveByModelID 的区别:多校验 embedding 能力 + 返回 dim。
func (s *Service) ResolveEmbeddingModel(ctx context.Context, modelID int64) (llm.Provider, string, int, error) {
	m, err := s.repo.GetModelByID(ctx, modelID)
	if err != nil {
		if errors.Is(err, ErrModelNotFound) || errors.Is(err, ErrProviderNotFound) {
			return nil, "", 0, llm.ErrResolveModelNotFound
		}
		return nil, "", 0, err
	}
	if m.Capability != CapabilityEmbedding {
		return nil, "", 0, llm.ErrResolveModelNotEmbedding
	}
	if !m.Enabled {
		return nil, "", 0, llm.ErrResolveModelDisabled
	}
	if m.EmbeddingDim == nil || *m.EmbeddingDim <= 0 {
		return nil, "", 0, llm.ErrResolveModelNotEmbedding
	}
	p, err := s.repo.GetProviderByID(ctx, m.ProviderID)
	if err != nil {
		if errors.Is(err, ErrProviderNotFound) {
			return nil, "", 0, llm.ErrResolveProviderDisabled
		}
		return nil, "", 0, err
	}
	prov, err := s.Get(ctx, p.Name)
	if err != nil {
		if errors.Is(err, ErrProviderDisabled) || errors.Is(err, ErrProviderNotFound) {
			return nil, "", 0, llm.ErrResolveProviderDisabled
		}
		return nil, "", 0, err
	}
	return prov, m.ModelName, *m.EmbeddingDim, nil
}

// ModelName 按 model_id 取 model_name(轻量,不建 llm.Provider client)。
// 供 rag 域构建 DatasetResp 展示用(经 EmbeddingModelResolver 接口,app.go 注入)。
func (s *Service) ModelName(ctx context.Context, modelID int64) (string, error) {
	m, err := s.repo.GetModelByID(ctx, modelID)
	if err != nil {
		if errors.Is(err, ErrModelNotFound) || errors.Is(err, ErrProviderNotFound) {
			return "", llm.ErrResolveModelNotFound
		}
		return "", err
	}
	return m.ModelName, nil
}

// buildRawProvider 按 provider.Type 构造裸客户端。
// 当前实现 openai_compat;anthropic/gemini 适配器在 MVP 第 2 月,届时在此分支扩展。
func (s *Service) buildRawProvider(p *Provider, apiKey string) (llm.Provider, error) {
	httpClient := llm.NewLLMHTTPClient(llm.DefaultHTTPClientCfg())
	switch p.Type {
	case ProviderTypeOpenAICompat:
		return llm.NewOpenAICompatible(llm.OpenAICompatibleCfg{
			BaseURL:    p.BaseURL,
			APIKey:     apiKey,
			HTTPClient: httpClient,
		}), nil
	default:
		// anthropic / gemini 适配器尚未实现(P0-LLM 里程碑第 2 月)。
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedProviderType, p.Type)
	}
}

// buildReliabilityCfg 把 model_providers.config JSONB 映射为 llm.ReliabilityCfg,
// 缺失项由 llm.DefaultReliabilityCfg 兜底。
func (s *Service) buildReliabilityCfg(p *Provider) llm.ReliabilityCfg {
	cfg := llm.DefaultReliabilityCfg(p.Name, s.logger)
	// config JSONB 里可覆盖 timeout / retry / breaker / concurrency。
	// 阶段 0 只解析已定义字段;未知字段忽略;非法值回退默认。
	if t, ok := p.Config["timeout"].(map[string]any); ok {
		if v, ok := t["sync_total_ms"].(float64); ok && v > 0 {
			cfg.Timeout.Sync = time.Duration(v) * time.Millisecond
		}
		if v, ok := t["async_total_ms"].(float64); ok && v > 0 {
			cfg.Timeout.Async = time.Duration(v) * time.Millisecond
		}
	}
	if r, ok := p.Config["retry"].(map[string]any); ok {
		if v, ok := r["max_attempts"].(float64); ok && v > 0 {
			cfg.Retry.MaxAttempts = int(v)
		}
		if v, ok := r["base_delay_ms"].(float64); ok && v > 0 {
			cfg.Retry.BaseDelay = time.Duration(v) * time.Millisecond
		}
		if v, ok := r["max_delay_ms"].(float64); ok && v > 0 {
			cfg.Retry.MaxDelay = time.Duration(v) * time.Millisecond
		}
	}
	if v, ok := p.Config["concurrency"].(float64); ok && v > 0 {
		cfg.Bulkhead.Concurrency = int(v)
	}
	if b, ok := p.Config["breaker"].(map[string]any); ok {
		if v, ok := b["min_requests"].(float64); ok && v > 0 {
			cfg.Breaker.MinRequests = uint32(v)
		}
		if v, ok := b["failure_ratio"].(float64); ok && v > 0 {
			cfg.Breaker.FailureRatio = v
		}
		if v, ok := b["open_timeout"].(string); ok && v != "" {
			if d, err := time.ParseDuration(v); err == nil {
				cfg.Breaker.OpenTimeout = d
			}
		}
		if v, ok := b["half_open_max"].(float64); ok && v > 0 {
			cfg.Breaker.HalfOpenMaxReqs = uint32(v)
		}
		if v, ok := b["interval"].(string); ok && v != "" {
			if d, err := time.ParseDuration(v); err == nil {
				cfg.Breaker.Interval = d
			}
		}
	}
	return cfg
}

// invalidateCache 删除指定 name 的缓存条目。Update/Delete 时调用。
func (s *Service) invalidateCache(name string) {
	s.cacheMu.Lock()
	delete(s.cache, name)
	s.cacheMu.Unlock()
}

// ── 连通性测试 (P0-PROVIDER-004,契约 §5.7) ───────────────────────

// TestResult 是 TestProvider 的返回。handler 据此组装 §5.7 响应:
// OK=true 时只回 {ok, latency_ms};OK=false 时回 {ok:false, error:{code,message}}。
type TestResult struct {
	OK         bool
	LatencyMS  int64
	ErrorCode  string // OK=false 时填
	ErrorMessage string // OK=false 时填
}

// TestProvider 走 Service.Get 拿装饰器栈 → 适配器 Ping(ctx)。
// ping 阈值默认 10s(契约 §5.7);provider 不存在/disabled 返回 sentinel error,
// handler 映射为 404/403;其余上游故障分类填入 TestResult.ErrorCode。
func (s *Service) TestProvider(ctx context.Context, id int64) (TestResult, error) {
	p, err := s.repo.GetProviderByID(ctx, id)
	if err != nil {
		return TestResult{}, err
	}
	if !p.Enabled {
		return TestResult{}, ErrProviderDisabled
	}
	provider, err := s.Get(ctx, p.Name)
	if err != nil {
		return TestResult{}, err
	}

	// 用独立 ctx 注入 ping 阈值,不继承调用方可能更短的 deadline。
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	start := time.Now()
	pingErr := provider.Ping(pingCtx)
	latency := time.Since(start).Milliseconds()

	if pingErr == nil {
		return TestResult{OK: true, LatencyMS: latency}, nil
	}
	return TestResult{OK: false, LatencyMS: latency, ErrorCode: classifyPingError(pingErr), ErrorMessage: pingErr.Error()}, nil
}

// classifyPingError 把 llm.Error / 网络错误 映射为 §5.7 错误码。
//
//	401/403          → provider_unauthorized
//	超时(ctx deadline)→ llm_timeout
//	5xx / 网络        → provider_unavailable
//	其它              → provider_unavailable (保守归类)
func classifyPingError(err error) string {
	// 超时优先:适配器把 ctx deadline 包成 llm.Error(Status=0),但底层 cause
	// 仍是 DeadlineExceeded,先判这一类。
	if errors.Is(err, context.DeadlineExceeded) {
		return "llm_timeout"
	}
	var le *llm.Error
	if errors.As(err, &le) {
		switch le.Status {
		case 401, 403:
			return "provider_unauthorized"
		}
		if le.Status >= 500 && le.Status <= 599 {
			return "provider_unavailable"
		}
		// llm.Error 但 Status=0(网络层) → unavailable
		if le.Status == 0 {
			return "provider_unavailable"
		}
	}
	return "provider_unavailable"
}

// ── 供应商 CRUD ──────────────────────────────────────────────────

// CreateProvider 创建供应商账号。明文 api_key 经加密器落库,响应不含明文。
func (s *Service) CreateProvider(ctx context.Context, ownerID int64, req CreateProviderReq) (*Provider, error) {
	if err := validateProviderType(req.Type); err != nil {
		return nil, err
	}
	ciphertext, hint, err := s.crypto.Encrypt(req.APIKey)
	if err != nil {
		return nil, fmt.Errorf("encrypt api key: %w", err)
	}
	p := &Provider{
		Name:             req.Name,
		Type:             req.Type,
		BaseURL:          req.BaseURL,
		APIKeyCiphertext: ciphertext,
		APIKeyHint:       hint,
		Enabled:          true,
		OwnerID:          ownerID,
	}
	if req.Enabled != nil {
		p.Enabled = *req.Enabled
	}
	if err := s.repo.CreateProvider(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

// ListProviders 列出供应商(带 model 计数)。阶段 0 不分页游标,固定上限。
func (s *Service) ListProviders(ctx context.Context) ([]Provider, []int64, error) {
	ps, err := s.repo.ListProviders(ctx, 50)
	if err != nil {
		return nil, nil, fmt.Errorf("list providers: %w", err)
	}
	counts := make([]int64, len(ps))
	for i := range ps {
		n, err := s.repo.CountModelsByProvider(ctx, ps[i].ID)
		if err != nil {
			return nil, nil, fmt.Errorf("count models for provider %d: %w", ps[i].ID, err)
		}
		counts[i] = n
	}
	return ps, counts, nil
}

// GetProviderDetail 取供应商 + 其下全部 models。
func (s *Service) GetProviderDetail(ctx context.Context, id int64) (*Provider, []ProviderModel, error) {
	p, err := s.repo.GetProviderByID(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	ms, err := s.repo.ListModelsByProvider(ctx, id)
	if err != nil {
		return nil, nil, fmt.Errorf("list models: %w", err)
	}
	return p, ms, nil
}

// UpdateProvider 更新供应商。api_key 不传则保持原密文;传则重新加密。
func (s *Service) UpdateProvider(ctx context.Context, id int64, req UpdateProviderReq) (*Provider, error) {
	p, err := s.repo.GetProviderByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.BaseURL != nil {
		p.BaseURL = *req.BaseURL
	}
	if req.Enabled != nil {
		p.Enabled = *req.Enabled
	}
	if req.APIKey != nil {
		ciphertext, hint, err := s.crypto.Encrypt(*req.APIKey)
		if err != nil {
			return nil, fmt.Errorf("encrypt api key: %w", err)
		}
		p.APIKeyCiphertext = ciphertext
		p.APIKeyHint = hint
	}
	if err := s.repo.UpdateProvider(ctx, p); err != nil {
		return nil, err
	}
	// base_url / api_key / enabled 任一变更都可能影响 raw provider 或可用性,
	// 失效缓存让下次 Get 重建。
	s.invalidateCache(p.Name)
	return p, nil
}

// DeleteProvider 软删除供应商。仍被 apps/datasets 引用时拒绝(409)。
func (s *Service) DeleteProvider(ctx context.Context, id int64) error {
	p, err := s.repo.GetProviderByID(ctx, id)
	if err != nil {
		return err
	}
	inUse, err := s.refs.ProviderInUse(ctx, id)
	if err != nil {
		return fmt.Errorf("check provider in use: %w", err)
	}
	if inUse {
		return ErrProviderInUse
	}
	if err := s.repo.SoftDeleteProvider(ctx, id); err != nil {
		return err
	}
	s.invalidateCache(p.Name)
	return nil
}

// ── model CRUD ───────────────────────────────────────────────────

// CreateModel 在供应商下新增 model。is_default=true 时同事务清零同 capability 旧默认。
func (s *Service) CreateModel(ctx context.Context, providerID int64, req CreateModelReq) (*ProviderModel, error) {
	if err := validateCapability(req.Capability); err != nil {
		return nil, err
	}
	if req.Capability == CapabilityEmbedding && (req.EmbeddingDim == nil || *req.EmbeddingDim <= 0) {
		return nil, ErrEmbeddingDimRequired
	}
	if _, err := s.repo.GetProviderByID(ctx, providerID); err != nil {
		return nil, err
	}
	m := &ProviderModel{
		ProviderID:    providerID,
		ModelName:     req.ModelName,
		Capability:    req.Capability,
		EmbeddingDim:  req.EmbeddingDim,
		ContextWindow: req.ContextWindow,
		Enabled:       true,
	}
	if req.Enabled != nil {
		m.Enabled = *req.Enabled
	}
	if req.IsDefault != nil {
		m.IsDefault = *req.IsDefault
	}

	// 切换默认需跨行改写,用事务保证「至多一个默认」不变量。
	err := s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txRepo := s.repo.WithTx(tx)
		if m.IsDefault {
			if err := txRepo.ClearDefaultInCapability(ctx, providerID, req.Capability, 0); err != nil {
				return err
			}
		}
		return txRepo.CreateModel(ctx, m)
	})
	if err != nil {
		return nil, err
	}
	return m, nil
}

// ListModels 列出供应商下全部 models。
func (s *Service) ListModels(ctx context.Context, providerID int64) ([]ProviderModel, error) {
	if _, err := s.repo.GetProviderByID(ctx, providerID); err != nil {
		return nil, err
	}
	return s.repo.ListModelsByProvider(ctx, providerID)
}

// UpdateModel 更新 model。model_name/capability/embedding_dim 不可变(契约 §5.10)。
func (s *Service) UpdateModel(ctx context.Context, providerID, modelID int64, req UpdateModelReq) (*ProviderModel, error) {
	m, err := s.repo.GetModelByID(ctx, modelID)
	if err != nil {
		return nil, err
	}
	if m.ProviderID != providerID {
		return nil, ErrModelNotFound
	}
	if req.Enabled != nil {
		m.Enabled = *req.Enabled
	}
	if req.ContextWindow != nil {
		m.ContextWindow = req.ContextWindow
	}

	err = s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txRepo := s.repo.WithTx(tx)
		// 切换默认:先清同 capability 旧默认(排除自己),再置自己为默认。
		if req.IsDefault != nil {
			m.IsDefault = *req.IsDefault
			if m.IsDefault {
				if err := txRepo.ClearDefaultInCapability(ctx, providerID, m.Capability, m.ID); err != nil {
					return err
				}
			}
		}
		return txRepo.UpdateModel(ctx, m)
	})
	if err != nil {
		return nil, err
	}
	return m, nil
}

// DeleteModel 删除 model。仍被 apps/datasets 引用时拒绝(409)。
func (s *Service) DeleteModel(ctx context.Context, providerID, modelID int64) error {
	m, err := s.repo.GetModelByID(ctx, modelID)
	if err != nil {
		return err
	}
	if m.ProviderID != providerID {
		return ErrModelNotFound
	}
	inUse, err := s.refs.ModelInUse(ctx, modelID)
	if err != nil {
		return fmt.Errorf("check model in use: %w", err)
	}
	if inUse {
		return ErrModelInUse
	}
	return s.repo.DeleteModel(ctx, modelID)
}

// ── 校验 ─────────────────────────────────────────────────────────

func validateProviderType(t ProviderType) error {
	switch t {
	case ProviderTypeOpenAICompat, ProviderTypeAnthropic, ProviderTypeGemini:
		return nil
	default:
		return fmt.Errorf("%w: %s", ErrInvalidProviderType, t)
	}
}

func validateCapability(c Capability) error {
	switch c {
	case CapabilityLLM, CapabilityEmbedding:
		return nil
	default:
		return fmt.Errorf("%w: %s", ErrInvalidCapability, c)
	}
}

// ── Noop 默认实现(001a/chat-rag 就绪前兜底) ─────────────────────

// NoopKeyEncryptor 不加密,直接返回错误。保证不会把明文落进 ciphertext 字段。
type NoopKeyEncryptor struct{}

func (NoopKeyEncryptor) Encrypt(string) (string, string, error) {
	return "", "", ErrEncryptionUnavailable
}
func (NoopKeyEncryptor) Decrypt(string) (string, error) {
	return "", ErrEncryptionUnavailable
}

// NoopReferenceChecker 恒返回 false:apps/datasets 表尚未建立,无引用。
type NoopReferenceChecker struct{}

func (NoopReferenceChecker) ProviderInUse(context.Context, int64) (bool, error) { return false, nil }
func (NoopReferenceChecker) ModelInUse(context.Context, int64) (bool, error)    { return false, nil }

// 编译期断言:Noop 实现接口。
var (
	_ KeyEncryptor      = NoopKeyEncryptor{}
	_ ReferenceChecker  = NoopReferenceChecker{}
	_ error             = ErrEncryptionUnavailable
)

// errors 仅用于可能的 errors.Is 链式断言占位(当前未直接调用,保留以备扩展)。
var _ = errors.Is
