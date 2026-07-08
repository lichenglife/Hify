package workflow

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/lichenglife/Hify/backend/internal/platform/httpx"
)

// UserIDGetter 从 gin.Context 取当前登录用户 ID(workflow 域禁 import user,§12)。
type UserIDGetter func(c *gin.Context) (int64, bool)

// IsAdmin 判断当前用户是否管理员。
type IsAdmin func(c *gin.Context) bool

// Handler 注册 workflow 域路由(契约 web/src/api/workflows.ts)。
type Handler struct {
	svc     *Service
	userID  UserIDGetter
	isAdmin IsAdmin
}

// HandlerOption 是 NewHandler 的可选项。
type HandlerOption func(*Handler)

// WithUserIDGetter 注入当前用户 ID 提取器。
func WithUserIDGetter(fn UserIDGetter) HandlerOption {
	return func(h *Handler) { h.userID = fn }
}

// WithIsAdmin 注入管理员判定器。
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

// Register 在 auth 保护的路由组上注册 workflow 域路由。
func (h *Handler) Register(rg *gin.RouterGroup) {
	rg.GET("/workflows", h.listWorkflows)
	rg.POST("/workflows", h.createWorkflow)
	rg.GET("/workflows/:id", h.getWorkflow)
	rg.PATCH("/workflows/:id", h.updateWorkflow)
	rg.DELETE("/workflows/:id", h.deleteWorkflow)
	rg.GET("/workflows/:id/versions", h.listVersions)
	rg.GET("/workflows/:id/versions/:version", h.getVersion)
	rg.POST("/workflows/:id/versions", h.saveVersion)
	rg.POST("/workflows/:id/versions/:version/publish", h.publishVersion)
	rg.POST("/workflows/:id/runs", h.runWorkflow)
	rg.POST("/workflows/:id/runs/stream", h.runWorkflowStream)
	rg.GET("/workflow-runs/:run_id", h.getRun)
	rg.GET("/workflow-runs/:run_id/steps", h.listSteps)
}

// ── workflows ────────────────────────────────────────────────────

func (h *Handler) createWorkflow(c *gin.Context) {
	var req CreateWorkflowReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	w, err := h.svc.CreateWorkflow(c.Request.Context(), uid, req)
	if err != nil {
		writeErr(c, err)
		return
	}
	// 返回详情(含 v1 DSL)。
	resp, _ := h.svc.GetWorkflow(c.Request.Context(), w.ID, uid, h.isAdminSafe(c))
	c.JSON(http.StatusCreated, resp)
}

func (h *Handler) listWorkflows(c *gin.Context) {
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	items, err := h.svc.ListWorkflows(c.Request.Context(), uid, h.isAdminSafe(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, WorkflowListResp{Items: items})
}

func (h *Handler) getWorkflow(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	resp, err := h.svc.GetWorkflow(c.Request.Context(), id, uid, h.isAdminSafe(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *Handler) updateWorkflow(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req UpdateWorkflowReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	w, err := h.svc.UpdateWorkflow(c.Request.Context(), id, uid, h.isAdminSafe(c), req)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, toWorkflowResp(w))
}

func (h *Handler) deleteWorkflow(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	if err := h.svc.DeleteWorkflow(c.Request.Context(), id, uid, h.isAdminSafe(c)); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ── 版本 ─────────────────────────────────────────────────────────

func (h *Handler) listVersions(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	items, err := h.svc.ListVersions(c.Request.Context(), id, uid, h.isAdminSafe(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, VersionListResp{Items: items})
}

func (h *Handler) getVersion(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	version, ok := parseID(c, "version")
	if !ok {
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	v, err := h.svc.GetVersion(c.Request.Context(), id, version, uid, h.isAdminSafe(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, toVersionResp(v))
}

func (h *Handler) saveVersion(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req SaveVersionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	v, err := h.svc.SaveVersion(c.Request.Context(), id, uid, h.isAdminSafe(c), req)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, toVersionResp(v))
}

func (h *Handler) publishVersion(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	version, ok := parseID(c, "version")
	if !ok {
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	v, err := h.svc.PublishVersion(c.Request.Context(), id, version, uid, h.isAdminSafe(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, toVersionResp(v))
}

// ── 运行 ─────────────────────────────────────────────────────────

func (h *Handler) runWorkflow(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req RunReq
	_ = c.ShouldBindJSON(&req) // body 可空
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	run, err := h.svc.StartRun(c.Request.Context(), id, uid, h.isAdminSafe(c), req)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, toRunResp(run))
}

// runWorkflowStream 流式运行(WF-006):SSE 推 step_start/step_end/step_error/done/error。
func (h *Handler) runWorkflowStream(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req RunReq
	_ = c.ShouldBindJSON(&req)
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	run, events, err := h.svc.StartRunStream(c.Request.Context(), id, uid, h.isAdminSafe(c), req)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	// 推 run_id 起始事件(前端据此关联 run)。
	c.SSEvent("run_start", gin.H{"run_id": run.ID, "workflow_id": id})
	c.Writer.Flush()
	c.Stream(func(w io.Writer) bool {
		select {
		case ev, ok := <-events:
			if !ok {
				return false
			}
			c.SSEvent(ev.Type, ev)
			c.Writer.Flush()
			return ev.Type != "done" && ev.Type != "error"
		case <-c.Request.Context().Done():
			return false // 客户端断开,引擎 ctx 取消,停止推送
		}
	})
}

func (h *Handler) getRun(c *gin.Context) {
	runID := c.Param("run_id")
	if runID == "" {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", "missing run_id")
		return
	}
	run, err := h.svc.GetRun(c.Request.Context(), runID)
	if err != nil {
		writeErr(c, err)
		return
	}
	steps, _ := h.svc.ListSteps(c.Request.Context(), runID)
	resp := toRunResp(run)
	// steps 附在响应里(前端 getWorkflowRun 期望 steps 字段)
	type runWithSteps struct {
		RunResp
		Steps []map[string]any `json:"steps"`
	}
	out := runWithSteps{RunResp: resp, Steps: []map[string]any{}}
	for _, st := range steps {
		out.Steps = append(out.Steps, map[string]any{
			"node_id":    st.NodeID,
			"node_type":  string(st.NodeType),
			"step_index": st.StepIndex,
			"status":     string(st.Status),
			"inputs":     st.Inputs,
			"outputs":    st.Outputs,
			"error_msg":  st.ErrorMsg,
		})
	}
	c.JSON(http.StatusOK, out)
}

func (h *Handler) listSteps(c *gin.Context) {
	runID := c.Param("run_id")
	if runID == "" {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", "missing run_id")
		return
	}
	steps, err := h.svc.ListSteps(c.Request.Context(), runID)
	if err != nil {
		writeErr(c, err)
		return
	}
	items := make([]map[string]any, 0, len(steps))
	for _, st := range steps {
		items = append(items, map[string]any{
			"node_id":    st.NodeID,
			"node_type":  string(st.NodeType),
			"step_index": st.StepIndex,
			"status":     string(st.Status),
			"inputs":     st.Inputs,
			"outputs":    st.Outputs,
			"error_msg":  st.ErrorMsg,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// ── 辅助 ─────────────────────────────────────────────────────────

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

func parseID(c *gin.Context, key string) (int64, bool) {
	raw := c.Param(key)
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v <= 0 {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", "invalid "+key+": "+raw)
		return 0, false
	}
	return v, true
}

func writeErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrWorkflowNotFound):
		httpx.WriteError(c, http.StatusNotFound, "workflow_not_found", err.Error())
	case errors.Is(err, ErrVersionNotFound):
		httpx.WriteError(c, http.StatusNotFound, "workflow_version_not_found", err.Error())
	case errors.Is(err, ErrRunNotFound):
		httpx.WriteError(c, http.StatusNotFound, "workflow_run_not_found", err.Error())
	case errors.Is(err, ErrForbidden):
		httpx.WriteError(c, http.StatusForbidden, "forbidden", err.Error())
	case errors.Is(err, ErrInvalidDSL):
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", err.Error())
	case errors.Is(err, ErrNoActiveVersion):
		httpx.WriteError(c, http.StatusBadRequest, "no_active_version", err.Error())
	default:
		httpx.WriteError(c, http.StatusInternalServerError, "internal_error", err.Error())
	}
}
