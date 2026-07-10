// Package internal 是 Hify 后端组装根所在包。
package internal

import (
	"context"
	"log/slog"

	"github.com/gin-gonic/gin"
	goredis "github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"github.com/lichenglife/Hify/backend/internal/agent"
	"github.com/lichenglife/Hify/backend/internal/chat"
	"github.com/lichenglife/Hify/backend/internal/mcp"
	"github.com/lichenglife/Hify/backend/internal/platform/config"
	"github.com/lichenglife/Hify/backend/internal/platform/crypto"
	"github.com/lichenglife/Hify/backend/internal/platform/middleware"
	"github.com/lichenglife/Hify/backend/internal/provider"
	"github.com/lichenglife/Hify/backend/internal/rag"
	"github.com/lichenglife/Hify/backend/internal/user"
	"github.com/lichenglife/Hify/backend/internal/workflow"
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
	ragSvc      *rag.Service
	workflowSvc *workflow.Service
	mcpSvc      *mcp.Service
	agentSvc    *agent.Service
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
		// rag 域:依赖 provider(经 EmbeddingModelResolver 接口)+ DB + 上传目录配置。
		ragCfg := rag.Config{UploadDir: deps.Config.UploadDir, MaxSizeMB: deps.Config.MaxUploadSizeMB, ParserURL: deps.Config.ParserURL}
		if ragCfg.UploadDir == "" {
			ragCfg.UploadDir = "data/uploads"
		}
		if ragCfg.MaxSizeMB == 0 {
			ragCfg.MaxSizeMB = 50
		}
		app.ragSvc = rag.NewService(deps.DB, app.providerSvc,
			rag.WithLogger(deps.Logger),
			rag.WithConfig(ragCfg),
		)
		// chat 域:依赖 provider(经 ProviderModelResolver 接口)+ rag(经 Retriever 接口)+ DB。
		// 装配循环:chat 需要 provider,provider 需要 chat+rag 作 ReferenceChecker;
		// 先建 provider(Noop refs)→ rag → chat,最后回填 provider 的 composite refs。
		app.chatSvc = chat.NewService(deps.DB, app.providerSvc,
			chat.WithLogger(deps.Logger),
			chat.WithRetriever(app.ragSvc),
		)
		app.providerSvc.SetReferenceChecker(compositeRefChecker{chat: app.chatSvc, rag: app.ragSvc})

		// workflow 域:依赖 provider(经接口)+ DB。WF-001 CRUD + 版本;WF-002 引擎待接入。
		app.workflowSvc = workflow.NewService(deps.DB,
			workflow.WithLogger(deps.Logger),
			workflow.WithResolver(app.providerSvc),
		)

		// mcp 域:依赖 DB。MCP-001/002 server CRUD + 工具发现 + 调用(mcp-go client)。
		app.mcpSvc = mcp.NewService(deps.DB, mcp.WithLogger(deps.Logger))

		// agent 域:依赖 provider(经接口)+ rag(经接口)+ mcp(经 ToolProvider 适配器)+
		//   chat(经 AppResolver 适配器,拿 app 配置)。FC runner 自研。
		// 装配循环:agent 依赖 chat(AppResolver),chat 依赖 agent(AgentRunner);
		// 先建 chat(上面,agent=nil)-> agent -> chat.SetAgent(agent)。
		app.agentSvc = agent.NewService(deps.DB,
			agent.WithLogger(deps.Logger),
			agent.WithResolver(app.providerSvc),
			agent.WithRetriever(app.ragSvc),
			agent.WithTools(mcpToolAdapter{mcpSvc: app.mcpSvc}),
			agent.WithApps(chatAppAdapter{chatSvc: app.chatSvc}),
		)
		app.chatSvc.SetAgent(app.agentSvc)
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

// compositeRefChecker 聚合 chat + rag 的引用检查,满足 provider.ReferenceChecker。
// provider 删 model 时需同时检查 apps(chat)与 datasets(rag)是否引用。
// 定义在组装根(internal),可 import chat/rag;provider 域通过接口反向询问,不感知此类型。
type compositeRefChecker struct {
	chat *chat.Service
	rag  *rag.Service
}

func (c compositeRefChecker) ModelInUse(ctx context.Context, modelID int64) (bool, error) {
	inUse, err := c.chat.ModelInUse(ctx, modelID)
	if err != nil {
		return false, err
	}
	if inUse {
		return true, nil
	}
	return c.rag.ModelInUse(ctx, modelID)
}

func (c compositeRefChecker) ProviderInUse(ctx context.Context, providerID int64) (bool, error) {
	inUse, err := c.chat.ProviderInUse(ctx, providerID)
	if err != nil {
		return false, err
	}
	if inUse {
		return true, nil
	}
	return c.rag.ProviderInUse(ctx, providerID)
}

// mcpToolAdapter 把 mcp.Service 适配成 agent.ToolProvider(转换 mcp.MCPTool -> agent.MCPTool)。
// 定义在组装根,可 import mcp + agent;两者经适配器解耦,不直接 import 对方。
type mcpToolAdapter struct{ mcpSvc *mcp.Service }

func (a mcpToolAdapter) ListTools(ctx context.Context) ([]agent.MCPTool, error) {
	tools, err := a.mcpSvc.ListTools(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]agent.MCPTool, len(tools))
	for i, t := range tools {
		out[i] = agent.MCPTool{
			ID:          t.ID,
			Name:        t.Name,
			Description: t.Description,
			InputSchema: t.InputSchema,
		}
	}
	return out, nil
}

func (a mcpToolAdapter) CallTool(ctx context.Context, toolID int64, args map[string]any) (string, bool, error) {
	return a.mcpSvc.CallTool(ctx, toolID, args)
}

// chatAppAdapter 把 chat.Service 适配成 agent.AppResolver(转换 chat.agentAppView -> agent.AppForAgent)。
type chatAppAdapter struct{ chatSvc *chat.Service }

func (a chatAppAdapter) GetAppForAgent(ctx context.Context, appID int64) (agent.AppForAgent, error) {
	v, err := a.chatSvc.GetAppForAgent(ctx, appID)
	if err != nil {
		return agent.AppForAgent{}, err
	}
	return agent.AppForAgent{
		ID:              v.ID,
		Type:            v.Type,
		ProviderModelID: v.ProviderModelID,
		SystemPrompt:    v.SystemPrompt,
	}, nil
}