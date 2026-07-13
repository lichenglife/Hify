package chat

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/lichenglife/Hify/backend/internal/llm"
	"github.com/lichenglife/Hify/backend/internal/platform/httpx"
)

// UserIDGetter 从 gin.Context 取当前登录用户 ID。
// chat 域禁止 import user(架构矩阵 §12),由 router.go 注入 user.CurrentUserID。
type UserIDGetter func(c *gin.Context) (int64, bool)

// IsAdmin 判断当前用户是否管理员。由 router.go 注入(封装 user.CurrentUserRole)。
type IsAdmin func(c *gin.Context) bool

// Handler 注册 chat 域路由(契约 docs/dev/stage0-api-contracts.md §6)。
// 鉴权(auth + admin 守卫)由 router.go 在外层装配,handler 不 import 任何鉴权包。
type Handler struct {
	svc     *Service
	userID  UserIDGetter
	isAdmin IsAdmin
}

// HandlerOption 是 NewHandler 的可选项。
type HandlerOption func(*Handler)

// WithUserIDGetter 注入当前用户 ID 提取器(router.go 传 user.CurrentUserID)。
func WithUserIDGetter(fn UserIDGetter) HandlerOption {
	return func(h *Handler) { h.userID = fn }
}

// WithIsAdmin 注入管理员判定器(router.go 传封装 user.CurrentUserRole 的闭包)。
func WithIsAdmin(fn IsAdmin) HandlerOption {
	return func(h *Handler) { h.isAdmin = fn }
}

func NewHandler(svc *Service, opts ...HandlerOption) *Handler {
	h := &Handler{svc: svc}
	for _, o := range opts {
		o(h)
	}
	return h
}

// Register 在 auth 保护的路由组上注册普通用户路由。
func (h *Handler) Register(rg *gin.RouterGroup) {
	rg.GET("/apps", h.listApps)
	rg.GET("/apps/:id", h.getApp)
	rg.PATCH("/apps/:id", h.updateApp)
	rg.DELETE("/apps/:id", h.deleteApp)
	rg.POST("/apps/:id/conversations", h.createConversation)
	rg.POST("/apps/:id/preview/stream", h.previewStream)
	rg.GET("/apps/:id/datasets", h.getAppDatasets)
	rg.PUT("/apps/:id/datasets", h.setAppDatasets)
	rg.GET("/conversations", h.listConversations)
	rg.GET("/conversations/:id/messages", h.listMessages)
	rg.POST("/conversations/:id/chat/stream", h.streamChat)
	rg.GET("/logs/messages", h.listLogs)
}

// RegisterAdmin 在 admin 保护的路由组上注册管理员路由。
func (h *Handler) RegisterAdmin(rg *gin.RouterGroup) {
	rg.POST("/apps", h.createApp)
}

// ── apps ─────────────────────────────────────────────────────────

func (h *Handler) createApp(c *gin.Context) {
	var req CreateAppReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	a, err := h.svc.CreateApp(c.Request.Context(), uid, req)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, toAppResp(a))
}

func (h *Handler) listApps(c *gin.Context) {
	var typeFilter *AppType
	if t := c.Query("type"); t != "" {
		ft := AppType(t)
		typeFilter = &ft
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	apps, err := h.svc.ListApps(c.Request.Context(), typeFilter, uid, h.isAdminSafe(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	items := make([]AppResp, 0, len(apps))
	for i := range apps {
		items = append(items, toAppResp(&apps[i]))
	}
	c.JSON(http.StatusOK, AppListResp{Items: items})
}

func (h *Handler) getApp(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	a, err := h.svc.GetApp(c.Request.Context(), id, uid, h.isAdminSafe(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, toAppResp(a))
}

func (h *Handler) updateApp(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req UpdateAppReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	a, err := h.svc.UpdateApp(c.Request.Context(), id, uid, h.isAdminSafe(c), req)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, toAppResp(a))
}

func (h *Handler) deleteApp(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	if err := h.svc.DeleteApp(c.Request.Context(), id, uid, h.isAdminSafe(c)); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ── conversations / messages ─────────────────────────────────────

func (h *Handler) createConversation(c *gin.Context) {
	appID, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req CreateConversationReq
	_ = c.ShouldBindJSON(&req) // body 可空
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	conv, err := h.svc.CreateConversation(c.Request.Context(), appID, uid, req)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, ToConversationResp(conv))
}

func (h *Handler) listConversations(c *gin.Context) {
	appIDStr := c.Query("app_id")
	if appIDStr == "" {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", "app_id required")
		return
	}
	appID, err := strconv.ParseInt(appIDStr, 10, 64)
	if err != nil || appID <= 0 {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", "invalid app_id")
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	limit := parseLimit(c, 20, 100)
	cs, hasMore, next, err := h.svc.ListConversations(c.Request.Context(), appID, uid, h.isAdminSafe(c), limit, c.Query("cursor"))
	if err != nil {
		writeErr(c, err)
		return
	}
	resp := ConversationListResp{HasMore: hasMore, NextCursor: next, Items: make([]ConversationResp, 0, len(cs))}
	for i := range cs {
		resp.Items = append(resp.Items, ToConversationResp(&cs[i]))
	}
	c.JSON(http.StatusOK, resp)
}

func (h *Handler) listMessages(c *gin.Context) {
	convID, ok := parseID(c, "id")
	if !ok {
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	limit := parseLimit(c, 50, 100)
	ms, hasMore, next, err := h.svc.ListMessages(c.Request.Context(), convID, uid, h.isAdminSafe(c), limit, c.Query("cursor"))
	if err != nil {
		writeErr(c, err)
		return
	}
	resp := MessageListResp{HasMore: hasMore, NextCursor: next, Items: make([]MessageResp, 0, len(ms))}
	for i := range ms {
		resp.Items = append(resp.Items, toMessageResp(&ms[i]))
	}
	c.JSON(http.StatusOK, resp)
}

// listLogs 日志查询(MVP-LOG-001):admin 全部;普通用户只看自己。app_id 过滤。
func (h *Handler) listLogs(c *gin.Context) {
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	isAdmin := h.isAdminSafe(c)
	var appID int64
	if s := c.Query("app_id"); s != "" {
		if v, err := strconv.ParseInt(s, 10, 64); err == nil && v > 0 {
			appID = v
		}
	}
	limit := parseLimit(c, 50, 100)
	ms, hasMore, next, err := h.svc.ListLogs(c.Request.Context(), uid, isAdmin, appID, limit, c.Query("cursor"))
	if err != nil {
		writeErr(c, err)
		return
	}
	resp := LogListResp{HasMore: hasMore, NextCursor: next, Items: make([]LogResp, 0, len(ms))}
	for i := range ms {
		resp.Items = append(resp.Items, toLogResp(&ms[i]))
	}
	c.JSON(http.StatusOK, resp)
}

// ── SSE 流式聊天 (契约 §6) ───────────────────────────────────────

func (h *Handler) streamChat(c *gin.Context) {
	convID, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req ChatStreamReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}

	// 流前(同步):校验/存user msg/拼上下文/预存assistant msg/解析provider。
	// 失败 → 普通 HTTP envelope(此时还没发 SSE header,状态码可改)。
	events, err := h.svc.StreamChat(c.Request.Context(), convID, req.Content, uid, h.isAdminSafe(c), req.DatasetIDs)
	if err != nil {
		writeErr(c, err)
		return
	}

	// 进入 SSE:header 一发,状态码锁定 200(此后只能用 event:error 报错)。
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no") // Caddy 不缓冲,关键

	// 循环:读事件 channel → 写 SSE → flush;客户端断开则停。
	c.Stream(func(w io.Writer) bool {
		select {
		case ev, ok := <-events:
			if !ok {
				return false // channel 关闭,流结束
			}
			c.SSEvent(ev.Type, ev.Data) // event:<type>\ndata:<json>\n\n
			c.Writer.Flush()
			return true
		case <-c.Request.Context().Done():
			return false // 客户端断开
		}
	})
}

// previewStream 应用调试(MVP-APP-002):单轮 SSE,不入库。
func (h *Handler) previewStream(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req PreviewReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	events, err := h.svc.PreviewStream(c.Request.Context(), id, uid, h.isAdminSafe(c), req)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Stream(func(w io.Writer) bool {
		select {
		case ev, ok := <-events:
			if !ok {
				return false
			}
			c.SSEvent(ev.Type, ev.Data)
			c.Writer.Flush()
			return true
		case <-c.Request.Context().Done():
			return false
		}
	})
}

// ── 辅助 ─────────────────────────────────────────────────────────

// getAppDatasets 返回 app 绑定的 dataset_id 列表(MVP-APP-003)。
func (h *Handler) getAppDatasets(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	ids, err := h.svc.GetAppDatasets(c.Request.Context(), id, uid, h.isAdminSafe(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, AppDatasetsResp{DatasetIDs: ids})
}

// setAppDatasets 替换 app 的知识库绑定(PUT 语义,MVP-APP-003)。
func (h *Handler) setAppDatasets(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req SetAppDatasetsReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	if err := h.svc.SetAppDatasets(c.Request.Context(), id, uid, h.isAdminSafe(c), req.DatasetIDs); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) currentUserID(c *gin.Context) (int64, bool) {
	if h.userID == nil {
		return 0, false
	}
	return h.userID(c)
}

func (h *Handler) isAdminSafe(c *gin.Context) bool {
	if h.isAdmin == nil {
		return false
	}
	return h.isAdmin(c)
}

// parseID 解析路由参数为 int64,失败写 400。
func parseID(c *gin.Context, key string) (int64, bool) {
	raw := c.Param(key)
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v <= 0 {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", "invalid id: "+raw)
		return 0, false
	}
	return v, true
}

// parseLimit 解析 limit 查询参数,def 默认,max 上限。
func parseLimit(c *gin.Context, def, max int) int {
	n := def
	if s := c.Query("limit"); s != "" {
		if v, err := strconv.Atoi(s); err == nil && v > 0 {
			n = v
		}
	}
	if n > max {
		n = max
	}
	return n
}

// writeErr 把域 sentinel 错误映射为统一错误响应。
// errors.Is 链式匹配,不靠字符串(.claude/code-organization.md §5)。
func writeErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrAppNotFound):
		httpx.WriteError(c, http.StatusNotFound, "app_not_found", err.Error())
	case errors.Is(err, ErrConversationNotFound):
		httpx.WriteError(c, http.StatusNotFound, "conversation_not_found", err.Error())
	case errors.Is(err, llm.ErrResolveModelNotFound):
		httpx.WriteError(c, http.StatusNotFound, "provider_model_not_found", err.Error())
	case errors.Is(err, llm.ErrResolveModelDisabled), errors.Is(err, llm.ErrResolveProviderDisabled):
		httpx.WriteError(c, http.StatusServiceUnavailable, "provider_disabled", err.Error())
	case errors.Is(err, ErrNoModel), errors.Is(err, ErrInvalidAppType):
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", err.Error())
	case errors.Is(err, ErrForbidden):
		httpx.WriteError(c, http.StatusForbidden, "forbidden", err.Error())
	default:
		httpx.WriteError(c, http.StatusInternalServerError, "internal_error", err.Error())
	}
}
