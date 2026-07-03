package internal

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	goredis "github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"github.com/lichenglife/Hify/backend/internal/platform/httpx"
	"github.com/lichenglife/Hify/backend/internal/provider"
	"github.com/lichenglife/Hify/backend/internal/user"
)

// registerRoutes 是阶段 0 的路由聚合入口。
// 业务域 Handler 集中在此注册,cmd/server 不直接接触。
func registerRoutes(app *App) {
	app.GET("/api/health", handleHealth(app))

	api := app.Group("/api")
	if app.userSvc != nil {
		user.NewHandler(app.userSvc).Register(api)
	}

	// 模型供应商域:仅 admin。auth + admin 守卫在 router.go(组装根)装配,
	// provider 域本身不 import user(架构矩阵 §12)。
	if app.userSvc != nil && app.providerSvc != nil {
		auth := user.NewHandler(app.userSvc).AuthRequired()
		admin := api.Group("")
		admin.Use(auth, requireAdmin())
		provider.NewHandler(
			app.providerSvc,
			provider.WithUserIDGetter(user.CurrentUserID),
		).Register(admin)
	}
}

// requireAdmin 读取 user.AuthRequired 写入 ctx 的角色,非 admin 返回 403。
// 定义在组装根(internal),可 import user;不放进 platform/middleware(它禁 import user)。
func requireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		role, ok := user.CurrentUserRole(c)
		if !ok || role != user.RoleAdmin {
			httpx.WriteError(c, http.StatusForbidden, "forbidden", "admin only")
			return
		}
		c.Next()
	}
}

func handleHealth(app *App) gin.HandlerFunc {
	return func(c *gin.Context) {
		body := gin.H{
			"status":  "ok",
			"service": "hify-api",
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()

		hc := app.HealthChecks()
		if hc.DB != nil {
			body["db"] = pingDB(ctx, hc.DB)
		} else {
			body["db"] = "unconfigured"
		}
		if hc.Redis != nil {
			body["redis"] = pingRedis(ctx, hc.Redis)
		} else {
			body["redis"] = "unconfigured"
		}
		c.JSON(http.StatusOK, body)
	}
}

func pingDB(ctx context.Context, db *gorm.DB) string {
	sqlDB, err := db.DB()
	if err != nil {
		return "error"
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		return "error"
	}
	return "ok"
}

func pingRedis(ctx context.Context, rdb *goredis.Client) string {
	if err := rdb.Ping(ctx).Err(); err != nil {
		return "error"
	}
	return "ok"
}
