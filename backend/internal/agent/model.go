// Package agent 是 Hify 的 Agent 引擎域(Function Calling)。
//
// 职责(见 docs/dev/agent-module-design.md):
//   - 管理 agent_configs 表(agent 配置:工具绑定/RAG/迭代上限/生成参数)。
//   - 自研 FC runner(CLAUDE.md §2.1 只做 FC 不做 ReAct,§3.4 自研不用 LangGraph):
//     LLM 带 tools -> tool_calls -> 调工具 -> 结果回喂 -> 循环,直到 LLM 给出最终回答或达 max_iterations。
//   - 经接口调 provider(LLM+FC)+ rag(可选检索)+ mcp(工具来源),不裸调 SDK(红线 10)。
//
// 边界(.claude/architecture.md §12 import 矩阵):
//   - 可 import platform ✅、llm ✅
//   - provider ⚠️(经 ProviderResolver 接口,app.go 注入)
//   - rag ⚠️(经 Retriever 接口,app.go 注入)
//   - mcp ⚠️(经 ToolProvider 接口,app.go 注入)
//   - user/chat/workflow ❌(平级不互调;chat 调 agent 经 AgentRunner 接口)
package agent

import (
	"time"
)

// AgentConfig 是 agent_configs 表的 GORM 模型。每 app 一条(app_id 唯一)。
// 配置表,不软删(app 删 -> CASCADE 删配置)。
type AgentConfig struct {
	ID             int64     `gorm:"primaryKey"`
	AppID          int64     `gorm:"column:app_id;not null"`
	MaxIterations  int       `gorm:"column:max_iterations;not null;default:6"`
	ToolIDs        []int64   `gorm:"serializer:json;column:tool_ids;not null;default:'[]'"`
	DatasetIDs     []int64   `gorm:"serializer:json;column:dataset_ids;not null;default:'[]'"`
	Temperature    *float32  `gorm:"column:temperature"`
	TopP           *float32  `gorm:"column:top_p"`
	CreatedAt      time.Time `gorm:"not null;default:now()"`
	UpdatedAt      time.Time `gorm:"not null;default:now()"`
}

func (AgentConfig) TableName() string { return "agent_configs" }
