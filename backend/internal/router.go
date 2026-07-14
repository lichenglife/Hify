package internal

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	goredis "github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"github.com/lichenglife/Hify/backend/internal/agent"
	"github.com/lichenglife/Hify/backend/internal/chat"
	"github.com/lichenglife/Hify/backend/internal/mcp"
	"github.com/lichenglife/Hify/backend/internal/platform/httpx"
	"github.com/lichenglife/Hify/backend/internal/provider"
	"github.com/lichenglife/Hify/backend/internal/rag"
	"github.com/lichenglife/Hify/backend/internal/user"
	"github.com/lichenglife/Hify/backend/internal/workflow"
)

// registerRoutes 是阶段 0 的路由聚合入口。
// 业务域 Handler 集中在此注册,cmd/server 不直接接触。
func registerRoutes(app *App) {
	app.GET("/api/health", handleHealth(app))

	api := app.Group("/api")
	if app.userSvc != nil {
		user.NewHandler(app.userSvc).Register(api)
		auth := user.NewHandler(app.userSvc).AuthRequired()

		// admin 组:auth + requireAdmin(组装根可 import user,守卫不放 platform/middleware)。
		admin := api.Group("")
		admin.Use(auth, requireAdmin())

		// user 域:用户管理(admin)。
		user.NewHandler(app.userSvc).RegisterAdmin(admin)

		// 模型供应商域:仅 admin。provider 域本身不 import user(架构矩阵 §12)。
		if app.providerSvc != nil {
			provider.NewHandler(
				app.providerSvc,
				provider.WithUserIDGetter(user.CurrentUserID),
			).Register(admin)
		}

		// mcp 域:server 配置 + 工具发现 admin-only(§2.4 角色权限:工具配置 admin)。
		if app.mcpSvc != nil {
			mcp.NewHandler(app.mcpSvc,
				mcp.WithUserIDGetter(user.CurrentUserID),
			).Register(admin)
		}

		// agent 域:agent 配置 admin-only(app.type=agent 的配置)。
		if app.agentSvc != nil {
			agent.NewHandler(app.agentSvc,
				agent.WithUserIDGetter(user.CurrentUserID),
			).Register(admin)
		}

		// chat 域:POST /apps 仅 admin;GET /apps、conversations、messages、stream 为 auth。
		if app.chatSvc != nil {
			ch := chat.NewHandler(app.chatSvc,
				chat.WithUserIDGetter(user.CurrentUserID),
				chat.WithIsAdmin(func(c *gin.Context) bool {
					role, ok := user.CurrentUserRole(c)
					return ok && role == user.RoleAdmin
				}),
			)
			authGroup := api.Group("")
			authGroup.Use(auth)
			ch.Register(authGroup)
			ch.RegisterAdmin(admin)

			// rag 域:datasets/documents 全 auth(创建/上传/删除 owner 或 admin)。
			if app.ragSvc != nil {
				rh := rag.NewHandler(app.ragSvc,
					rag.WithUserIDGetter(user.CurrentUserID),
					rag.WithIsAdmin(func(c *gin.Context) bool {
						role, ok := user.CurrentUserRole(c)
						return ok && role == user.RoleAdmin
					}),
				)
				rh.Register(authGroup)
			}

			// workflow 域:CRUD + 版本 + 运行,全 auth(owner/admin 权限在 service 校验)。
			if app.workflowSvc != nil {
				wh := workflow.NewHandler(app.workflowSvc,
					workflow.WithUserIDGetter(user.CurrentUserID),
					workflow.WithIsAdmin(func(c *gin.Context) bool {
						role, ok := user.CurrentUserRole(c)
						return ok && role == user.RoleAdmin
					}),
				)
				wh.Register(authGroup)
			}

			// 仪表盘:跨域统计(apps/datasets/conversations/tokens/providers)。
			// 组装根可访问各域 service,不新增域。
			authGroup.GET("/system/metrics", handleSystemMetrics(app))
			authGroup.GET("/conversations/recent", handleRecentConversations(app))
		}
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

// handleSystemMetrics 仪表盘统计(跨域:apps/datasets/conversations/tokens/providers)。
// admin 见全局;普通用户只统计自己的会话/token(apps/datasets 仍全局可见,§2.4 内部信任)。
func handleSystemMetrics(app *App) gin.HandlerFunc {
	return func(c *gin.Context) {
		uid, ok := user.CurrentUserID(c)
		if !ok {
			httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing user")
			return
		}
		role, _ := user.CurrentUserRole(c)
		isAdmin := role == user.RoleAdmin

		ctx := c.Request.Context()
		var apps, datasets, activeProviders int64
		// apps(chat 域)
		if app.chatSvc != nil {
			list, _ := app.chatSvc.ListApps(ctx, nil, uid, isAdmin)
			apps = int64(len(list))
		}
		// datasets(rag 域)
		if app.ragSvc != nil {
			list, _ := app.ragSvc.ListDatasets(ctx)
			datasets = int64(len(list))
		}
		// active providers(provider 域)
		if app.providerSvc != nil {
			prov, _, _ := app.providerSvc.ListProviders(ctx)
			for _, p := range prov {
				if p.Enabled {
					activeProviders++
				}
			}
		}
		// 会话统计(今日 + 总数)+ 今日 token(chat 域)
		var convsToday, convsTotal, tokensToday int64
		if app.chatSvc != nil {
			convsToday, _ = app.chatSvc.CountTodayConversations(ctx, uid, isAdmin)
			convsTotal, _ = app.chatSvc.CountConversations(ctx, uid, isAdmin)
			tokensToday, _ = app.chatSvc.SumTodayTokens(ctx, uid, isAdmin)
		}
		c.JSON(http.StatusOK, gin.H{
			"apps":                 apps,
			"datasets":             datasets,
			"conversations_today":  convsToday,
			"conversations_total":  convsTotal,
			"tokens_today":         tokensToday,
			"active_providers":     activeProviders,
		})
	}
}

// handleRecentConversations 最近会话(仪表盘"最近会话"列表)。
// admin 全部;普通用户自己的。倒序 10 条。
func handleRecentConversations(app *App) gin.HandlerFunc {
	return func(c *gin.Context) {
		uid, ok := user.CurrentUserID(c)
		if !ok {
			httpx.WriteError(c, http.StatusUnauthorized, "unauthorized", "missing user")
			return
		}
		role, _ := user.CurrentUserRole(c)
		isAdmin := role == user.RoleAdmin
		if app.chatSvc == nil {
			c.JSON(http.StatusOK, gin.H{"items": []any{}})
			return
		}
		cs, err := app.chatSvc.RecentConversations(c.Request.Context(), uid, isAdmin, 10)
		if err != nil {
			httpx.WriteError(c, http.StatusInternalServerError, "internal_error", err.Error())
			return
		}
		items := make([]chat.ConversationResp, 0, len(cs))
		for i := range cs {
			items = append(items, chat.ToConversationResp(&cs[i]))
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}
