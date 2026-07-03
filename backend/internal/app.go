// Package internal 是 Hify 后端组装根所在包。
package internal

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	goredis "github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"github.com/lichenglife/Hify/backend/internal/chat"
	"github.com/lichenglife/Hify/backend/internal/platform/config"
	"github.com/lichenglife/Hify/backend/internal/platform/crypto"
	"github.com/lichenglife/Hify/backend/internal/platform/middleware"
	"github.com/lichenglife/Hify/backend/internal/provider"
	"github.com/lichenglife/Hify/backend/internal/user"
)

// Deps 是组装根 App 所需的外部依赖集合。
type Deps struct {
	Config config.Config
	Logger *slog.Logger
	DB     *gorm.DB
	Redis  *goredis.Client
}

// App 持有后端运行所需的核心依赖。
type App struct {
	deps        Deps
	*gin.Engine
	userSvc     *user.Service
	providerSvc *provider.Service
	chatSvc     *chat.Service
}

// NewApp 构造一个最小可启动的 App 实例。
func NewApp(deps Deps) *App {
	if deps.Logger == nil {
		deps.Logger = slog.Default()
	}
	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()

	engine.Use(
		middleware.Recover(deps.Logger),
		middleware.RequestID(),
		middleware.CORS(deps.Config.CORSAllowedOrigins),
	)

	app := &App{deps: deps, Engine: engine}

	// 业务域装配:必须在路由注册前完成,且仅在 app.go 注入。
	if deps.DB != nil && deps.Config.JWTSecret != "" {
		app.userSvc = user.NewService(deps.DB, user.Config{
			JWTSecret: deps.Config.JWTSecret,
			JWTTTL:    deps.Config.JWTExpire,
		})
	}
	// provider 域:依赖 DB。需要 master key 才能落库 API Key 密文:
	// 配置了 DB 但缺 LLM_KEY_ENCRYPTION_KEY 时 fail-fast,避免服务起来却无法创建供应商。
	// (health 路由不依赖 provider,NewApp(Deps{}) 仍可用于探活测试。)
	if deps.DB != nil {
		opts := []provider.Option{}
		if deps.Config.LLMKeyEncryptionKey != "" {
			enc, err := crypto.NewService(deps.Config.LLMKeyEncryptionKey)
			if err != nil {
				panic("invalid LLM_KEY_ENCRYPTION_KEY: " + err.Error())
			}
			opts = append(opts, provider.WithKeyEncryptor(enc))
		}
		app.providerSvc = provider.NewService(deps.DB, opts...)
		// chat 域:依赖 provider(经 ProviderModelResolver 接口)+ DB。
		// 装配循环:chat 需要 provider,provider 需要 chat 作 ReferenceChecker;
		// 先建 provider(Noop refs),再建 chat,最后回填 provider 的 refs。
		app.chatSvc = chat.NewService(deps.DB, app.providerSvc,
			chat.WithLogger(deps.Logger),
		)
		app.providerSvc.SetReferenceChecker(app.chatSvc)
	}

	registerRoutes(app)
	return app
}

// UserService 暴露给入口程序(seed admin)使用,业务域之间禁止访问。
func (a *App) UserService() *user.Service { return a.userSvc }

// HealthChecks 提供给路由注册的依赖访问。
func (a *App) HealthChecks() HealthCheckArgs {
	return HealthCheckArgs{DB: a.deps.DB, Redis: a.deps.Redis}
}

// HealthCheckArgs 封装健康检查所需依赖。
type HealthCheckArgs struct {
	DB    *gorm.DB
	Redis *goredis.Client
}