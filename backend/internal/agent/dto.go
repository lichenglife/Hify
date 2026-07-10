package agent

import "time"

// ── 请求 DTO ─────────────────────────────────────────────────────

// UpsertConfigReq 创建/更新 agent 配置(每 app 一条,upsert)。
type UpsertConfigReq struct {
	MaxIterations *int     `json:"max_iterations,omitempty" binding:"omitempty,min=1,max=20"`
	ToolIDs       []int64  `json:"tool_ids,omitempty"`
	DatasetIDs    []int64  `json:"dataset_ids,omitempty"`
	Temperature   *float32 `json:"temperature,omitempty"`
	TopP          *float32 `json:"top_p,omitempty"`
}

// ── 响应 DTO ─────────────────────────────────────────────────────

// ConfigResp agent 配置对外表示。
type ConfigResp struct {
	AppID         int64     `json:"app_id"`
	MaxIterations int       `json:"max_iterations"`
	ToolIDs       []int64   `json:"tool_ids"`
	DatasetIDs    []int64   `json:"dataset_ids"`
	Temperature   *float32  `json:"temperature,omitempty"`
	TopP          *float32  `json:"top_p,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func toConfigResp(c *AgentConfig) ConfigResp {
	toolIDs := c.ToolIDs
	if toolIDs == nil {
		toolIDs = []int64{}
	}
	dsIDs := c.DatasetIDs
	if dsIDs == nil {
		dsIDs = []int64{}
	}
	return ConfigResp{
		AppID:         c.AppID,
		MaxIterations: c.MaxIterations,
		ToolIDs:       toolIDs,
		DatasetIDs:    dsIDs,
		Temperature:   c.Temperature,
		TopP:          c.TopP,
		CreatedAt:     c.CreatedAt,
		UpdatedAt:     c.UpdatedAt,
	}
}
