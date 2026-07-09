package mcp

import "time"

// ── 请求 DTO ─────────────────────────────────────────────────────

// CreateServerReq 新建 MCP server 配置(admin)。
type CreateServerReq struct {
	Name      string    `json:"name" binding:"required,min=3,max=64"`
	Transport Transport `json:"transport" binding:"required,oneof=sse http"`
	URL       string    `json:"url" binding:"required,url"`
	Enabled   *bool     `json:"enabled,omitempty"`
}

// UpdateServerReq 更新 server(name 不可改,全局唯一)。
type UpdateServerReq struct {
	Transport *Transport `json:"transport,omitempty" binding:"omitempty,oneof=sse http"`
	URL       *string    `json:"url,omitempty" binding:"omitempty,url"`
	Enabled   *bool      `json:"enabled,omitempty"`
}

// CallToolReq 调用工具(agent FC 用)。
type CallToolReq struct {
	Arguments map[string]any `json:"arguments"`
}

// ── 响应 DTO ─────────────────────────────────────────────────────

// ServerResp server 对外表示(不含敏感,URL 是配置非密钥)。
type ServerResp struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Transport string    `json:"transport"`
	URL       string    `json:"url"`
	Enabled   bool      `json:"enabled"`
	OwnerID   int64     `json:"owner_id"`
	CreatedAt time.Time `json:"created_at"`
}

// ToolResp 工具对外表示。
type ToolResp struct {
	ID           int64          `json:"id"`
	ServerID     int64          `json:"server_id"`
	ServerName   string         `json:"server_name"`
	Name         string         `json:"name"`
	Description  string         `json:"description"`
	InputSchema  map[string]any `json:"input_schema"`
	Enabled      bool           `json:"enabled"`
	DiscoveredAt time.Time      `json:"discovered_at"`
}

// CallToolResp 工具调用结果。
type CallToolResp struct {
	Result string `json:"result"`
	IsError bool  `json:"is_error"`
}

// ── 列表响应 ─────────────────────────────────────────────────────

type ServerListResp struct {
	Items []ServerResp `json:"items"`
}

type ToolListResp struct {
	Items []ToolResp `json:"items"`
}

// ── 转换 ─────────────────────────────────────────────────────────

func toServerResp(s *MCPServer) ServerResp {
	return ServerResp{
		ID: s.ID, Name: s.Name, Transport: string(s.Transport),
		URL: s.URL, Enabled: s.Enabled, OwnerID: s.OwnerID, CreatedAt: s.CreatedAt,
	}
}

func toToolResp(t *MCPTool, serverName string) ToolResp {
	return ToolResp{
		ID: t.ID, ServerID: t.ServerID, ServerName: serverName,
		Name: t.Name, Description: t.Description, InputSchema: t.InputSchema,
		Enabled: t.Enabled, DiscoveredAt: t.DiscoveredAt,
	}
}
