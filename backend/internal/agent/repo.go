package agent

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type repo struct {
	db *gorm.DB
}

func newRepo(db *gorm.DB) *repo { return &repo{db: db} }

// GetByAppID 取 agent 配置(每 app 一条)。不存在返回 ErrConfigNotFound。
func (r *repo) GetByAppID(ctx context.Context, appID int64) (*AgentConfig, error) {
	var c AgentConfig
	if err := r.db.WithContext(ctx).Where("app_id = ?", appID).First(&c).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrConfigNotFound
		}
		return nil, err
	}
	return &c, nil
}

// Upsert 创建或更新 agent 配置(按 app_id upsert)。
func (r *repo) Upsert(ctx context.Context, c *AgentConfig) error {
	return r.db.WithContext(ctx).Save(c).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "app_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"max_iterations", "tool_ids", "dataset_ids", "temperature", "top_p", "updated_at"}),
	}).Error
}
