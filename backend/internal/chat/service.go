package chat

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/lichenglife/Hify/backend/internal/llm"
	"github.com/lichenglife/Hify/backend/internal/rag"
)

// ProviderModelResolver 把 app.provider_model_id 解析为「已包装装饰器的 llm.Provider + model name」。
// 由 chat 声明,provider.Service 实现,app.go 注入。chat 不 import provider(架构矩阵 ⚠️ 经接口)。
type ProviderModelResolver interface {
	ResolveByModelID(ctx context.Context, modelID int64) (llm.Provider, string, error)
}

// Retriever 是 RAG 检索能力(chat 声明,rag 实现,app.go 注入)。
// chat 不 import rag.Service(架构矩阵 §12 ⚠️),但可 import rag.Chunk 类型(§9 类型契约)。
// 阶段0:dataset_ids 非空时检索 chunk 拼 system prompt。
type Retriever interface {
	Retrieve(ctx context.Context, datasetIDs []int64, query string, k int) ([]rag.Chunk, error)
}

// AgentRunner 是 agent FC 执行能力(chat 声明,agent 实现,app.go 注入)。
// chat 不 import agent.Service(架构矩阵 §12 ⚠️ agent ❌ chat),经此接口调 agent。
// type=agent 的 app 走 AgentRunner.Run,不走 chat 默认 StreamChat 逻辑。
type AgentRunner interface {
	Run(ctx context.Context, appID int64, msgs []llm.Message) (<-chan llm.StreamChunk, error)
}

// Service 是 chat 域核心编排:会话管理 / 上下文拼接 / 流式响应 / 消息存储。
type Service struct {
	repo             *repo
	providerResolver ProviderModelResolver
	retriever        Retriever
	agent            AgentRunner
	logger           *slog.Logger
}

// Option 是 NewService 的可选项。
type Option func(*Service)

// WithLogger 注入结构化日志器。
func WithLogger(l *slog.Logger) Option {
	return func(s *Service) { s.logger = l }
}

// WithRetriever 注入 RAG 检索器(app.go 传 rag.Service)。nil 时 dataset_ids 被忽略。
func WithRetriever(r Retriever) Option {
	return func(s *Service) { s.retriever = r }
}

// SetAgent 运行时注入 AgentRunner(解装配循环:agent 依赖 chat.GetAppForAgent,
// chat 依赖 agent.Run,故 agent 在 chat 后建,再回填)。
func (s *Service) SetAgent(a AgentRunner) { s.agent = a }

// NewService 装配 chat 域 service。db 必填;resolver 由 app.go 注入 provider.Service。
func NewService(db *gorm.DB, resolver ProviderModelResolver, opts ...Option) *Service {
	s := &Service{repo: newRepo(db), providerResolver: resolver}
	for _, o := range opts {
		o(s)
	}
	if s.logger == nil {
		s.logger = slog.Default()
	}
	return s
}

// ── apps + 会话管理 ──────────────────────────────────────────────

// CreateApp 建 app。允许 chat + workflow + agent 三种类型(agent 引擎 MVP-AGENT 已就绪)。
// workflow app 关联 workflows 表;agent app 关联 agent_configs 表(建后配工具/RAG)。
func (s *Service) CreateApp(ctx context.Context, ownerID int64, req CreateAppReq) (*App, error) {
	if req.Type != AppTypeChat && req.Type != AppTypeWorkflow && req.Type != AppTypeAgent {
		return nil, ErrInvalidAppType
	}
	if req.ProviderModelID == nil || *req.ProviderModelID <= 0 {
		return nil, ErrNoModel
	}
	a := &App{
		Name:            req.Name,
		Type:            req.Type,
		Description:     req.Description,
		ProviderModelID: req.ProviderModelID,
		SystemPrompt:    req.SystemPrompt,
		Config:          map[string]any{},
		OwnerID:         ownerID,
	}
	if err := s.repo.CreateApp(ctx, a); err != nil {
		return nil, err
	}
	return a, nil
}

// ListApps 列 app;typeFilter 非空时过滤;普通用户只看自己的,admin 见全部。
func (s *Service) ListApps(ctx context.Context, typeFilter *AppType, userID int64, isAdmin bool) ([]App, error) {
	return s.repo.ListApps(ctx, typeFilter, userID, isAdmin)
}

// GetApp 详情。仅 owner 或 admin(isAdmin)。
func (s *Service) GetApp(ctx context.Context, id, userID int64, isAdmin bool) (*App, error) {
	a, err := s.repo.GetAppByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !isAdmin && a.OwnerID != userID {
		return nil, ErrForbidden
	}
	return a, nil
}

// UpdateApp 更新 app。仅 owner 或 admin。type 不可改(service 不接收 type 字段)。
func (s *Service) UpdateApp(ctx context.Context, id, userID int64, isAdmin bool, req UpdateAppReq) (*App, error) {
	a, err := s.repo.GetAppByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !isAdmin && a.OwnerID != userID {
		return nil, ErrForbidden
	}
	fields := map[string]any{}
	if req.Name != nil {
		fields["name"] = *req.Name
	}
	if req.Description != nil {
		fields["description"] = *req.Description
	}
	if req.ProviderModelID != nil {
		if *req.ProviderModelID <= 0 {
			return nil, ErrNoModel
		}
		fields["provider_model_id"] = *req.ProviderModelID
	}
	if req.SystemPrompt != nil {
		fields["system_prompt"] = *req.SystemPrompt
	}
	if req.Config != nil {
		fields["config"] = req.Config
	}
	if req.Published != nil {
		fields["published"] = *req.Published
	}
	if len(fields) == 0 {
		return a, nil // 无字段,幂等返回
	}
	if err := s.repo.UpdateApp(ctx, id, fields); err != nil {
		return nil, err
	}
	return s.repo.GetAppByID(ctx, id)
}

// DeleteApp 软删除 app。仅 owner 或 admin。
// 注:conversations/messages 保留(历史可查);app 软删后不再列出新会话。
func (s *Service) DeleteApp(ctx context.Context, id, userID int64, isAdmin bool) error {
	a, err := s.repo.GetAppByID(ctx, id)
	if err != nil {
		return err
	}
	if !isAdmin && a.OwnerID != userID {
		return ErrForbidden
	}
	return s.repo.DeleteApp(ctx, id)
}

// ── 应用绑定知识库(MVP-APP-003)──────────────────────────────────

// GetAppDatasets 返回 app 绑定的 dataset_id 列表。仅 owner 或 admin。
// 返回 []int64(chat 不 import rag.Dataset 类型;前端用 id 调 rag listDatasets 展示名字)。
func (s *Service) GetAppDatasets(ctx context.Context, appID, userID int64, isAdmin bool) ([]int64, error) {
	a, err := s.repo.GetAppByID(ctx, appID)
	if err != nil {
		return nil, err
	}
	if !isAdmin && a.OwnerID != userID {
		return nil, ErrForbidden
	}
	return s.repo.ListAppDatasetIDs(ctx, appID)
}

// SetAppDatasets 替换 app 的知识库绑定(PUT 语义,全替换)。仅 owner 或 admin。
func (s *Service) SetAppDatasets(ctx context.Context, appID, userID int64, isAdmin bool, datasetIDs []int64) error {
	a, err := s.repo.GetAppByID(ctx, appID)
	if err != nil {
		return err
	}
	if !isAdmin && a.OwnerID != userID {
		return ErrForbidden
	}
	return s.repo.ReplaceAppDatasets(ctx, appID, datasetIDs)
}

// resolveDatasetIDs 解析聊天用的 dataset_ids:请求显式传非空 → 用请求;
// 否则用 app 绑定的(宽松语义,决策3:空数组或不传都用 app 绑定)。
func (s *Service) resolveDatasetIDs(ctx context.Context, appID int64, reqDatasetIDs []int64) []int64 {
	if len(reqDatasetIDs) > 0 {
		return reqDatasetIDs
	}
	ids, err := s.repo.ListAppDatasetIDs(ctx, appID)
	if err != nil {
		s.logger.Warn("load app_datasets failed, skip RAG", "err", err, "app", appID)
		return nil
	}
	return ids
}

// CreateConversation 在 app 下建会话。校验 app 存在且 type=chat。
func (s *Service) CreateConversation(ctx context.Context, appID, userID int64, req CreateConversationReq) (*Conversation, error) {
	a, err := s.repo.GetAppByID(ctx, appID)
	if err != nil {
		return nil, err
	}
	if a.Type != AppTypeChat && a.Type != AppTypeAgent {
		return nil, ErrInvalidAppType
	}
	c := &Conversation{AppID: appID, UserID: userID, Title: req.Title}
	if err := s.repo.CreateConversation(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

// ListConversations 列当前用户在 app 下的会话(admin 见全部)。返回 (items, hasMore, nextCursor)。
func (s *Service) ListConversations(ctx context.Context, appID, userID int64, isAdmin bool, limit int, cursorStr string) ([]Conversation, bool, *string, error) {
	var cur *cursor
	if cursorStr != "" {
		c, err := decodeCursor(cursorStr)
		if err != nil {
			return nil, false, nil, err
		}
		cur = c
	}
	cs, hasMore, err := s.repo.ListConversationsByApp(ctx, appID, userID, isAdmin, limit, cur)
	if err != nil {
		return nil, false, nil, err
	}
	var next *string
	if hasMore && len(cs) > 0 {
		nc, err := encodeCursor(cs[len(cs)-1].CreatedAt, cs[len(cs)-1].ID)
		if err != nil {
			return nil, false, nil, err
		}
		next = &nc
	}
	return cs, hasMore, next, nil
}

// DeleteConversation 硬删 + CASCADE messages。仅 owner 或 admin。
func (s *Service) DeleteConversation(ctx context.Context, id, userID int64, isAdmin bool) error {
	c, err := s.repo.GetConversationByID(ctx, id)
	if err != nil {
		return err
	}
	if !isAdmin && c.UserID != userID {
		return ErrForbidden
	}
	return s.repo.DeleteConversation(ctx, id)
}

// ListMessages 列会话消息(keyset 正序)。仅 owner 或 admin。
func (s *Service) ListMessages(ctx context.Context, convID, userID int64, isAdmin bool, limit int, cursorStr string) ([]Message, bool, *string, error) {
	c, err := s.repo.GetConversationByID(ctx, convID)
	if err != nil {
		return nil, false, nil, err
	}
	if !isAdmin && c.UserID != userID {
		return nil, false, nil, ErrForbidden
	}
	var cur *cursor
	if cursorStr != "" {
		cu, err := decodeCursor(cursorStr)
		if err != nil {
			return nil, false, nil, err
		}
		cur = cu
	}
	ms, hasMore, err := s.repo.ListMessagesByConversation(ctx, convID, limit, cur)
	if err != nil {
		return nil, false, nil, err
	}
	var next *string
	if hasMore && len(ms) > 0 {
		nc, err := encodeCursor(ms[len(ms)-1].CreatedAt, ms[len(ms)-1].ID)
		if err != nil {
			return nil, false, nil, err
		}
		next = &nc
	}
	return ms, hasMore, next, nil
}

// ListLogs 日志查询(MVP-LOG-001):admin 见全部;普通用户只看自己。appID>0 过滤应用。
// 返回 (items, hasMore, nextCursor)。
func (s *Service) ListLogs(ctx context.Context, userID int64, isAdmin bool, appID int64, limit int, cursorStr string) ([]Message, bool, *string, error) {
	var cur *cursor
	if cursorStr != "" {
		cu, err := decodeCursor(cursorStr)
		if err != nil {
			return nil, false, nil, err
		}
		cur = cu
	}
	ms, hasMore, err := s.repo.ListLogs(ctx, userID, isAdmin, appID, limit, cur)
	if err != nil {
		return nil, false, nil, err
	}
	var next *string
	if hasMore && len(ms) > 0 {
		nc, err := encodeCursor(ms[len(ms)-1].CreatedAt, ms[len(ms)-1].ID)
		if err != nil {
			return nil, false, nil, err
		}
		next = &nc
	}
	return ms, hasMore, next, nil
}

// ── 流式响应 + 消息存储 ──────────────────────────────────────────

// historyLimit 上下文拼接的最大历史条数(阶段1 决策:按条数 N=20)。
const historyLimit = 20

// StreamChat 流式对话。
// 流前(同步)返回 error → handler HTTP envelope;流内事件经 channel(message/done/error)。
func (s *Service) StreamChat(ctx context.Context, convID int64, content string, userID int64, isAdmin bool, datasetIDs []int64) (<-chan StreamEvent, error) {
	// ── 流前:校验 + 存 user msg + 拼上下文 + 预存 assistant msg + 解析 provider ──
	conv, err := s.repo.GetConversationByID(ctx, convID)
	if err != nil {
		return nil, err
	}
	if !isAdmin && conv.UserID != userID {
		return nil, ErrForbidden
	}
	app, err := s.repo.GetAppByID(ctx, conv.AppID)
	if err != nil {
		return nil, err
	}
	// type=agent -> 走 agent FC runner(chat 不实现 FC,经 AgentRunner 接口调 agent 域)。
	if app.Type == AppTypeAgent {
		return s.runAgent(ctx, conv, app, content, userID)
	}
	if app.Type != AppTypeChat {
		return nil, ErrInvalidAppType
	}
	if app.ProviderModelID == nil {
		return nil, ErrNoModel
	}
	if s.providerResolver == nil {
		return nil, ErrNoModel
	}

	// RAG:解析 dataset_ids(请求显式传 → 用请求;否则用 app 绑定,MVP-APP-003 决策3)。
	resolvedIDs := s.resolveDatasetIDs(ctx, conv.AppID, datasetIDs)
	var ragCtx string
	if len(resolvedIDs) > 0 && s.retriever != nil {
		chunks, err := s.retriever.Retrieve(ctx, resolvedIDs, content, 5)
		if err != nil {
			s.logger.Warn("rag retrieve failed, continue without context", "err", err, "dataset_ids", resolvedIDs)
		} else {
			ragCtx = formatChunks(chunks)
		}
	}

	// 存 user message + 更新 last_message_at(事务)。
	userMsg := &Message{
		ConversationID: convID,
		AppID:          conv.AppID,
		UserID:         userID,
		Role:           RoleUser,
		Content:        content,
	}
	if err := s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txRepo := s.repo.WithTx(tx)
		if err := txRepo.CreateMessage(ctx, userMsg); err != nil {
			return err
		}
		return txRepo.TouchConversation(ctx, convID)
	}); err != nil {
		return nil, err
	}

	// 自动生成会话标题:首次发消息时,用 user 内容前 30 字符(不调 LLM,省 token)。
	if title := truncateTitle(content); title != "" {
		if updated, err := s.repo.SetConversationTitleIfEmpty(ctx, convID, title); err != nil {
			s.logger.Warn("auto title failed", "conv", convID, "err", err)
		} else if updated {
			// 同步更新内存 conv.Title(供后续 runAgent 等用)
			t := title
			conv.Title = &t
		}
	}

	// 拼上下文(system_prompt + RAG 资料 + 最近20条,含刚存的 user msg)。
	msgs := s.assembleContext(ctx, convID, app, ragCtx)

	// 预存 assistant message(content='')拿 msg_id(阶段1 决策)。
	asst := &Message{
		ConversationID: convID,
		AppID:          conv.AppID,
		UserID:         userID,
		Role:           RoleAssistant,
		Content:        "",
	}
	if err := s.repo.CreateMessage(ctx, asst); err != nil {
		return nil, err
	}

	// 解析 provider(经接口)→ 已装饰 llm.Provider + model name。
	llmProv, modelName, err := s.providerResolver.ResolveByModelID(ctx, *app.ProviderModelID)
	if err != nil {
		return nil, err
	}

	// ── 流内:goroutine 产事件 ──
	ch := make(chan StreamEvent, 16)
	go func() {
		defer close(ch)
		start := time.Now()
		var sb strings.Builder
		var usage llm.Usage

		stream, err := llmProv.StreamChat(ctx, llm.ChatReq{Model: modelName, Messages: msgs})
		if err != nil {
			s.finishWithError(ctx, asst.ID, "", start, err, ch)
			return
		}
		defer stream.Close()

		for {
			select {
			case <-ctx.Done():
				// 客户端中断:保留累积 content,无 error_code(阶段1 决策)。
				_ = s.repo.FinishMessage(ctx, asst.ID, sb.String(), 0, 0, msSince(start), nil)
				return
			default:
			}
			chunk, err := stream.Recv()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				s.finishWithError(ctx, asst.ID, sb.String(), start, err, ch)
				return
			}
			if chunk.Delta != "" {
				sb.WriteString(chunk.Delta)
				ch <- StreamEvent{Type: "message", Data: MessageDelta{Delta: chunk.Delta, MessageID: asst.ID}}
			}
			if chunk.Usage != nil {
				usage = *chunk.Usage
			}
		}
		_ = s.repo.FinishMessage(ctx, asst.ID, sb.String(), usage.PromptTokens, usage.CompletionTokens, msSince(start), nil)
		_ = s.repo.TouchConversation(ctx, convID)
		ch <- StreamEvent{Type: "done", Data: StreamDone{
			MessageID: asst.ID,
			Tokens:    Tokens{Prompt: usage.PromptTokens, Completion: usage.CompletionTokens},
		}}
	}()
	return ch, nil
}

// 根据当前用户的问题进行提取会话标题
// func truncateTitle(content string) string {

// 	// 获取当前对话内容的前10个字符
// 	if len(content) > 10 {
// 		return content[0:10]
// 	}
// 	return content
// }

// PreviewStream 应用调试(MVP-APP-002):单轮,不入库(不建会话/不存消息)。
// 用 app 的 provider_model + system_prompt_override;dataset_ids 非空时 RAG 检索(决策2);
// messages 只取最后一条 user(决策3)。流内事件同 StreamChat(message/done/error)。
func (s *Service) PreviewStream(ctx context.Context, appID, userID int64, isAdmin bool, req PreviewReq) (<-chan StreamEvent, error) {
	app, err := s.repo.GetAppByID(ctx, appID)
	if err != nil {
		return nil, err
	}
	if !isAdmin && app.OwnerID != userID {
		return nil, ErrForbidden
	}
	if app.Type != AppTypeChat {
		return nil, ErrInvalidAppType
	}
	if app.ProviderModelID == nil {
		return nil, ErrNoModel
	}
	if s.providerResolver == nil {
		return nil, ErrNoModel
	}
	// 取最后一条 user message(决策3)。
	var userContent string
	for i := len(req.Messages) - 1; i >= 0; i-- {
		if req.Messages[i].Role == "user" {
			userContent = req.Messages[i].Content
			break
		}
	}
	if userContent == "" {
		return nil, ErrInvalidAppType // 复用:无有效 user message
	}

	// system_prompt:override 优先,否则 app.system_prompt。
	sysPrompt := req.SystemPromptOverride
	if sysPrompt == "" {
		sysPrompt = app.SystemPrompt
	}

	// RAG 检索(决策2):解析 dataset_ids(请求传 → 用请求;否则用 app 绑定,决策3宽松语义)。
	resolvedIDs := s.resolveDatasetIDs(ctx, appID, req.DatasetIDs)
	var ragCtx string
	if len(resolvedIDs) > 0 && s.retriever != nil {
		chunks, err := s.retriever.Retrieve(ctx, resolvedIDs, userContent, 5)
		if err != nil {
			s.logger.Warn("preview rag retrieve failed, continue without context", "err", err)
		} else {
			ragCtx = formatChunks(chunks)
		}
	}

	// 拼 LLM 输入:system(+RAG)+ 单条 user。无历史(preview 单轮)。
	var msgs []llm.Message
	if sysPrompt != "" || ragCtx != "" {
		sys := sysPrompt
		if ragCtx != "" {
			if sys != "" {
				sys += "\n\n"
			}
			sys += ragCtx
		}
		msgs = append(msgs, llm.Message{Role: llm.RoleSystem, Content: sys})
	}
	msgs = append(msgs, llm.Message{Role: llm.RoleUser, Content: userContent})

	// 解析 provider。
	llmProv, modelName, err := s.providerResolver.ResolveByModelID(ctx, *app.ProviderModelID)
	if err != nil {
		return nil, err
	}

	// 流内:goroutine 产事件(不入库,无 msg_id)。
	ch := make(chan StreamEvent, 16)
	go func() {
		defer close(ch)
		var usage llm.Usage

		stream, err := llmProv.StreamChat(ctx, llm.ChatReq{Model: modelName, Messages: msgs})
		if err != nil {
			ch <- StreamEvent{Type: "error", Data: StreamError{Code: classifyErr(err), Message: err.Error()}}
			return
		}
		defer stream.Close()

		for {
			select {
			case <-ctx.Done():
				return // 客户端中断:不入库,直接结束
			default:
			}
			chunk, err := stream.Recv()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				ch <- StreamEvent{Type: "error", Data: StreamError{Code: classifyErr(err), Message: err.Error()}}
				return
			}
			if chunk.Delta != "" {
				ch <- StreamEvent{Type: "message", Data: MessageDelta{Delta: chunk.Delta}}
			}
			if chunk.Usage != nil {
				usage = *chunk.Usage
			}
		}
		ch <- StreamEvent{Type: "done", Data: StreamDone{
			Tokens: Tokens{Prompt: usage.PromptTokens, Completion: usage.CompletionTokens},
		}}
	}()
	return ch, nil
}

// runAgent 把 agent FC runner 的 StreamChunk 转成 chat StreamEvent(agent app 专用)。
// agent 自主管 FC loop + 工具调用,chat 只负责:存 user msg + 预存 assistant msg +
// 转发 agent 的流式回答 + 完成后更新 assistant msg。
func (s *Service) runAgent(ctx context.Context, conv *Conversation, app *App, content string, userID int64) (<-chan StreamEvent, error) {
	if s.agent == nil {
		return nil, ErrInvalidAppType // agent 引擎未配置
	}
	// 存 user message + 预存 assistant message(同 StreamChat 拿 msg_id)。
	userMsg := &Message{
		ConversationID: conv.ID, AppID: conv.AppID, UserID: userID,
		Role: RoleUser, Content: content,
	}
	if err := s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txRepo := s.repo.WithTx(tx)
		if err := txRepo.CreateMessage(ctx, userMsg); err != nil {
			return err
		}
		return txRepo.TouchConversation(ctx, conv.ID)
	}); err != nil {
		return nil, err
	}
	// 自动生成会话标题(同 StreamChat)。
	if title := truncateTitle(content); title != "" {
		if _, err := s.repo.SetConversationTitleIfEmpty(ctx, conv.ID, title); err != nil {
			s.logger.Warn("agent auto title failed", "conv", conv.ID, "err", err)
		}
	}
	asst := &Message{
		ConversationID: conv.ID, AppID: conv.AppID, UserID: userID,
		Role: RoleAssistant, Content: "",
	}
	if err := s.repo.CreateMessage(ctx, asst); err != nil {
		return nil, err
	}

	// 调 agent.Runner.Run(单条 user 消息;agent 自己管 RAG/工具/迭代)。
	stream, err := s.agent.Run(ctx, app.ID, []llm.Message{
		{Role: llm.RoleUser, Content: content},
	})
	if err != nil {
		_ = s.repo.FinishMessage(ctx, asst.ID, "", 0, 0, 0, strPtr("agent_run_failed"))
		return nil, err
	}

	ch := make(chan StreamEvent, 16)
	go func() {
		defer close(ch)
		start := time.Now()
		var sb strings.Builder
		var usage llm.Usage
		for chunk := range stream {
			if chunk.Delta != "" {
				sb.WriteString(chunk.Delta)
				ch <- StreamEvent{Type: "message", Data: MessageDelta{Delta: chunk.Delta, MessageID: asst.ID}}
			}
			if chunk.Usage != nil {
				usage = *chunk.Usage
			}
		}
		_ = s.repo.FinishMessage(ctx, asst.ID, sb.String(), usage.PromptTokens, usage.CompletionTokens, msSince(start), nil)
		_ = s.repo.TouchConversation(ctx, conv.ID)
		ch <- StreamEvent{Type: "done", Data: StreamDone{
			MessageID: asst.ID,
			Tokens:    Tokens{Prompt: usage.PromptTokens, Completion: usage.CompletionTokens},
		}}
	}()
	return ch, nil
}

// strPtr 辅助(若未定义)。
func strPtr(s string) *string { return &s }

// truncateTitle 从用户首条消息提炼会话标题:前 30 字符,超长加省略号。
// 不调 LLM(省 token/延迟,符合单人项目原则)。取首行,折叠空白。
func truncateTitle(content string) string {
	t := strings.TrimSpace(content)
	if t == "" {
		return ""
	}
	if idx := strings.IndexByte(t, '\n'); idx > 0 {
		t = strings.TrimSpace(t[:idx])
	}
	const maxLen = 30
	runes := []rune(t)
	if len(runes) <= maxLen {
		return t
	}
	return string(runes[:maxLen]) + "…"
}

// finishWithError 流内失败:UPDATE assistant msg(error_code,保留已累积 content)+ 发 error 事件。
func (s *Service) finishWithError(ctx context.Context, msgID int64, accumulated string, start time.Time, err error, ch chan<- StreamEvent) {
	code := classifyErr(err)
	_ = s.repo.FinishMessage(ctx, msgID, accumulated, 0, 0, msSince(start), &code)
	ch <- StreamEvent{Type: "error", Data: StreamError{Code: code, Message: err.Error()}}
}

func msSince(start time.Time) int { return int(time.Since(start).Milliseconds()) }

// assembleContext 组装 LLM 输入:system_prompt(+ RAG 资料,非空时拼入)+ 最近 N 条历史(正序,含当前 user msg)。
func (s *Service) assembleContext(ctx context.Context, convID int64, app *App, ragCtx string) []llm.Message {
	ms, err := s.repo.RecentMessages(ctx, convID, historyLimit)
	if err != nil {
		s.logger.Warn("load history failed, send prompt without history", "err", err, "conv", convID)
		ms = nil
	}
	var out []llm.Message
	sys := app.SystemPrompt
	if ragCtx != "" {
		if sys != "" {
			sys += "\n\n"
		}
		sys += ragCtx
	}
	if sys != "" {
		out = append(out, llm.Message{Role: llm.RoleSystem, Content: sys})
	}
	for i := range ms {
		// 跳过 content 为空的消息:流式中断/失败时预存的 assistant 消息 content 可能为空,
		// 传给 DeepSeek 等严格校验的模型会触发 400 "Invalid assistant message: content or tool_calls must be set"。
		if ms[i].Content == "" {
			continue
		}
		out = append(out, llm.Message{Role: llm.Role(ms[i].Role), Content: ms[i].Content})
	}
	return out
}

// formatChunks 把检索命中的 chunk 拼成 RAG 资料文本,前置行为约束指令(防幻觉 + 来源溯源)。
func formatChunks(chunks []rag.Chunk) string {
	if len(chunks) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("请依据以下资料回答用户问题,资料不足时请说明无法从资料中回答:\n\n")
	for i, ch := range chunks {
		fmt.Fprintf(&sb, "---\n[%d] %s\n%s\n", i+1, ch.Filename, ch.Content)
	}
	sb.WriteString("---")
	return sb.String()
}

// classifyErr 把 llm.Error / 网络错误 映射为 SSE error 事件 code(契约 §9)。
func classifyErr(err error) string {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, llm.ErrStreamIdleTimeout) {
		return "llm_timeout"
	}
	var le *llm.Error
	if errors.As(err, &le) {
		if le.Status == 429 {
			return "llm_rate_limited"
		}
		if le.Status >= 500 || le.Status == 0 {
			return "provider_unavailable"
		}
	}
	return "provider_unavailable"
}

// ── provider.ReferenceChecker 实现(provider 域反向询问引用) ────
//
// chat.Service 结构化满足 provider.ReferenceChecker(不 import provider,Go duck typing)。
// app.go 把 chatSvc 经 provider.SetReferenceChecker 注入。

// ModelInUse 判定是否有未软删 app 引用该 model(provider.DeleteModel 调)。
func (s *Service) ModelInUse(ctx context.Context, modelID int64) (bool, error) {
	return s.repo.AppReferencesModel(ctx, modelID)
}

// ProviderInUse 阶段0:chat 不读 provider_models,无法直接判断;返回 false,
// 由 provider.DeleteModel 逐 model ModelInUse 兜底(引用中的 model 删 → 409)。
func (s *Service) ProviderInUse(ctx context.Context, providerID int64) (bool, error) {
	return false, nil
}

// ── 仪表盘统计(MVP dashboard)─────────────────────────────────────

// CountTodayConversations 今日会话数(admin 全局;普通用户自己)。
func (s *Service) CountTodayConversations(ctx context.Context, userID int64, isAdmin bool) (int64, error) {
	return s.repo.CountTodayConversations(ctx, userID, isAdmin)
}

// CountConversations 会话总数(admin 全局;普通用户自己)。
func (s *Service) CountConversations(ctx context.Context, userID int64, isAdmin bool) (int64, error) {
	return s.repo.CountConversations(ctx, userID, isAdmin)
}

// SumTodayTokens 今日 token 消耗(admin 全局;普通用户自己)。
func (s *Service) SumTodayTokens(ctx context.Context, userID int64, isAdmin bool) (int64, error) {
	return s.repo.SumTodayTokens(ctx, userID, isAdmin)
}

// RecentConversations 全局最近 N 条会话(admin 全部;普通用户自己)。
func (s *Service) RecentConversations(ctx context.Context, userID int64, isAdmin bool, limit int) ([]Conversation, error) {
	return s.repo.RecentConversations(ctx, userID, isAdmin, limit)
}

// ── agent.AppResolver 实现(给 agent 域查 app,agent 不 import chat) ────
// chat.Service 结构化满足 agent.AppResolver(duck typing);app.go 注入。

// GetAppForAgent 返回 agent 运行所需的 app 字段(agent 不读 apps 表,经此接口)。
func (s *Service) GetAppForAgent(ctx context.Context, appID int64) (agentAppView, error) {
	a, err := s.repo.GetAppByID(ctx, appID)
	if err != nil {
		return agentAppView{}, err
	}
	return agentAppView{
		ID:              a.ID,
		Type:            string(a.Type),
		ProviderModelID: a.ProviderModelID,
		SystemPrompt:    a.SystemPrompt,
	}, nil
}

// agentAppView 是 chat 返回给 agent 的 app 视图(字段与 agent.AppForAgent 一致,
// chat 不 import agent,故独立定义;app.go 用适配器转换)。
type agentAppView struct {
	ID              int64
	Type            string
	ProviderModelID *int64
	SystemPrompt    string
}
