package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// repo 是域内私有数据访问层,只做 CRUD + 简单查询,不含业务规则。
type repo struct {
	db *gorm.DB
}

func newRepo(db *gorm.DB) *repo { return &repo{db: db} }

// WithTx 让 service 控制事务边界(切换默认 model 时跨行改写)。
func (r *repo) WithTx(tx *gorm.DB) *repo { return &repo{db: tx} }

// ── model_providers ──────────────────────────────────────────────

func (r *repo) CreateProvider(ctx context.Context, p *Provider) error {
	if err := r.db.WithContext(ctx).Create(p).Error; err != nil {
		return translateDBError(err)
	}
	return nil
}

func (r *repo) GetProviderByID(ctx context.Context, id int64) (*Provider, error) {
	var p Provider
	if err := r.db.WithContext(ctx).First(&p, id).Error; err != nil {
		return nil, translateDBError(err)
	}
	return &p, nil
}

func (r *repo) GetProviderByName(ctx context.Context, name string) (*Provider, error) {
	var p Provider
	if err := r.db.WithContext(ctx).Where("name = ?", name).First(&p).Error; err != nil {
		return nil, translateDBError(err)
	}
	return &p, nil
}

// ListProviders 分页列出未软删的供应商,按 owner + 时间倒序。
// limit 上限 100,防止无界查询。
func (r *repo) ListProviders(ctx context.Context, limit int) ([]Provider, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	var ps []Provider
	err := r.db.WithContext(ctx).
		Where("deleted_at IS NULL").
		Order("owner_id, created_at DESC, id DESC").
		Limit(limit).
		Find(&ps).Error
	return ps, err
}

func (r *repo) UpdateProvider(ctx context.Context, p *Provider) error {
	if err := r.db.WithContext(ctx).Model(&Provider{}).
		Where("id = ?", p.ID).
		Updates(map[string]any{
			"base_url":           p.BaseURL,
			"api_key_ciphertext": p.APIKeyCiphertext,
			"api_key_hint":       p.APIKeyHint,
			"enabled":            p.Enabled,
			"updated_at":         gorm.Expr("now()"),
		}).Error; err != nil {
		return translateDBError(err)
	}
	return nil
}

// SoftDeleteProvider 软删除(GORM DeletedAt)。name 全局唯一索引仍占用。
func (r *repo) SoftDeleteProvider(ctx context.Context, id int64) error {
	res := r.db.WithContext(ctx).Delete(&Provider{}, id)
	if res.Error != nil {
		return translateDBError(res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrProviderNotFound
	}
	return nil
}

// CountModelsByProvider 用于列表项的 model_count。
func (r *repo) CountModelsByProvider(ctx context.Context, providerID int64) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&ProviderModel{}).
		Where("provider_id = ?", providerID).Count(&n).Error
	return n, err
}

// ── provider_models ──────────────────────────────────────────────

func (r *repo) CreateModel(ctx context.Context, m *ProviderModel) error {
	if err := r.db.WithContext(ctx).Create(m).Error; err != nil {
		return translateDBError(err)
	}
	return nil
}

func (r *repo) GetModelByID(ctx context.Context, id int64) (*ProviderModel, error) {
	var m ProviderModel
	if err := r.db.WithContext(ctx).First(&m, id).Error; err != nil {
		return nil, translateDBError(err)
	}
	return &m, nil
}

func (r *repo) ListModelsByProvider(ctx context.Context, providerID int64) ([]ProviderModel, error) {
	var ms []ProviderModel
	err := r.db.WithContext(ctx).
		Where("provider_id = ?", providerID).
		Order("capability, model_name").
		Find(&ms).Error
	return ms, err
}

func (r *repo) UpdateModel(ctx context.Context, m *ProviderModel) error {
	if err := r.db.WithContext(ctx).Model(&ProviderModel{}).
		Where("id = ?", m.ID).
		Updates(map[string]any{
			"enabled":        m.Enabled,
			"is_default":     m.IsDefault,
			"context_window": m.ContextWindow,
			"updated_at":     gorm.Expr("now()"),
		}).Error; err != nil {
		return translateDBError(err)
	}
	return nil
}

func (r *repo) DeleteModel(ctx context.Context, id int64) error {
	res := r.db.WithContext(ctx).Delete(&ProviderModel{}, id)
	if res.Error != nil {
		return translateDBError(res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrModelNotFound
	}
	return nil
}

// ClearDefaultInCapability 把同 (provider, capability) 下其它 is_default=true 的行清零。
// 用于设置新默认时保持「至多一个默认」不变量(配合部分唯一索引)。
func (r *repo) ClearDefaultInCapability(ctx context.Context, providerID int64, cap Capability, exceptID int64) error {
	return r.db.WithContext(ctx).Model(&ProviderModel{}).
		Where("provider_id = ? AND capability = ? AND is_default = TRUE AND id <> ?",
			providerID, cap, exceptID).
		Update("is_default", false).Error
}

// translateDBError 把底层 DB 错误翻译成本域 sentinel,不让 gorm 错误穿透到 service。
func translateDBError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrProviderNotFound // 调用方按上下文可视为 model not found
	}
	// 唯一约束冲突:23505。GORM 包装后用 errors.As 取 pgconn.PgError 不可靠跨驱动,
	// 这里按约束名兜底识别(约束名是稳定契约,见迁移 000003)。
	msg := err.Error()
	if strings.Contains(msg, "uq_model_providers_name") {
		return fmt.Errorf("%w: %v", ErrProviderNameConflict, err)
	}
	if strings.Contains(msg, "uq_provider_models_provider_name_cap") {
		return fmt.Errorf("%w: %v", ErrModelConflict, err)
	}
	if strings.Contains(msg, "uq_provider_models_default") {
		return fmt.Errorf("%w: %v", ErrDefaultToggleFailed, err)
	}
	return err
}
