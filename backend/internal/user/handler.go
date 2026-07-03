package user

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/lichenglife/Hify/backend/internal/platform/httpx"
)

// Handler 注册用户域路由（登录 + 当前用户）。
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Register 在传入的 RouterGroup 上注册路由。
// 调用方负责把 /api 前缀传入。
func (h *Handler) Register(rg *gin.RouterGroup) {
	rg.POST("/auth/login", h.login)
	rg.GET("/me", h.AuthRequired(), h.me)
}

func (h *Handler) login(c *gin.Context) {
	var req LoginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	token, u, err := h.svc.Login(c.Request.Context(), req.Username, req.Password)
	if err != nil {
		if errors.Is(err, ErrInvalidCredential) {
			httpx.WriteError(c, http.StatusUnauthorized, "invalid_credentials", "username or password incorrect")
			return
		}
		httpx.WriteError(c, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}
	c.JSON(http.StatusOK, LoginResp{
		AccessToken: token,
		TokenType:   "Bearer",
		ExpiresIn:   int64(h.svc.TokenTTL().Seconds()),
		User:        toUserDTO(u),
	})
}

func (h *Handler) me(c *gin.Context) {
	uid, ok := CurrentUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "not authenticated")
		return
	}
	u, err := h.svc.GetByID(c.Request.Context(), uid)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "user no longer exists")
			return
		}
		httpx.WriteError(c, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}
	c.JSON(http.StatusOK, toUserDTO(u))
}

// ── 认证 middleware ──────────────────────────────────────

const (
	ctxKeyUserID = "hify.user_id"
	ctxKeyRole   = "hify.user_role"
)

// AuthRequired 是基于 service 的认证 middleware。
// 失败统一返回 401 unauthorized。
func (h *Handler) AuthRequired() gin.HandlerFunc {
	return func(c *gin.Context) {
		token := extractBearer(c.GetHeader("Authorization"))
		if token == "" {
			httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing bearer token")
			return
		}
		claims, err := h.svc.VerifyToken(c.Request.Context(), token)
		if err != nil {
			httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "invalid or expired token")
			return
		}
		c.Set(ctxKeyUserID, claims.UserID)
		c.Set(ctxKeyRole, string(claims.Role))
		c.Next()
	}
}

// CurrentUserID 从 gin.Context 取出当前用户 ID。
func CurrentUserID(c *gin.Context) (int64, bool) {
	v, ok := c.Get(ctxKeyUserID)
	if !ok {
		return 0, false
	}
	id, ok := v.(int64)
	return id, ok
}

// CurrentUserRole 从 gin.Context 取出当前角色。
func CurrentUserRole(c *gin.Context) (Role, bool) {
	v, ok := c.Get(ctxKeyRole)
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	if !ok {
		return "", false
	}
	return Role(s), true
}

func extractBearer(h string) string {
	if h == "" {
		return ""
	}
	const prefix = "Bearer "
	if !strings.HasPrefix(h, prefix) {
		return ""
	}
	return strings.TrimSpace(h[len(prefix):])
}