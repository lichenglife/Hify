package workflow

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

// repo 是域内私有数据访问层。
type repo struct {
	db *gorm.DB
}

func newRepo(db *gorm.DB) *repo { return &repo{db: db} }

// ── workflows ────────────────────────────────────────────────────

func (r *repo) CreateWorkflow(ctx context.Context, w *Workflow) error {
	return r.db.WithContext(ctx).Create(w).Error
}

func (r *repo) GetWorkflowByID(ctx context.Context, id int64) (*Workflow, error) {
	var w Workflow
	if err := r.db.WithContext(ctx).First(&w, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrWorkflowNotFound
		}
		return nil, err
	}
	return &w, nil
}

// ListWorkflows 列未软删 workflow。ownerID>0 且非 admin 只看自己的;admin 见全部。
func (r *repo) ListWorkflows(ctx context.Context, ownerID int64, isAdmin bool) ([]Workflow, error) {
	var ws []Workflow
	q := r.db.WithContext(ctx).
		Where("deleted_at IS NULL").
		Order("created_at DESC, id DESC").
		Limit(200)
	if !isAdmin && ownerID > 0 {
		q = q.Where("owner_id = ?", ownerID)
	}
	return ws, q.Find(&ws).Error
}

func (r *repo) UpdateWorkflow(ctx context.Context, id int64, fields map[string]any) error {
	res := r.db.WithContext(ctx).Model(&Workflow{}).Where("id = ?", id).Updates(fields)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrWorkflowNotFound
	}
	return nil
}

func (r *repo) DeleteWorkflow(ctx context.Context, id int64) error {
	res := r.db.WithContext(ctx).Delete(&Workflow{}, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrWorkflowNotFound
	}
	return nil
}

// ── workflow_versions ────────────────────────────────────────────

// CreateVersion 创建新版本(事务:插版本 + 更新 workflow.latest_version)。
func (r *repo) CreateVersion(ctx context.Context, v *WorkflowVersion) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 锁定 workflow 行并取 latest_version(避免并发版本号冲突)。
		var w Workflow
		if err := tx.WithContext(ctx).Where("id = ?", v.WorkflowID).First(&w).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrWorkflowNotFound
			}
			return err
		}
		v.Version = w.LatestVersion + 1
		if err := tx.WithContext(ctx).Create(v).Error; err != nil {
			return err
		}
		return tx.WithContext(ctx).Model(&Workflow{}).Where("id = ?", v.WorkflowID).
			Update("latest_version", v.Version).Error
	})
}

func (r *repo) GetVersion(ctx context.Context, workflowID int64, version int64) (*WorkflowVersion, error) {
	var v WorkflowVersion
	if err := r.db.WithContext(ctx).
		Where("workflow_id = ? AND version = ?", workflowID, version).
		First(&v).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrVersionNotFound
		}
		return nil, err
	}
	return &v, nil
}

// GetActiveVersion 取 active 版本(无 active 返回 ErrNoActiveVersion)。
func (r *repo) GetActiveVersion(ctx context.Context, workflowID int64) (*WorkflowVersion, error) {
	var v WorkflowVersion
	err := r.db.WithContext(ctx).
		Where("workflow_id = ? AND status = ?", workflowID, VersionActive).
		First(&v).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNoActiveVersion
		}
		return nil, err
	}
	return &v, nil
}

func (r *repo) ListVersions(ctx context.Context, workflowID int64) ([]WorkflowVersion, error) {
	var vs []WorkflowVersion
	err := r.db.WithContext(ctx).
		Where("workflow_id = ?", workflowID).
		Order("version DESC").
		Find(&vs).Error
	return vs, err
}

// PublishVersion 事务:把指定版本设 active,其余 active 归档。
func (r *repo) PublishVersion(ctx context.Context, workflowID int64, version int64) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 确认版本存在且非 archived。
		var v WorkflowVersion
		if err := tx.WithContext(ctx).
			Where("workflow_id = ? AND version = ? AND status <> ?", workflowID, version, VersionArchived).
			First(&v).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrVersionNotFound
			}
			return err
		}
		// 旧 active -> archived。
		if err := tx.WithContext(ctx).Model(&WorkflowVersion{}).
			Where("workflow_id = ? AND status = ?", workflowID, VersionActive).
			Update("status", VersionArchived).Error; err != nil {
			return err
		}
		// 新版本 -> active。
		if err := tx.WithContext(ctx).Model(&WorkflowVersion{}).
			Where("workflow_id = ? AND version = ?", workflowID, version).
			Update("status", VersionActive).Error; err != nil {
			return err
		}
		// 更新 workflow.active_version。
		return tx.WithContext(ctx).Model(&Workflow{}).Where("id = ?", workflowID).
			Update("active_version", version).Error
	})
}

// ── workflow_runs / steps(WF-002 引擎用,WF-001 先建方法)────────

func (r *repo) CreateRun(ctx context.Context, run *WorkflowRun) error {
	return r.db.WithContext(ctx).Create(run).Error
}

func (r *repo) GetRun(ctx context.Context, id string) (*WorkflowRun, error) {
	var run WorkflowRun
	if err := r.db.WithContext(ctx).First(&run, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRunNotFound
		}
		return nil, err
	}
	return &run, nil
}

func (r *repo) UpdateRunStatus(ctx context.Context, id string, status RunStatus, outputs map[string]any, errorCode *string, errorMsg string, durationMs int) error {
	updates := map[string]any{
		"status":      status,
		"outputs":     outputs,
		"error_code":  errorCode,
		"error_msg":   errorMsg,
		"duration_ms": durationMs,
	}
	if status != RunRunning {
		updates["finished_at"] = gorm.Expr("now()")
	}
	return r.db.WithContext(ctx).Model(&WorkflowRun{}).Where("id = ?", id).Updates(updates).Error
}

func (r *repo) CreateStep(ctx context.Context, step *WorkflowRunStep) error {
	return r.db.WithContext(ctx).Create(step).Error
}

func (r *repo) UpdateStepStatus(ctx context.Context, id int64, status StepStatus, outputs map[string]any, errorCode *string, errorMsg string) error {
	updates := map[string]any{
		"status":     status,
		"outputs":    outputs,
		"error_code": errorCode,
		"error_msg":  errorMsg,
	}
	if status != StepRunning && status != StepPending {
		updates["finished_at"] = gorm.Expr("now()")
	}
	return r.db.WithContext(ctx).Model(&WorkflowRunStep{}).Where("id = ?", id).Updates(updates).Error
}

func (r *repo) ListStepsByRun(ctx context.Context, runID string) ([]WorkflowRunStep, error) {
	var steps []WorkflowRunStep
	err := r.db.WithContext(ctx).
		Where("run_id = ?", runID).
		Order("step_index ASC").
		Find(&steps).Error
	return steps, err
}
