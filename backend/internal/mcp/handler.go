package mcp

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/lichenglife/Hify/backend/internal/platform/httpx"
)

// UserIDGetter 从 gin.Context 取当前登录用户 ID(mcp 域禁 import user)。
type UserIDGetter func(c *gin.Context) (int64, bool)

// Handler 注册 mcp 域路由(admin 组,§2.4 角色权限:工具配置 admin-only)。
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

// Register 在 admin 保护的路由组上注册(server 配置 admin-only;工具发现/调用 admin)。
func (h *Handler) Register(rg *gin.RouterGroup) {
	rg.GET("/mcp-servers", h.listServers)
	rg.POST("/mcp-servers", h.createServer)
	rg.GET("/mcp-servers/:id", h.getServer)
	rg.PATCH("/mcp-servers/:id", h.updateServer)
	rg.DELETE("/mcp-servers/:id", h.deleteServer)
	rg.POST("/mcp-servers/:id/discover", h.discoverTools)
	rg.GET("/mcp-servers/:id/tools", h.listTools)
	rg.PATCH("/mcp-servers/:id/tools/:tool_id", h.toggleTool)
	rg.POST("/mcp-servers/:id/tools/:tool_id/call", h.callTool)
}

// ── servers ──────────────────────────────────────────────────────

func (h *Handler) createServer(c *gin.Context) {
	var req CreateServerReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	srv, err := h.svc.CreateServer(c.Request.Context(), uid, req)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, toServerResp(srv))
}

func (h *Handler) listServers(c *gin.Context) {
	servers, err := h.svc.ListServers(c.Request.Context())
	if err != nil {
		writeErr(c, err)
		return
	}
	items := make([]ServerResp, 0, len(servers))
	for i := range servers {
		items = append(items, toServerResp(&servers[i]))
	}
	c.JSON(http.StatusOK, ServerListResp{Items: items})
}

func (h *Handler) getServer(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	srv, err := h.svc.GetServer(c.Request.Context(), id)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, toServerResp(srv))
}

func (h *Handler) updateServer(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req UpdateServerReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	srv, err := h.svc.UpdateServer(c.Request.Context(), id, req)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, toServerResp(srv))
}

func (h *Handler) deleteServer(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteServer(c.Request.Context(), id); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ── 工具发现 ─────────────────────────────────────────────────────

func (h *Handler) discoverTools(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	tools, err := h.svc.DiscoverTools(c.Request.Context(), id)
	if err != nil {
		writeErr(c, err)
		return
	}
	// 取 server name 填响应。
	srv, _ := h.svc.GetServer(c.Request.Context(), id)
	srvName := ""
	if srv != nil {
		srvName = srv.Name
	}
	items := make([]ToolResp, 0, len(tools))
	for i := range tools {
		items = append(items, toToolResp(&tools[i], srvName))
	}
	c.JSON(http.StatusOK, ToolListResp{Items: items})
}

func (h *Handler) listTools(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	tools, err := h.svc.ListToolsByServer(c.Request.Context(), id)
	if err != nil {
		writeErr(c, err)
		return
	}
	srv, _ := h.svc.GetServer(c.Request.Context(), id)
	srvName := ""
	if srv != nil {
		srvName = srv.Name
	}
	items := make([]ToolResp, 0, len(tools))
	for i := range tools {
		items = append(items, toToolResp(&tools[i], srvName))
	}
	c.JSON(http.StatusOK, ToolListResp{Items: items})
}

func (h *Handler) toggleTool(c *gin.Context) {
	_, ok := parseID(c, "id")
	if !ok {
		return
	}
	toolID, ok := parseID(c, "tool_id")
	if !ok {
		return
	}
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Enabled == nil {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", "enabled required")
		return
	}
	if err := h.svc.ToggleTool(c.Request.Context(), toolID, *req.Enabled); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// callTool 临时调用端点(联调用):验证 mcp-go client -> mock server 调用链路。
// agent FC runner(MVP-AGENT-002)直接调 service.CallTool,不走此端点。
func (h *Handler) callTool(c *gin.Context) {
	_, ok := parseID(c, "id")
	if !ok {
		return
	}
	toolID, ok := parseID(c, "tool_id")
	if !ok {
		return
	}
	var req CallToolReq
	_ = c.ShouldBindJSON(&req) // arguments 可空
	result, isError, err := h.svc.CallTool(c.Request.Context(), toolID, req.Arguments)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, CallToolResp{Result: result, IsError: isError})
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
	case errors.Is(err, ErrServerNotFound):
		httpx.WriteError(c, http.StatusNotFound, "mcp_server_not_found", err.Error())
	case errors.Is(err, ErrToolNotFound):
		httpx.WriteError(c, http.StatusNotFound, "mcp_tool_not_found", err.Error())
	case errors.Is(err, ErrServerUnreachable):
		httpx.WriteError(c, http.StatusServiceUnavailable, "mcp_unreachable", err.Error())
	case errors.Is(err, ErrForbidden):
		httpx.WriteError(c, http.StatusForbidden, "forbidden", err.Error())
	default:
		httpx.WriteError(c, http.StatusInternalServerError, "internal_error", err.Error())
	}
}
