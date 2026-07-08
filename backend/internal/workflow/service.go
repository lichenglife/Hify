package workflow

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/lichenglife/Hify/backend/internal/llm"
	"github.com/lichenglife/Hify/backend/internal/rag"
)

// ProviderResolver 把 LLM 节点的 model_id 解析为「已装饰 llm.Provider + model name」。
// workflow 声明,provider.Service 实现,app.go 注入(同 chat)。
type ProviderResolver interface {
	ResolveByModelID(ctx context.Context, modelID int64) (llm.Provider, string, error)
}

// Retriever 是知识检索节点的能力(workflow 声明,rag 实现,app.go 注入)。
// 与 chat.Retriever 同签名,复用 rag.Chunk 类型(§9 类型契约)。
type Retriever interface {
	Retrieve(ctx context.Context, datasetIDs []int64, query string, k int) ([]rag.Chunk, error)
}

// Service 是 workflow 域核心编排:CRUD + 版本管理(WF-001)。
// 引擎执行(WF-002)在 WF-001 完成后接入。
type Service struct {
	repo      *repo
	resolver  ProviderResolver
	retriever Retriever
	engine    *Engine
	logger    *slog.Logger
}

// Option 是 NewService 的可选项。
type Option func(*Service)

// WithLogger 注入结构化日志器。
func WithLogger(l *slog.Logger) Option { return func(s *Service) { s.logger = l } }

// WithResolver 注入 ProviderResolver(app.go 传 provider.Service)。
func WithResolver(r ProviderResolver) Option { return func(s *Service) { s.resolver = r } }

// NewService 装配 workflow 域 service。db 必填;resolver 由 app.go 注入。
func NewService(db *gorm.DB, opts ...Option) *Service {
	s := &Service{repo: newRepo(db)}
	for _, o := range opts {
		o(s)
	}
	if s.logger == nil {
		s.logger = slog.Default()
	}
	s.engine = NewEngine(s.repo, s.resolver, s.retriever, s.logger)
	return s
}

// SetRetriever 运行时注入 Retriever(解装配循环:ragSvc 在 workflowSvc 后建)。
func (s *Service) SetRetriever(r Retriever) {
	s.retriever = r
	s.engine.SetRetriever(r)
}

// ── CRUD ─────────────────────────────────────────────────────────

// CreateWorkflow 新建工作流。同时建初始 draft 版本(v1,空 DSL 或传入 DSL)。
func (s *Service) CreateWorkflow(ctx context.Context, ownerID int64, req CreateWorkflowReq) (*Workflow, error) {
	w := &Workflow{
		AppID:       req.AppID,
		Name:        req.Name,
		Description: req.Description,
		OwnerID:     ownerID,
	}
	if err := s.repo.CreateWorkflow(ctx, w); err != nil {
		return nil, err
	}
	// 建 v1 draft 版本。
	dsl := req.DSL
	if dsl == nil {
		dsl = &DSL{}
	}
	v := &WorkflowVersion{
		WorkflowID: w.ID,
		Status:     VersionDraft,
		DSL:        dslToMap(*dsl),
		CreatedBy:  ownerID,
	}
	if err := s.repo.CreateVersion(ctx, v); err != nil {
		return nil, err
	}
	return s.repo.GetWorkflowByID(ctx, w.ID)
}

func (s *Service) GetWorkflow(ctx context.Context, id, userID int64, isAdmin bool) (WorkflowDetailResp, error) {
	w, err := s.repo.GetWorkflowByID(ctx, id)
	if err != nil {
		return WorkflowDetailResp{}, err
	}
	if !isAdmin && w.OwnerID != userID {
		return WorkflowDetailResp{}, ErrForbidden
	}
	resp := WorkflowDetailResp{WorkflowResp: toWorkflowResp(w)}
	// 含 active 版本 DSL(无 active 则空)。
	if w.ActiveVersion != nil {
		if v, err := s.repo.GetVersion(ctx, id, *w.ActiveVersion); err == nil {
			resp.DSL = toDSL(v.DSL)
		}
	} else if w.LatestVersion > 0 {
		// 无 active,返回最新 draft DSL 供编辑。
		if v, err := s.repo.GetVersion(ctx, id, w.LatestVersion); err == nil {
			resp.DSL = toDSL(v.DSL)
		}
	}
	return resp, nil
}

func (s *Service) ListWorkflows(ctx context.Context, userID int64, isAdmin bool) ([]WorkflowResp, error) {
	ws, err := s.repo.ListWorkflows(ctx, userID, isAdmin)
	if err != nil {
		return nil, err
	}
	out := make([]WorkflowResp, 0, len(ws))
	for i := range ws {
		out = append(out, toWorkflowResp(&ws[i]))
	}
	return out, nil
}

func (s *Service) UpdateWorkflow(ctx context.Context, id, userID int64, isAdmin bool, req UpdateWorkflowReq) (*Workflow, error) {
	w, err := s.repo.GetWorkflowByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !isAdmin && w.OwnerID != userID {
		return nil, ErrForbidden
	}
	fields := map[string]any{}
	if req.Name != nil {
		fields["name"] = *req.Name
	}
	if req.Description != nil {
		fields["description"] = *req.Description
	}
	if len(fields) == 0 {
		return w, nil
	}
	if err := s.repo.UpdateWorkflow(ctx, id, fields); err != nil {
		return nil, err
	}
	return s.repo.GetWorkflowByID(ctx, id)
}

func (s *Service) DeleteWorkflow(ctx context.Context, id, userID int64, isAdmin bool) error {
	w, err := s.repo.GetWorkflowByID(ctx, id)
	if err != nil {
		return err
	}
	if !isAdmin && w.OwnerID != userID {
		return ErrForbidden
	}
	return s.repo.DeleteWorkflow(ctx, id)
}

// ── 版本管理 ─────────────────────────────────────────────────────

// SaveVersion 保存新版本 DSL(新建 draft 版本,latest_version+1)。
func (s *Service) SaveVersion(ctx context.Context, workflowID, userID int64, isAdmin bool, req SaveVersionReq) (*WorkflowVersion, error) {
	w, err := s.repo.GetWorkflowByID(ctx, workflowID)
	if err != nil {
		return nil, err
	}
	if !isAdmin && w.OwnerID != userID {
		return nil, ErrForbidden
	}
	if err := validateDSL(req.DSL); err != nil {
		return nil, err
	}
	v := &WorkflowVersion{
		WorkflowID: workflowID,
		Status:     VersionDraft,
		DSL:        dslToMap(req.DSL),
		CreatedBy:  userID,
	}
	if err := s.repo.CreateVersion(ctx, v); err != nil {
		return nil, err
	}
	return s.repo.GetVersion(ctx, workflowID, v.Version)
}

// PublishVersion 发布指定版本(旧 active 归档,新版本 active)。
func (s *Service) PublishVersion(ctx context.Context, workflowID, version int64, userID int64, isAdmin bool) (*WorkflowVersion, error) {
	w, err := s.repo.GetWorkflowByID(ctx, workflowID)
	if err != nil {
		return nil, err
	}
	if !isAdmin && w.OwnerID != userID {
		return nil, ErrForbidden
	}
	if err := s.repo.PublishVersion(ctx, workflowID, version); err != nil {
		return nil, err
	}
	return s.repo.GetVersion(ctx, workflowID, version)
}

func (s *Service) ListVersions(ctx context.Context, workflowID, userID int64, isAdmin bool) ([]VersionResp, error) {
	w, err := s.repo.GetWorkflowByID(ctx, workflowID)
	if err != nil {
		return nil, err
	}
	if !isAdmin && w.OwnerID != userID {
		return nil, ErrForbidden
	}
	vs, err := s.repo.ListVersions(ctx, workflowID)
	if err != nil {
		return nil, err
	}
	out := make([]VersionResp, 0, len(vs))
	for i := range vs {
		out = append(out, toVersionResp(&vs[i]))
	}
	return out, nil
}

func (s *Service) GetVersion(ctx context.Context, workflowID, version int64, userID int64, isAdmin bool) (*WorkflowVersion, error) {
	w, err := s.repo.GetWorkflowByID(ctx, workflowID)
	if err != nil {
		return nil, err
	}
	if !isAdmin && w.OwnerID != userID {
		return nil, ErrForbidden
	}
	return s.repo.GetVersion(ctx, workflowID, version)
}

// ── 运行(WF-002 引擎接入;WF-001 仅占位)──────────────────────────

// StartRun 建运行记录(WF-002 引擎将填充执行逻辑)。WF-001 阶段返回 ErrNoActiveVersion 占位。
func (s *Service) StartRun(ctx context.Context, workflowID, userID int64, isAdmin bool, req RunReq) (*WorkflowRun, error) {
	w, err := s.repo.GetWorkflowByID(ctx, workflowID)
	if err != nil {
		return nil, err
	}
	if !isAdmin && w.OwnerID != userID {
		return nil, ErrForbidden
	}
	version := int64(0)
	if req.Version != nil {
		version = *req.Version
	} else if w.ActiveVersion != nil {
		version = *w.ActiveVersion
	} else {
		return nil, ErrNoActiveVersion
	}
	inputs := req.Inputs
	if inputs == nil {
		inputs = map[string]any{}
	}
	run := &WorkflowRun{
		ID:         uuid.New().String(),
		WorkflowID: workflowID,
		Version:    version,
		Status:     RunRunning,
		Inputs:     inputs,
	}
	if err := s.repo.CreateRun(ctx, run); err != nil {
		return nil, err
	}
	// WF-002:接入引擎执行。加载版本 DSL -> 引擎 Execute(异步 goroutine)。
	v, err := s.repo.GetVersion(ctx, workflowID, version)
	if err != nil {
		_ = s.repo.UpdateRunStatus(ctx, run.ID, RunFailed, nil, strPtr("version_not_found"), err.Error(), 0)
		return run, nil
	}
	dsl := toDSL(v.DSL)
	// 引擎用独立 ctx(HTTP 响应后请求 ctx 取消,goroutine 仍需继续跑)。
	// 超时 5 分钟(含 LLM 调用),可配置化后续优化。
	engineCtx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	// Execute 内部 goroutine 跑;事件 channel 供 WF-006 SSE 消费。
	// WF-001 阶段(无 SSE 端点)丢弃 channel,引擎仍会更新 run/step 状态。
	_, _ = s.engine.Execute(engineCtx, run, dsl)
	// cancel 在引擎完成后由 goroutine 内部无法调用,这里泄漏一个 timer;
	// 简化:5 分钟后自动 cancel。生产应用 context.AfterFunc 引擎 done 后 cancel。
	_ = cancel
	return run, nil
}

// StartRunStream 运行工作流并返回事件 channel(WF-006 SSE 用)。
// 与 StartRun 区别:返回 StepEvent channel 供 handler 流式推送;ctx 用请求 ctx
// (SSE 连接期间有效,客户端断开则停止)。
func (s *Service) StartRunStream(ctx context.Context, workflowID, userID int64, isAdmin bool, req RunReq) (*WorkflowRun, <-chan StepEvent, error) {
	w, err := s.repo.GetWorkflowByID(ctx, workflowID)
	if err != nil {
		return nil, nil, err
	}
	if !isAdmin && w.OwnerID != userID {
		return nil, nil, ErrForbidden
	}
	version := int64(0)
	if req.Version != nil {
		version = *req.Version
	} else if w.ActiveVersion != nil {
		version = *w.ActiveVersion
	} else {
		return nil, nil, ErrNoActiveVersion
	}
	inputs := req.Inputs
	if inputs == nil {
		inputs = map[string]any{}
	}
	run := &WorkflowRun{
		ID:         uuid.New().String(),
		WorkflowID: workflowID,
		Version:    version,
		Status:     RunRunning,
		Inputs:     inputs,
	}
	if err := s.repo.CreateRun(ctx, run); err != nil {
		return nil, nil, err
	}
	v, err := s.repo.GetVersion(ctx, workflowID, version)
	if err != nil {
		_ = s.repo.UpdateRunStatus(ctx, run.ID, RunFailed, nil, strPtr("version_not_found"), err.Error(), 0)
		return run, nil, err
	}
	dsl := toDSL(v.DSL)
	// 引擎用请求 ctx(SSE 连接期间有效,客户端断开则引擎停止,不浪费 LLM 调用)。
	ch, err := s.engine.Execute(ctx, run, dsl)
	if err != nil {
		return run, nil, err
	}
	return run, ch, nil
}

func (s *Service) GetRun(ctx context.Context, runID string) (*WorkflowRun, error) {
	return s.repo.GetRun(ctx, runID)
}

func (s *Service) ListSteps(ctx context.Context, runID string) ([]WorkflowRunStep, error) {
	return s.repo.ListStepsByRun(ctx, runID)
}

// ── 辅助 ─────────────────────────────────────────────────────────

// validateDSL 校验 DSL 基本结构(有 start 节点;边 source/target 存在)。
func validateDSL(d DSL) error {
	if len(d.Nodes) == 0 {
		return fmt.Errorf("%w: no nodes", ErrInvalidDSL)
	}
	hasStart := false
	nodeIDs := map[string]bool{}
	for _, n := range d.Nodes {
		if n.ID == "" {
			return fmt.Errorf("%w: node missing id", ErrInvalidDSL)
		}
		nodeIDs[n.ID] = true
		if n.Type == NodeStart {
			hasStart = true
		}
	}
	if !hasStart {
		return fmt.Errorf("%w: no start node", ErrInvalidDSL)
	}
	for _, e := range d.Edges {
		if !nodeIDs[e.Source] || !nodeIDs[e.Target] {
			return fmt.Errorf("%w: edge references unknown node", ErrInvalidDSL)
		}
	}
	return nil
}

func strPtr(s string) *string { return &s }
