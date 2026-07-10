package agent

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/lichenglife/Hify/backend/internal/platform/httpx"
)

// UserIDGetter 从 gin.Context 取当前登录用户 ID(agent 域禁 import user)。
type UserIDGetter func(c *gin.Context) (int64, bool)

// Handler 注册 agent 域路由(agent 配置 admin-only)。
type Handler struct {
	svc    *Service
	userID UserIDGetter
}

// HandlerOption 是 NewHandler 的可选项。
type HandlerOption func(*Handler)

// WithUserIDGetter 注入当前用户 ID 提取器。
func WithUserIDGetter(fn UserIDGetter) HandlerOption {
	return func(h *Handler) { h.userID = fn }
}

func NewHandler(svc *Service, opts ...HandlerOption) *Handler {
	h := &Handler{svc: svc}
	for _, o := range opts {
		o(h)
	}
	return h
}

// Register 在 admin 保护的路由组上注册(agent 配置 admin-only)。
func (h *Handler) Register(rg *gin.RouterGroup) {
	rg.GET("/apps/:id/agent-config", h.getConfig)
	rg.PUT("/apps/:id/agent-config", h.upsertConfig)
}

func (h *Handler) getConfig(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	resp, err := h.svc.GetConfig(c.Request.Context(), id)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *Handler) upsertConfig(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req UpsertConfigReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	cfg, err := h.svc.UpsertConfig(c.Request.Context(), id, req)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, toConfigResp(cfg))
}

// ── 辅助 ─────────────────────────────────────────────────────────

func (h *Handler) currentUserID(c *gin.Context) (int64, bool) {
	if h.userID == nil {
		return 0, false
	}
	return h.userID(c)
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
	case errors.Is(err, ErrConfigNotFound):
		httpx.WriteError(c, http.StatusNotFound, "agent_config_not_found", err.Error())
	case errors.Is(err, ErrAppNotAgent):
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", err.Error())
	default:
		httpx.WriteError(c, http.StatusInternalServerError, "internal_error", err.Error())
	}
}
