// Package workflow 是 Hify 的工作流引擎域。
//
// 职责(见 .claude/code-organization.md 与 docs/dev/workflow-module-design.md):
//   - 管理 workflows / workflow_versions / workflow_runs / workflow_run_steps 四张表。
//   - 自研 DAG 执行引擎(goroutine + channel,§3.4),调度 7 类节点(start/end/llm/
//     retrieval/http/if_else/variable_assigner;code 节点 WF-005 延后)。
//   - 经接口调 provider(LLM 节点)+ rag(知识检索节点),不裸调 SDK(红线 10)。
//
// 边界(.claude/architecture.md §12 import 矩阵):
//   - 可 import platform ✅、llm ✅
//   - provider ⚠️(经本域声明的 ProviderResolver 接口,app.go 注入)
//   - rag ⚠️(经本域声明的 Retriever 接口,app.go 注入)
//   - user ❌(经 UserIDGetter 接口,router.go 注入)
//   - chat/agent/mcp/apikey ❌(平级不互调;apps 经 app_id FK 关联,不读 apps 表)
package workflow

import (
	"time"

	"gorm.io/gorm"
)

// VersionStatus 版本状态枚举(与迁移 000007 chk_wf_versions_status 一一对应)。
type VersionStatus string

const (
	VersionDraft    VersionStatus = "draft"
	VersionActive   VersionStatus = "active"
	VersionArchived VersionStatus = "archived"
)

// RunStatus 运行状态枚举(与迁移 000007 chk_wf_runs_status 一一对应)。
type RunStatus string

const (
	RunRunning  RunStatus = "running"
	RunSucceed  RunStatus = "succeeded"
	RunFailed   RunStatus = "failed"
	RunCanceled RunStatus = "canceled"
)

// StepStatus 步骤状态枚举(与迁移 000007 chk_wf_steps_status 一一对应)。
type StepStatus string

const (
	StepPending StepStatus = "pending"
	StepRunning StepStatus = "running"
	StepSuccess StepStatus = "succeeded"
	StepFailed  StepStatus = "failed"
	StepSkipped StepStatus = "skipped"
)

// NodeType 节点类型枚举(与迁移 000007 chk_wf_steps_node_type 一一对应,§2.1 七节点 + code)。
type NodeType string

const (
	NodeStart            NodeType = "start"
	NodeEnd              NodeType = "end"
	NodeLLM              NodeType = "llm"
	NodeRetrieval        NodeType = "retrieval"
	NodeHTTP             NodeType = "http"
	NodeIfElse           NodeType = "if_else"
	NodeVariableAssigner NodeType = "variable_assigner"
	NodeCode             NodeType = "code"
)

// Workflow 是 workflows 表的 GORM 模型。业务主表,软删除。版本化。
type Workflow struct {
	ID             int64          `gorm:"primaryKey"`
	AppID          int64          `gorm:"column:app_id;not null"`
	Name           string         `gorm:"size:128;not null"`
	Description    string         `gorm:"not null;default:''"`
	LatestVersion  int64          `gorm:"column:latest_version;not null;default:0"`
	ActiveVersion  *int64         `gorm:"column:active_version"`
	OwnerID        int64          `gorm:"column:owner_id;not null"`
	CreatedAt      time.Time      `gorm:"not null;default:now()"`
	UpdatedAt      time.Time      `gorm:"not null;default:now()"`
	DeletedAt      gorm.DeletedAt `gorm:"index"`
}

func (Workflow) TableName() string { return "workflows" }

// WorkflowVersion 是 workflow_versions 表的 GORM 模型。配置数据,硬删 + CASCADE。
type WorkflowVersion struct {
	ID         int64         `gorm:"primaryKey"`
	WorkflowID int64         `gorm:"column:workflow_id;not null"`
	Version    int64         `gorm:"not null"`
	Status     VersionStatus `gorm:"size:16;not null;default:'draft'"`
	DSL        map[string]any `gorm:"serializer:json;not null;default:'{}'"`
	CreatedBy  int64         `gorm:"column:created_by;not null"`
	CreatedAt  time.Time     `gorm:"not null;default:now()"`
}

func (WorkflowVersion) TableName() string { return "workflow_versions" }

// WorkflowRun 是 workflow_runs 表的 GORM 模型。大表(§5.4),不软删。
type WorkflowRun struct {
	ID         string    `gorm:"type:uuid;primaryKey"` // uuid
	WorkflowID int64     `gorm:"column:workflow_id;not null"`
	Version    int64     `gorm:"not null"`
	Status     RunStatus `gorm:"size:16;not null;default:'running'"`
	Inputs     map[string]any `gorm:"serializer:json;not null;default:'{}'"`
	Outputs    map[string]any `gorm:"serializer:json;not null;default:'{}'"`
	ErrorCode  *string   `gorm:"column:error_code"`
	ErrorMsg   string    `gorm:"column:error_msg;not null;default:''"`
	StartedAt  time.Time `gorm:"not null;default:now()"`
	FinishedAt *time.Time `gorm:"column:finished_at"`
	DurationMs int       `gorm:"column:duration_ms;not null;default:0"`
}

func (WorkflowRun) TableName() string { return "workflow_runs" }

// WorkflowRunStep 是 workflow_run_steps 表的 GORM 模型。大表,FK CASCADE runs。
type WorkflowRunStep struct {
	ID         int64      `gorm:"primaryKey"`
	RunID      string     `gorm:"column:run_id;type:uuid;not null"`
	NodeID     string     `gorm:"column:node_id;size:64;not null"`
	NodeType   NodeType   `gorm:"column:node_type;size:32;not null"`
	StepIndex  int        `gorm:"column:step_index;not null"`
	Status     StepStatus `gorm:"size:16;not null;default:'pending'"`
	Inputs     map[string]any `gorm:"serializer:json;not null;default:'{}'"`
	Outputs    map[string]any `gorm:"serializer:json;not null;default:'{}'"`
	ErrorCode  *string    `gorm:"column:error_code"`
	ErrorMsg   string     `gorm:"column:error_msg;not null;default:''"`
	StartedAt  time.Time  `gorm:"not null;default:now()"`
	FinishedAt *time.Time `gorm:"column:finished_at"`
}

func (WorkflowRunStep) TableName() string { return "workflow_run_steps" }
