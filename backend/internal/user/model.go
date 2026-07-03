// Package user 是 Hify 的用户与鉴权域。
// 见 .claude/code-organization.md：单文件按职责拆分；model 仅做 GORM 视图。
package user

import (
	"time"

	"gorm.io/gorm"
)

// Role 是用户角色枚举。MVP 只有 admin / user 两类。
type Role string

const (
	RoleAdmin Role = "admin"
	RoleUser  Role = "user"
)

// User 是 GORM 模型，仅在域内使用，绝不作为 HTTP 响应直接返回。
// password_hash 永远不出域。
type User struct {
	ID           int64          `gorm:"primaryKey"`
	Username     string         `gorm:"size:64;uniqueIndex;not null"`
	PasswordHash string         `gorm:"size:255;not null"`
	Role         Role           `gorm:"size:16;not null;default:user"`
	CreatedAt    time.Time      `gorm:"not null;default:now()"`
	UpdatedAt    time.Time      `gorm:"not null;default:now()"`
	DeletedAt    gorm.DeletedAt `gorm:"index"`
}

// TableName 显式指定表名，避免 GORM 复数化推断不一致。
func (User) TableName() string { return "users" }