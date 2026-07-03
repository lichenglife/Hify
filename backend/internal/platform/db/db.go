// Package db 提供 GORM + Postgres 连接初始化。
//
// 单例模式不适合阶段 0 的测试，所以 New 直接返回 *gorm.DB 和 error；
// 调用方（app.go）负责缓存。
package db

import (
	"fmt"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Config 是 DB 连接的必填参数。
type Config struct {
	URL string
}

// New 返回已 ping 成功的 *gorm.DB。
// LogLevel 默认 warn，可通过 GORM logging 配置进一步覆盖。
func New(cfg Config) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(cfg.URL), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return nil, fmt.Errorf("db open: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("db sql: %w", err)
	}
	// 阶段 0 使用保守连接池；可穿越应用层配置按场景微调。
	sqlDB.SetMaxOpenConns(20)
	sqlDB.SetMaxIdleConns(5)
	if err := sqlDB.Ping(); err != nil {
		return nil, fmt.Errorf("db ping: %w", err)
	}
	return db, nil
}