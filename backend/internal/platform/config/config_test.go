package config

import (
	"os"
	"testing"
)

func TestLoadRequiresDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("REDIS_URL", "redis://localhost:6379")
	if _, err := Load(""); err == nil {
		t.Fatalf("expected error when DATABASE_URL missing")
	}
}

func TestLoadRequiresRedisURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://hify:hify@localhost:5432/hify?sslmode=disable")
	t.Setenv("REDIS_URL", "")
	if _, err := Load(""); err == nil {
		t.Fatalf("expected error when REDIS_URL missing")
	}
}

func TestLoadAppliesDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://hify:hify@localhost:5432/hify?sslmode=disable")
	t.Setenv("REDIS_URL", "redis://localhost:6379")
	t.Setenv("APP_PORT", "")
	t.Setenv("APP_HOST", "")
	t.Setenv("JWT_SECRET", "dev-secret")
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.AppPort != 8080 {
		t.Fatalf("AppPort = %d, want 8080", cfg.AppPort)
	}
	if cfg.AppHost != "0.0.0.0" {
		t.Fatalf("AppHost = %q, want 0.0.0.0", cfg.AppHost)
	}
	if cfg.LogLevel != "info" {
		t.Fatalf("LogLevel = %q, want info", cfg.LogLevel)
	}
}

func TestLoadRequiresJWTSecretInProduction(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("DATABASE_URL", "postgres://hify:hify@localhost:5432/hify?sslmode=disable")
	t.Setenv("REDIS_URL", "redis://localhost:6379")
	t.Setenv("JWT_SECRET", "")
	if _, err := Load(""); err == nil {
		t.Fatalf("expected error when JWT_SECRET missing in production")
	}
}

// TestLoadFromYAMLAndEnvOverride 验证：YAML 提供基础值，环境变量非空时覆盖 YAML。
func TestLoadFromYAMLAndEnvOverride(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/config.yaml"
	content := "database_url: postgres://from-yaml:5432/hify\n" +
		"redis_url: redis://from-yaml:6379\n" +
		"app_port: 9090\n" +
		"jwt_secret: yaml-secret\n" +
		"cors_allowed_origins:\n  - http://localhost:3000\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}

	// 环境变量覆盖 app_port 与 database_url。
	t.Setenv("APP_PORT", "7070")
	t.Setenv("DATABASE_URL", "postgres://from-env:5432/hify")
	// 清空可能残留的同名 env，确保未设置的字段走 YAML。
	t.Setenv("REDIS_URL", "")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.AppPort != 7070 {
		t.Fatalf("AppPort = %d, want 7070 (env override)", cfg.AppPort)
	}
	if cfg.DatabaseURL != "postgres://from-env:5432/hify" {
		t.Fatalf("DatabaseURL = %q, want env override", cfg.DatabaseURL)
	}
	if cfg.RedisURL != "redis://from-yaml:6379" {
		t.Fatalf("RedisURL = %q, want yaml value", cfg.RedisURL)
	}
	if cfg.JWTSecret != "yaml-secret" {
		t.Fatalf("JWTSecret = %q, want yaml value", cfg.JWTSecret)
	}
	if len(cfg.CORSAllowedOrigins) != 1 || cfg.CORSAllowedOrigins[0] != "http://localhost:3000" {
		t.Fatalf("CORS = %v, want [http://localhost:3000]", cfg.CORSAllowedOrigins)
	}
	if cfg.ConfigPath != path {
		t.Fatalf("ConfigPath = %q, want %q", cfg.ConfigPath, path)
	}
}

// TestLoadMissingFileDegrades 验证：默认路径文件不存在时降级为默认值 + env，不报错。
func TestLoadMissingFileDegrades(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://hify:hify@localhost:5432/hify?sslmode=disable")
	t.Setenv("REDIS_URL", "redis://localhost:6379")
	cfg, err := Load("/nonexistent/config.yaml")
	if err != nil {
		t.Fatalf("Load missing file: %v", err)
	}
	if cfg.ConfigPath != "" {
		t.Fatalf("ConfigPath = %q, want empty when file missing", cfg.ConfigPath)
	}
}
