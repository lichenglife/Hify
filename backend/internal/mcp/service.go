package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"
	"gorm.io/gorm"
)

// Service 是 mcp 域核心:server CRUD + 工具发现 + 工具调用。
type Service struct {
	repo   *repo
	logger *slog.Logger
}

// Option 是 NewService 的可选项。
type Option func(*Service)

// WithLogger 注入结构化日志器。
func WithLogger(l *slog.Logger) Option { return func(s *Service) { s.logger = l } }

func NewService(db *gorm.DB, opts ...Option) *Service {
	s := &Service{repo: newRepo(db)}
	for _, o := range opts {
		o(s)
	}
	if s.logger == nil {
		s.logger = slog.Default()
	}
	return s
}

// ── server CRUD(admin)───────────────────────────────────────────

func (s *Service) CreateServer(ctx context.Context, ownerID int64, req CreateServerReq) (*MCPServer, error) {
	srv := &MCPServer{
		Name: req.Name, Transport: req.Transport, URL: req.URL,
		Enabled: true, OwnerID: ownerID,
	}
	if req.Enabled != nil {
		srv.Enabled = *req.Enabled
	}
	if err := s.repo.CreateServer(ctx, srv); err != nil {
		return nil, err
	}
	return srv, nil
}

func (s *Service) GetServer(ctx context.Context, id int64) (*MCPServer, error) {
	return s.repo.GetServerByID(ctx, id)
}

func (s *Service) ListServers(ctx context.Context) ([]MCPServer, error) {
	return s.repo.ListServers(ctx)
}

func (s *Service) UpdateServer(ctx context.Context, id int64, req UpdateServerReq) (*MCPServer, error) {
	fields := map[string]any{}
	if req.Transport != nil {
		fields["transport"] = *req.Transport
	}
	if req.URL != nil {
		fields["url"] = *req.URL
	}
	if req.Enabled != nil {
		fields["enabled"] = *req.Enabled
	}
	if len(fields) == 0 {
		return s.repo.GetServerByID(ctx, id)
	}
	if err := s.repo.UpdateServer(ctx, id, fields); err != nil {
		return nil, err
	}
	return s.repo.GetServerByID(ctx, id)
}

func (s *Service) DeleteServer(ctx context.Context, id int64) error {
	return s.repo.DeleteServer(ctx, id)
}

// ── 工具发现(MCP-002 核心)──────────────────────────────────────

// DiscoverTools 连 MCP server -> ListTools -> 存库(全量替换)。
// 用 mcp-go SSE client;连不上返回 ErrServerUnreachable。
func (s *Service) DiscoverTools(ctx context.Context, serverID int64) ([]MCPTool, error) {
	srv, err := s.repo.GetServerByID(ctx, serverID)
	if err != nil {
		return nil, err
	}
	tools, err := s.discoverFromServer(ctx, srv)
	if err != nil {
		return nil, err
	}
	if err := s.repo.ReplaceTools(ctx, serverID, tools); err != nil {
		return nil, err
	}
	return s.repo.ListToolsByServer(ctx, serverID)
}

// discoverFromServer 连 server 拉工具列表(mcp-go client)。
func (s *Service) discoverFromServer(ctx context.Context, srv *MCPServer) ([]MCPTool, error) {
	c, err := s.dialServer(ctx, srv)
	if err != nil {
		return nil, err
	}
	defer c.Close()

	// MCP 握手:Initialize。
	initReq := mcp.InitializeRequest{}
	initReq.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
	initReq.Params.ClientInfo = mcp.Implementation{Name: "hify-mcp-client", Version: "1.0.0"}
	if _, err := c.Initialize(ctx, initReq); err != nil {
		return nil, fmt.Errorf("%w: initialize: %v", ErrServerUnreachable, err)
	}

	// 列工具。
	listResp, err := c.ListTools(ctx, mcp.ListToolsRequest{})
	if err != nil {
		return nil, fmt.Errorf("%w: list tools: %v", ErrServerUnreachable, err)
	}

	tools := make([]MCPTool, 0, len(listResp.Tools))
	for _, t := range listResp.Tools {
		// InputSchema 转 map(存 JSONB)。
		schemaMap := map[string]any{}
		if len(t.InputSchema.Properties) > 0 || len(t.InputSchema.Required) > 0 {
			if b, err := json.Marshal(t.InputSchema); err == nil {
				_ = json.Unmarshal(b, &schemaMap)
			}
		}
		tools = append(tools, MCPTool{
			Name:         t.Name,
			Description:  t.Description,
			InputSchema:  schemaMap,
			Enabled:      true,
			DiscoveredAt: time.Now(),
		})
	}
	return tools, nil
}

// dialServer 按 transport 创建 mcp-go client(当前支持 sse;http 走 StreamableHTTP)。
func (s *Service) dialServer(ctx context.Context, srv *MCPServer) (*client.Client, error) {
	switch srv.Transport {
	case TransportSSE:
		c, err := client.NewSSEMCPClient(srv.URL)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrServerUnreachable, err)
		}
		// SSE 需先 Start(建立连接)。
		if err := c.Start(ctx); err != nil {
			return nil, fmt.Errorf("%w: start: %v", ErrServerUnreachable, err)
		}
		return c, nil
	case TransportHTTP:
		c, err := client.NewStreamableHttpClient(srv.URL)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrServerUnreachable, err)
		}
		return c, nil
	default:
		return nil, fmt.Errorf("unsupported transport: %s", srv.Transport)
	}
}

// ── 工具调用(agent FC 用)─────────────────────────────────────────

// CallTool 调用工具:查 tool 所属 server -> 连 server -> CallTool -> 取文本结果。
func (s *Service) CallTool(ctx context.Context, toolID int64, args map[string]any) (string, bool, error) {
	tool, err := s.repo.GetToolByID(ctx, toolID)
	if err != nil {
		return "", false, err
	}
	if !tool.Enabled {
		return "", false, fmt.Errorf("tool %s disabled", tool.Name)
	}
	srv, err := s.repo.GetServerByID(ctx, tool.ServerID)
	if err != nil {
		return "", false, err
	}
	if !srv.Enabled {
		return "", false, fmt.Errorf("server %s disabled", srv.Name)
	}

	c, err := s.dialServer(ctx, srv)
	if err != nil {
		return "", false, err
	}
	defer c.Close()

	initReq := mcp.InitializeRequest{}
	initReq.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
	initReq.Params.ClientInfo = mcp.Implementation{Name: "hify-mcp-client", Version: "1.0.0"}
	if _, err := c.Initialize(ctx, initReq); err != nil {
		return "", false, fmt.Errorf("%w: initialize: %v", ErrServerUnreachable, err)
	}

	callReq := mcp.CallToolRequest{}
	callReq.Params.Name = tool.Name
	callReq.Params.Arguments = args
	resp, err := c.CallTool(ctx, callReq)
	if err != nil {
		return "", false, fmt.Errorf("call tool %s: %w", tool.Name, err)
	}
	// 取文本结果(mcp-go Content 可能是 TextContent 等)。
	text := ""
	for _, content := range resp.Content {
		if tc, ok := content.(mcp.TextContent); ok {
			text += tc.Text
		}
	}
	return text, resp.IsError, nil
}

// ── 工具列表(给 agent 用)─────────────────────────────────────────

// ListTools 列所有启用工具(供 agent FC)。
func (s *Service) ListTools(ctx context.Context) ([]MCPTool, error) {
	return s.repo.ListEnabledTools(ctx)
}

// ListToolsByServer 列某 server 的工具(admin UI 用)。
func (s *Service) ListToolsByServer(ctx context.Context, serverID int64) ([]MCPTool, error) {
	return s.repo.ListToolsByServer(ctx, serverID)
}

func (s *Service) ToggleTool(ctx context.Context, toolID int64, enabled bool) error {
	return s.repo.UpdateToolEnabled(ctx, toolID, enabled)
}
