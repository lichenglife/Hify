package workflow

import "time"

// ── DSL 结构(与前端 web/src/api/workflows.ts 对齐)──────────────

// DSLNode 工作流节点。
type DSLNode struct {
	ID   string         `json:"id"`
	Type NodeType       `json:"type"`
	Data map[string]any `json:"data"`
}

// DSLEdge 工作流边。
type DSLEdge struct {
	ID         string `json:"id,omitempty"`
	Source     string `json:"source"`
	Target     string `json:"target"`
	SourceHandle string `json:"source_handle,omitempty"`
	TargetHandle string `json:"target_handle,omitempty"`
}

// DSL 工作流定义(JSONB 存)。
type DSL struct {
	Nodes []DSLNode `json:"nodes"`
	Edges []DSLEdge `json:"edges"`
}

// ── 请求 DTO ─────────────────────────────────────────────────────

// CreateWorkflowReq 新建工作流。
type CreateWorkflowReq struct {
	AppID       int64  `json:"app_id" binding:"required"`
	Name        string `json:"name" binding:"required,min=3,max=64"`
	Description string `json:"description"`
	DSL         *DSL   `json:"dsl,omitempty"` // 可选,默认空 DSL
}

// UpdateWorkflowReq 更新工作流元数据(name/description)。DSL 经版本机制改。
type UpdateWorkflowReq struct {
	Name        *string `json:"name,omitempty" binding:"omitempty,min=3,max=64"`
	Description *string `json:"description,omitempty"`
}

// SaveVersionReq 保存新版本 DSL。
type SaveVersionReq struct {
	DSL DSL `json:"dsl" binding:"required"`
}

// RunReq 运行工作流。
type RunReq struct {
	Inputs  map[string]any `json:"inputs"`
	Version *int64          `json:"version,omitempty"` // 不传用 active_version
}

// ── 响应 DTO ─────────────────────────────────────────────────────

// WorkflowResp 工作流对外表示。
type WorkflowResp struct {
	ID            int64     `json:"id"`
	AppID         int64     `json:"app_id"`
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	LatestVersion int64     `json:"latest_version"`
	ActiveVersion *int64    `json:"active_version"`
	OwnerID       int64     `json:"owner_id"`
	CreatedAt     time.Time `json:"created_at"`
}

// VersionResp 版本对外表示。
type VersionResp struct {
	WorkflowID int64     `json:"workflow_id"`
	Version    int64     `json:"version"`
	Status     string    `json:"status"`
	DSL        DSL       `json:"dsl"`
	CreatedBy  int64     `json:"created_by"`
	CreatedAt  time.Time `json:"created_at"`
}

// WorkflowDetailResp 工作流详情(含 active 版本 DSL)。
type WorkflowDetailResp struct {
	WorkflowResp
	DSL DSL `json:"dsl"` // active 版本的 DSL(无 active 则空)
}

// RunResp 运行实例对外表示。
type RunResp struct {
	ID         string         `json:"id"`
	WorkflowID int64          `json:"workflow_id"`
	Version    int64         `json:"version"`
	Status     string         `json:"status"`
	Inputs     map[string]any `json:"inputs"`
	Outputs    map[string]any `json:"outputs"`
	ErrorCode  *string        `json:"error_code,omitempty"`
	ErrorMsg   string         `json:"error_msg,omitempty"`
	StartedAt  time.Time      `json:"started_at"`
	FinishedAt *time.Time     `json:"finished_at,omitempty"`
	DurationMs int            `json:"duration_ms"`
}

// ── 列表响应 ─────────────────────────────────────────────────────

type WorkflowListResp struct {
	Items []WorkflowResp `json:"items"`
}

type VersionListResp struct {
	Items []VersionResp `json:"items"`
}

// ── 转换 ─────────────────────────────────────────────────────────

func toWorkflowResp(w *Workflow) WorkflowResp {
	return WorkflowResp{
		ID:            w.ID,
		AppID:         w.AppID,
		Name:          w.Name,
		Description:   w.Description,
		LatestVersion: w.LatestVersion,
		ActiveVersion: w.ActiveVersion,
		OwnerID:       w.OwnerID,
		CreatedAt:     w.CreatedAt,
	}
}

func toVersionResp(v *WorkflowVersion) VersionResp {
	return VersionResp{
		WorkflowID: v.WorkflowID,
		Version:    v.Version,
		Status:     string(v.Status),
		DSL:        toDSL(v.DSL),
		CreatedBy:  v.CreatedBy,
		CreatedAt:  v.CreatedAt,
	}
}

func toRunResp(r *WorkflowRun) RunResp {
	return RunResp{
		ID:         r.ID,
		WorkflowID: r.WorkflowID,
		Version:    r.Version,
		Status:     string(r.Status),
		Inputs:     r.Inputs,
		Outputs:    r.Outputs,
		ErrorCode:  r.ErrorCode,
		ErrorMsg:   r.ErrorMsg,
		StartedAt:  r.StartedAt,
		FinishedAt: r.FinishedAt,
		DurationMs: r.DurationMs,
	}
}

// toDSL 把 map[string]any(从 JSONB 反序列化)转成 DSL 结构。
// 容错:字段缺失返回空 DSL。
func toDSL(m map[string]any) DSL {
	d := DSL{}
	if m == nil {
		return d
	}
	if ns, ok := m["nodes"].([]any); ok {
		for _, n := range ns {
			nm, _ := n.(map[string]any)
			d.Nodes = append(d.Nodes, toDSLNode(nm))
		}
	}
	if es, ok := m["edges"].([]any); ok {
		for _, e := range es {
			em, _ := e.(map[string]any)
			d.Edges = append(d.Edges, toDSLEdge(em))
		}
	}
	return d
}

func toDSLNode(m map[string]any) DSLNode {
	n := DSLNode{}
	if m == nil {
		return n
	}
	if v, ok := m["id"].(string); ok {
		n.ID = v
	}
	if v, ok := m["type"].(string); ok {
		n.Type = NodeType(v)
	}
	if v, ok := m["data"].(map[string]any); ok {
		n.Data = v
	}
	return n
}

func toDSLEdge(m map[string]any) DSLEdge {
	e := DSLEdge{}
	if m == nil {
		return e
	}
	if v, ok := m["id"].(string); ok {
		e.ID = v
	}
	if v, ok := m["source"].(string); ok {
		e.Source = v
	}
	if v, ok := m["target"].(string); ok {
		e.Target = v
	}
	if v, ok := m["source_handle"].(string); ok {
		e.SourceHandle = v
	}
	if v, ok := m["target_handle"].(string); ok {
		e.TargetHandle = v
	}
	return e
}

// dslToMap 把 DSL 转回 map[string]any(供 JSONB 存储)。
func dslToMap(d DSL) map[string]any {
	nodes := make([]any, 0, len(d.Nodes))
	for _, n := range d.Nodes {
		nodes = append(nodes, map[string]any{
			"id":   n.ID,
			"type": string(n.Type),
			"data": n.Data,
		})
	}
	edges := make([]any, 0, len(d.Edges))
	for _, e := range d.Edges {
		em := map[string]any{
			"source": e.Source,
			"target": e.Target,
		}
		if e.ID != "" {
			em["id"] = e.ID
		}
		if e.SourceHandle != "" {
			em["source_handle"] = e.SourceHandle
		}
		if e.TargetHandle != "" {
			em["target_handle"] = e.TargetHandle
		}
		edges = append(edges, em)
	}
	return map[string]any{"nodes": nodes, "edges": edges}
}
