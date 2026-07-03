// Package main 是 Hify API/SSE 服务入口。
// .claude/architecture.md：cmd 仅放启动装配，无业务逻辑。
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"github.com/lichenglife/Hify/backend/internal"
	"github.com/lichenglife/Hify/backend/internal/platform/config"
	"github.com/lichenglife/Hify/backend/internal/platform/db"
	"github.com/lichenglife/Hify/backend/internal/platform/logger"
	"github.com/lichenglife/Hify/backend/internal/platform/redis"
)

func main() {
	// 配置文件路径：--config 标志 > CONFIG_PATH 环境变量 > 默认 configs/config.yaml。
	// 文件不存在时 config.Load 会静默降级为「默认值 + 环境变量」，便于纯 env 部署。
	defaultConfigPath := os.Getenv("CONFIG_PATH")
	if defaultConfigPath == "" {
		defaultConfigPath = "configs/config.yaml"
	}
	configPath := flag.String("config", defaultConfigPath, "path to config.yaml (env: CONFIG_PATH)")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		slog.Error("load config failed", "error", err)
		os.Exit(1)
	}

	log := logger.New(logger.Options{
		Level: cfg.LogLevel,
		JSON:  cfg.AppEnv != "development",
	})

	if cfg.ConfigPath != "" {
		log.Info("config loaded", "file", cfg.ConfigPath, "env", cfg.AppEnv)
	} else {
		log.Info("config loaded from env (no config file)", "env", cfg.AppEnv)
	}

	var dbConn *gorm.DB
	if cfg.DatabaseURL != "" {
		d, err := db.New(db.Config{URL: cfg.DatabaseURL})
		if err != nil {
			log.Warn("db init failed, running without db", "error", err)
		} else {
			dbConn = d
			log.Info("db connected")
		}
	}

	var rdb *goredis.Client
	if cfg.RedisURL != "" {
		r, err := redis.New(redis.Config{URL: cfg.RedisURL})
		if err != nil {
			log.Warn("redis init failed, running without redis", "error", err)
		} else {
			rdb = r
			log.Info("redis connected")
		}
	}

	app := internal.NewApp(internal.Deps{
		Config: cfg,
		Logger: log,
		DB:     dbConn,
		Redis:  rdb,
	})

	// Seed initial admin（仅当环境变量存在且用户表为空时执行）。
	if dbConn != nil && cfg.InitialAdminUsername != "" && cfg.InitialAdminPassword != "" {
		svc := app.UserService()
		if svc != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			if err := svc.EnsureInitialAdmin(ctx, cfg.InitialAdminUsername, cfg.InitialAdminPassword); err != nil {
				log.Warn("seed admin skipped or failed", "error", err)
			}
			cancel()
		}
	}

	server := &http.Server{
		Addr:              cfg.Address(),
		Handler:           app.Engine,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		log.Info("hify server listening", "addr", cfg.Address(), "env", cfg.AppEnv)
		errCh <- server.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		log.Info("hify server shutting down")
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("hify server exited", "error", err)
			os.Exit(1)
		}
		return
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Error("hify server shutdown", "error", err)
		os.Exit(1)
	}
}