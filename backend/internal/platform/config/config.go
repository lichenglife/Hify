// Package config 负责加载 Hify 后端的运行时配置。
//
// 加载顺序（后者覆盖前者，遵循 12-factor「环境变量优先」）：
//  1. 内置默认值（仅适用于本地开发）；
//  2. YAML 配置文件（默认 configs/config.yaml，可通过 --config / CONFIG_PATH 覆盖）；
//  3. 进程环境变量（非空才覆盖）。
//
// 阶段 0 不引入 Viper：YAML 用 gopkg.in/yaml.v3，环境变量用标准库 os。
// 缺失必填字段在 Load 中返回明确错误，避免业务代码读取 "" 后误启动。
// 配置文件样例见 backend/configs/config.yaml 与 deployments/.env.example，
// 字段含义对照 CLAUDE.md §5。
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Config 是服务启动时持有的配置集合。
// 字段可来自默认值 / YAML 文件 / 环境变量；新增字段时需同步更新
// backend/configs/config.yaml 与 deployments/.env.example。
type Config struct {
	AppEnv             string
	AppHost            string
	AppPort            int
	DatabaseURL        string
	RedisURL           string
	ParserURL          string
	JWTSecret          string
	JWTExpire          time.Duration
	UploadDir          string
	MaxUploadSizeMB    int
	LogLevel           string
	CORSAllowedOrigins []string
	// 初始管理员（仅当用户表为空时使用）。
	InitialAdminUsername string
	InitialAdminPassword string
	// LLMKeyEncryptionKey 是模型供应商 API Key 的 AES-256-GCM master key
	// (64 字符 hex = 32 字节)。缺失时 provider 域无法落库密文。
	LLMKeyEncryptionKey string

	// ConfigPath 实际加载的配置文件路径，仅用于启动日志；空表示未加载文件。
	ConfigPath string
}

// Address 返回 server 监听地址。
func (c Config) Address() string {
	return fmt.Sprintf("%s:%d", c.AppHost, c.AppPort)
}

// fileConfig 是 YAML 文件的解码结构。全部使用指针，以便区分
// 「YAML 未写该字段」(nil，保留上层值) 与 「YAML 写成零值」(覆盖为零值)。
type fileConfig struct {
	AppEnv                *string  `yaml:"app_env"`
	AppHost               *string  `yaml:"app_host"`
	AppPort               *int     `yaml:"app_port"`
	DatabaseURL           *string  `yaml:"database_url"`
	RedisURL              *string  `yaml:"redis_url"`
	ParserURL             *string  `yaml:"parser_url"`
	JWTSecret             *string  `yaml:"jwt_secret"`
	JWTExpireHours        *int     `yaml:"jwt_expire_hours"`
	UploadDir             *string  `yaml:"upload_dir"`
	MaxUploadSize         *int     `yaml:"max_upload_size"`
	LogLevel              *string  `yaml:"log_level"`
	CORSAllowedOrigins    []string `yaml:"cors_allowed_origins"`
	InitialAdminUsername  *string  `yaml:"initial_admin_username"`
	InitialAdminPassword  *string  `yaml:"initial_admin_password"`
	LLMKeyEncryptionKey   *string  `yaml:"llm_key_encryption_key"`
}

// Load 从 path 指定的 YAML 文件 + 环境变量加载配置。
//
//   - path 为空时跳过文件加载，仅用默认值 + 环境变量（保留阶段 0 的纯 env 行为）。
//   - path 指向的文件不存在时不算错误：降级为默认值 + 环境变量，便于纯 env 部署。
//   - 文件存在但解析失败时返回错误，避免带病启动。
//
// 失败时不要 panic，让 cmd/server 决定退出策略。
func Load(path string) (Config, error) {
	cfg := defaults()

	if path != "" {
		raw, err := os.ReadFile(path)
		if err == nil {
			var fc fileConfig
			if uErr := yaml.Unmarshal(raw, &fc); uErr != nil {
				return Config{}, fmt.Errorf("config: parse %q: %w", path, uErr)
			}
			cfg = mergeFile(cfg, fc)
			cfg.ConfigPath = path
		} else if !errors.Is(err, os.ErrNotExist) {
			return Config{}, fmt.Errorf("config: read %q: %w", path, err)
		}
		// 文件不存在：静默降级，依赖默认值 + 环境变量。
	}

	cfg = mergeEnv(cfg)

	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("config: DATABASE_URL is required")
	}
	if cfg.RedisURL == "" {
		return Config{}, errors.New("config: REDIS_URL is required")
	}
	if cfg.JWTSecret == "" && cfg.AppEnv == "production" {
		return Config{}, errors.New("config: JWT_SECRET is required in production")
	}

	return cfg, nil
}

// defaults 返回本地开发用的内置默认值，与 deployments/.env.example 对齐。
func defaults() Config {
	return Config{
		AppEnv:             "development",
		AppHost:            "0.0.0.0",
		AppPort:            8080,
		UploadDir:          "/data/uploads",
		MaxUploadSizeMB:    50,
		LogLevel:           "info",
		JWTExpire:          24 * time.Hour,
		CORSAllowedOrigins: nil,
	}
}

// mergeFile 用 YAML 解码结果覆盖默认值（仅覆盖 YAML 中显式给出的字段）。
func mergeFile(cfg Config, fc fileConfig) Config {
	if fc.AppEnv != nil {
		cfg.AppEnv = *fc.AppEnv
	}
	if fc.AppHost != nil {
		cfg.AppHost = *fc.AppHost
	}
	if fc.AppPort != nil {
		cfg.AppPort = *fc.AppPort
	}
	if fc.DatabaseURL != nil {
		cfg.DatabaseURL = *fc.DatabaseURL
	}
	if fc.RedisURL != nil {
		cfg.RedisURL = *fc.RedisURL
	}
	if fc.ParserURL != nil {
		cfg.ParserURL = *fc.ParserURL
	}
	if fc.JWTSecret != nil {
		cfg.JWTSecret = *fc.JWTSecret
	}
	if fc.JWTExpireHours != nil {
		cfg.JWTExpire = time.Duration(*fc.JWTExpireHours) * time.Hour
	}
	if fc.UploadDir != nil {
		cfg.UploadDir = *fc.UploadDir
	}
	if fc.MaxUploadSize != nil {
		cfg.MaxUploadSizeMB = *fc.MaxUploadSize
	}
	if fc.LogLevel != nil {
		cfg.LogLevel = strings.ToLower(*fc.LogLevel)
	}
	if fc.CORSAllowedOrigins != nil {
		cfg.CORSAllowedOrigins = fc.CORSAllowedOrigins
	}
	if fc.InitialAdminUsername != nil {
		cfg.InitialAdminUsername = *fc.InitialAdminUsername
	}
	if fc.InitialAdminPassword != nil {
		cfg.InitialAdminPassword = *fc.InitialAdminPassword
	}
	if fc.LLMKeyEncryptionKey != nil {
		cfg.LLMKeyEncryptionKey = *fc.LLMKeyEncryptionKey
	}
	return cfg
}

// mergeEnv 用进程环境变量覆盖当前配置；仅当环境变量存在且非空时覆盖，
// 因此空环境变量不会清空 YAML/默认值。
func mergeEnv(cfg Config) Config {
	if v, ok := lookupEnv("APP_ENV"); ok {
		cfg.AppEnv = v
	}
	if v, ok := lookupEnv("APP_HOST"); ok {
		cfg.AppHost = v
	}
	if v, ok := lookupEnv("APP_PORT"); ok {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.AppPort = n
		}
	}
	if v, ok := lookupEnv("DATABASE_URL"); ok {
		cfg.DatabaseURL = v
	}
	if v, ok := lookupEnv("REDIS_URL"); ok {
		cfg.RedisURL = v
	}
	if v, ok := lookupEnv("PARSER_URL"); ok {
		cfg.ParserURL = v
	}
	if v, ok := lookupEnv("JWT_SECRET"); ok {
		cfg.JWTSecret = v
	}
	if v, ok := lookupEnv("JWT_EXPIRE_HOURS"); ok {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.JWTExpire = time.Duration(n) * time.Hour
		}
	}
	if v, ok := lookupEnv("UPLOAD_DIR"); ok {
		cfg.UploadDir = v
	}
	if v, ok := lookupEnv("MAX_UPLOAD_SIZE"); ok {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.MaxUploadSizeMB = n
		}
	}
	if v, ok := lookupEnv("LOG_LEVEL"); ok {
		cfg.LogLevel = strings.ToLower(v)
	}
	if v, ok := lookupEnv("CORS_ALLOWED_ORIGINS"); ok {
		cfg.CORSAllowedOrigins = splitCSV(v)
	}
	if v, ok := lookupEnv("INITIAL_ADMIN_USERNAME"); ok {
		cfg.InitialAdminUsername = v
	}
	if v, ok := lookupEnv("INITIAL_ADMIN_PASSWORD"); ok {
		cfg.InitialAdminPassword = v
	}
	if v, ok := lookupEnv("LLM_KEY_ENCRYPTION_KEY"); ok {
		cfg.LLMKeyEncryptionKey = v
	}
	return cfg
}

// lookupEnv 返回环境变量值；仅当存在且非空时 ok=true。
func lookupEnv(key string) (string, bool) {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return "", false
	}
	return v, true
}

func splitCSV(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
