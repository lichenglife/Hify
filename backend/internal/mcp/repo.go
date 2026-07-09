package mcp

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

type repo struct {
	db *gorm.DB
}

func newRepo(db *gorm.DB) *repo { return &repo{db: db} }

// ── mcp_servers ──────────────────────────────────────────────────

func (r *repo) CreateServer(ctx context.Context, s *MCPServer) error {
	return r.db.WithContext(ctx).Create(s).Error
}

func (r *repo) GetServerByID(ctx context.Context, id int64) (*MCPServer, error) {
	var s MCPServer
	if err := r.db.WithContext(ctx).First(&s, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrServerNotFound
		}
		return nil, err
	}
	return &s, nil
}

func (r *repo) GetServerByName(ctx context.Context, name string) (*MCPServer, error) {
	var s MCPServer
	if err := r.db.WithContext(ctx).Where("name = ?", name).First(&s).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrServerNotFound
		}
		return nil, err
	}
	return &s, nil
}

func (r *repo) ListServers(ctx context.Context) ([]MCPServer, error) {
	var ss []MCPServer
	err := r.db.WithContext(ctx).
		Where("deleted_at IS NULL").
		Order("created_at DESC, id DESC").
		Find(&ss).Error
	return ss, err
}

func (r *repo) ListEnabledServers(ctx context.Context) ([]MCPServer, error) {
	var ss []MCPServer
	err := r.db.WithContext(ctx).
		Where("deleted_at IS NULL AND enabled = ?", true).
		Find(&ss).Error
	return ss, err
}

func (r *repo) UpdateServer(ctx context.Context, id int64, fields map[string]any) error {
	res := r.db.WithContext(ctx).Model(&MCPServer{}).Where("id = ?", id).Updates(fields)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrServerNotFound
	}
	return nil
}

func (r *repo) DeleteServer(ctx context.Context, id int64) error {
	res := r.db.WithContext(ctx).Delete(&MCPServer{}, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrServerNotFound
	}
	return nil
}

// ── mcp_tools ────────────────────────────────────────────────────

func (r *repo) ListToolsByServer(ctx context.Context, serverID int64) ([]MCPTool, error) {
	var ts []MCPTool
	err := r.db.WithContext(ctx).
		Where("server_id = ?", serverID).
		Order("name ASC").
		Find(&ts).Error
	return ts, err
}

// ListEnabledTools 列所有启用 server 下的启用工具(供 agent FC 用)。
func (r *repo) ListEnabledTools(ctx context.Context) ([]MCPTool, error) {
	var ts []MCPTool
	err := r.db.WithContext(ctx).
		Joins("JOIN mcp_servers ON mcp_servers.id = mcp_tools.server_id").
		Where("mcp_servers.deleted_at IS NULL AND mcp_servers.enabled = ? AND mcp_tools.enabled = ?", true, true).
		Find(&ts).Error
	return ts, err
}

func (r *repo) GetToolByID(ctx context.Context, id int64) (*MCPTool, error) {
	var t MCPTool
	if err := r.db.WithContext(ctx).First(&t, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrToolNotFound
		}
		return nil, err
	}
	return &t, nil
}

// ReplaceTools 事务:删 server 下所有工具 + 批量插(重新发现用)。
func (r *repo) ReplaceTools(ctx context.Context, serverID int64, tools []MCPTool) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("server_id = ?", serverID).Delete(&MCPTool{}).Error; err != nil {
			return err
		}
		if len(tools) == 0 {
			return nil
		}
		for i := range tools {
			tools[i].ServerID = serverID
		}
		return tx.Create(&tools).Error
	})
}

func (r *repo) UpdateToolEnabled(ctx context.Context, id int64, enabled bool) error {
	res := r.db.WithContext(ctx).Model(&MCPTool{}).Where("id = ?", id).Update("enabled", enabled)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrToolNotFound
	}
	return nil
}
