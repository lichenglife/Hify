// Package mcp 是 Hify 的 MCP 工具接入域。
//
// 职责(见 .claude/code-organization.md 与 docs/dev/mcp-module-design.md):
//   - 管理 mcp_servers(连接配置)+ mcp_tools(发现的工具缓存)两张表(§11 归 mcp 域)。
//   - 经 mcp-go client 连外部 MCP server,发现工具存库;调用工具转发给 server。
//   - 对 agent 域暴露 ToolProvider 接口(ListForAgent / CallTool),app.go 注入。
//
// 边界(.claude/architecture.md §12 import 矩阵):
//   - 可 import platform ✅、llm ✅(Tool 类型复用 llm.Tool?此处自定义 Tool)
//   - user ❌(经 UserIDGetter 接口,router.go 注入)
//   - chat/agent/rag/workflow ❌(平级不互调;agent 经接口调 mcp)
package mcp

import (
	"time"

	"gorm.io/gorm"
)

// Transport MCP 传输类型枚举(与迁移 000008 chk_mcp_servers_transport 一一对应)。
type Transport string

const (
	TransportSSE  Transport = "sse"
	TransportHTTP Transport = "http"
)

// MCPServer 是 mcp_servers 表的 GORM 模型。业务主表,软删除。admin 管理。
type MCPServer struct {
	ID        int64          `gorm:"primaryKey"`
	Name      string         `gorm:"size:64;not null"`
	Transport Transport      `gorm:"size:16;not null;default:'sse'"`
	URL       string         `gorm:"column:url;size:512;not null"`
	Enabled   bool           `gorm:"not null;default:true"`
	OwnerID   int64          `gorm:"column:owner_id;not null"`
	CreatedAt time.Time      `gorm:"not null;default:now()"`
	UpdatedAt time.Time      `gorm:"not null;default:now()"`
	DeletedAt gorm.DeletedAt `gorm:"index"`
}

func (MCPServer) TableName() string { return "mcp_servers" }

// MCPTool 是 mcp_tools 表的 GORM 模型。从 server 发现的工具缓存。硬删 + CASCADE。
type MCPTool struct {
	ID           int64     `gorm:"primaryKey"`
	ServerID     int64     `gorm:"column:server_id;not null"`
	Name         string    `gorm:"size:128;not null"`
	Description  string    `gorm:"not null;default:''"`
	InputSchema  map[string]any `gorm:"serializer:json;column:input_schema;not null;default:'{}'"`
	Enabled      bool      `gorm:"not null;default:true"`
	DiscoveredAt time.Time `gorm:"column:discovered_at;not null;default:now()"`
}

func (MCPTool) TableName() string { return "mcp_tools" }
