package provider

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/lichenglife/Hify/backend/internal/platform/httpx"
)

// UserIDGetter 从 gin.Context 取当前登录用户 ID。
// provider 域禁止 import user(架构矩阵 §12),故由 router.go 注入
// user.CurrentUserID 这一适配函数,避免跨域硬依赖。
type UserIDGetter func(c *gin.Context) (int64, bool)

// Handler 注册模型供应商域路由(契约 docs/dev/stage0-api-contracts.md §5)。
//
// 鉴权:本域路由由 router.go 在外层套 user.AuthRequired() + admin 守卫,
// handler 本身不重复鉴权,也不 import 任何鉴权包(保持矩阵合规)。
type Handler struct {
	svc    *Service
	userID UserIDGetter
}

// HandlerOption 是 NewHandler 的可选项。
type HandlerOption func(*Handler)

// WithUserIDGetter 注入当前用户 ID 提取器(router.go 传 user.CurrentUserID)。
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

// Register 在传入的 RouterGroup 上注册路由。调用方负责前缀(/api)与鉴权中间件。
func (h *Handler) Register(rg *gin.RouterGroup) {
	rg.GET("/model-providers", h.listProviders)
	rg.POST("/model-providers", h.createProvider)
	rg.GET("/model-providers/:id", h.getProvider)
	rg.PATCH("/model-providers/:id", h.updateProvider)
	rg.DELETE("/model-providers/:id", h.deleteProvider)

	rg.GET("/model-providers/:id/models", h.listModels)
	rg.POST("/model-providers/:id/models", h.createModel)
	rg.PATCH("/model-providers/:id/models/:model_id", h.updateModel)
	rg.DELETE("/model-providers/:id/models/:model_id", h.deleteModel)

	rg.POST("/model-providers/:id/test", h.testProvider)
}

// ── 供应商 ───────────────────────────────────────────────────────

func (h *Handler) listProviders(c *gin.Context) {
	ps, counts, err := h.svc.ListProviders(c.Request.Context())
	if err != nil {
		writeErr(c, err)
		return
	}
	items := make([]ProviderListItemDTO, 0, len(ps))
	for i := range ps {
		items = append(items, ProviderListItemDTO{
			ID:         ps[i].ID,
			Name:       ps[i].Name,
			Type:       string(ps[i].Type),
			BaseURL:    ps[i].BaseURL,
			APIKeyHint: ps[i].APIKeyHint,
			Enabled:    ps[i].Enabled,
			ModelCount: int(counts[i]),
			CreatedAt:  ps[i].CreatedAt,
		})
	}
	c.JSON(http.StatusOK, ListProvidersResp{Items: items})
}

func (h *Handler) createProvider(c *gin.Context) {
	var req CreateProviderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	uid, ok := h.currentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing authenticated user")
		return
	}
	p, err := h.svc.CreateProvider(c.Request.Context(), uid, req)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, toProviderDTO(p))
}

// currentUserID 取当前用户 ID;未注入 getter 时视为未认证。
func (h *Handler) currentUserID(c *gin.Context) (int64, bool) {
	if h.userID == nil {
		return 0, false
	}
	return h.userID(c)
}

func (h *Handler) getProvider(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	p, ms, err := h.svc.GetProviderDetail(c.Request.Context(), id)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, ProviderDetailDTO{
		ProviderDTO: toProviderDTO(p),
		Models:      toModelDTOs(ms),
	})
}

func (h *Handler) updateProvider(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req UpdateProviderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	p, err := h.svc.UpdateProvider(c.Request.Context(), id, req)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, toProviderDTO(p))
}

func (h *Handler) deleteProvider(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteProvider(c.Request.Context(), id); err != nil {
		writeErr(c, err)
		return
	}
	httpx.AbortWithoutBody(c, http.StatusNoContent)
}

// ── model ────────────────────────────────────────────────────────

func (h *Handler) listModels(c *gin.Context) {
	pid, ok := parseID(c, "id")
	if !ok {
		return
	}
	ms, err := h.svc.ListModels(c.Request.Context(), pid)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, ListModelsResp{Items: toModelDTOs(ms)})
}

func (h *Handler) createModel(c *gin.Context) {
	pid, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req CreateModelReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	m, err := h.svc.CreateModel(c.Request.Context(), pid, req)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, toModelDTO(m))
}

func (h *Handler) updateModel(c *gin.Context) {
	pid, ok := parseID(c, "id")
	if !ok {
		return
	}
	mid, ok := parseID(c, "model_id")
	if !ok {
		return
	}
	var req UpdateModelReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	m, err := h.svc.UpdateModel(c.Request.Context(), pid, mid, req)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, toModelDTO(m))
}

func (h *Handler) deleteModel(c *gin.Context) {
	pid, ok := parseID(c, "id")
	if !ok {
		return
	}
	mid, ok := parseID(c, "model_id")
	if !ok {
		return
	}
	if err := h.svc.DeleteModel(c.Request.Context(), pid, mid); err != nil {
		writeErr(c, err)
		return
	}
	httpx.AbortWithoutBody(c, http.StatusNoContent)
}

// ── 连通性测试 (契约 §5.7) ───────────────────────────────────────

// testProvider 调用 Service.TestProvider。
// 响应恒为 200,body 为 {ok, latency_ms} 或 {ok:false, error:{code,message}};
// 仅平台级错误(provider 不存在/disabled/未认证/非 admin)走错误状态码。
func (h *Handler) testProvider(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	res, err := h.svc.TestProvider(c.Request.Context(), id)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp := TestResultResp{OK: res.OK, LatencyMS: res.LatencyMS}
	if !res.OK {
		resp.Error = &TestResultError{Code: res.ErrorCode, Message: res.ErrorMessage}
	}
	c.JSON(http.StatusOK, resp)
}

// ── 辅助 ─────────────────────────────────────────────────────────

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

// writeErr 把域 sentinel 错误映射为统一错误响应。
// errors.Is 链式匹配,不靠字符串(.claude/code-organization.md §5)。
func writeErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrProviderNotFound), errors.Is(err, ErrModelNotFound):
		code := "provider_not_found"
		if errors.Is(err, ErrModelNotFound) {
			code = "model_not_found"
		}
		httpx.WriteError(c, http.StatusNotFound, code, err.Error())
	case errors.Is(err, ErrProviderNameConflict), errors.Is(err, ErrModelConflict):
		httpx.WriteError(c, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, ErrProviderInUse):
		httpx.WriteError(c, http.StatusConflict, "provider_in_use", err.Error())
	case errors.Is(err, ErrModelInUse):
		httpx.WriteError(c, http.StatusConflict, "model_in_use", err.Error())
	case errors.Is(err, ErrInvalidProviderType),
		errors.Is(err, ErrInvalidCapability),
		errors.Is(err, ErrEmbeddingDimRequired):
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", err.Error())
	case errors.Is(err, ErrProviderDisabled):
		httpx.WriteError(c, http.StatusForbidden, "provider_disabled", err.Error())
	case errors.Is(err, ErrUnsupportedProviderType):
		httpx.WriteError(c, http.StatusBadRequest, "unsupported_provider_type", err.Error())
	case errors.Is(err, ErrEncryptionUnavailable):
		httpx.WriteError(c, http.StatusServiceUnavailable, "encryption_unavailable", err.Error())
	case errors.Is(err, ErrDefaultToggleFailed):
		httpx.WriteError(c, http.StatusConflict, "conflict", err.Error())
	default:
		httpx.WriteError(c, http.StatusInternalServerError, "internal_error", err.Error())
	}
}
