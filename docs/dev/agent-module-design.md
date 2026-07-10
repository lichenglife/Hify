# Agent 模块设计(MVP-AGENT-001 ~ 003)

> 对应 TASKS.md §2.5 Agent 部分。上位约束:CLAUDE.md §2.1(Agent 只做 FC,不做 ReAct;工具来源 MCP)、architecture.md §10.2/§11/§12。

---

## 1. 业务定位

Agent = LLM 自主决策 + 工具调用循环(FC)。三种应用类型互补:chat 问答 / workflow 固定流程 / agent 自主决策。解决"需调工具、动态决策"的任务(智能客服/运维助手/数据查询)。

## 2. 与其他域关系(architecture §12)

```
apps(type=agent)── 归 chat 域(§11)
  └─ agent 域(FC runner,平级独立)
       ├─> provider(⚠️ 接口,LLM 调用 + FC)
       ├─> rag(⚠️ 接口,可选 RAG)
       └─> mcp(⚠️ 接口,工具来源)← MVP-MCP 已就绪
agent ❌ user/chat/workflow(平级不互调;chat 调 agent 经接口)
```

## 3. 数据模型(迁移 000009)

```sql
-- agent_configs:agent 配置(每 app 一条)。归 agent 域。
--   app_id 唯一(一对一);tool_ids/dataset_ids JSONB 数组;max_iterations 防死循环。
agent_configs(id, app_id->apps UNIQUE, max_iterations INT default 6,
              tool_ids JSONB, dataset_ids JSONB, temperature REAL, top_p REAL,
              created_at, updated_at)
```

不建 app_mcp_tools 关联表:agent_configs.tool_ids JSONB 存工具 id 列表,简单够用(§2.3 不做复杂工具管理)。

## 4. FC runner(WF-002 核心,自研 ~250 行)

CLAUDE.md §3.4 自研 FC loop(不用 LangGraph/eino)。llm 包已支持 Tools/ToolCalls/ToolChoice/FinishToolCalls。

```
func Run(ctx, appID, msgs) (<-chan StreamChunk, error):
  1. 加载 agent_config(tool_ids/dataset_ids/max_iterations/temperature)
  2. tools = mcp.ListTools() 按 tool_ids 过滤 -> []llm.Tool
  3. (可选)RAG:dataset_ids 非空 -> 检索拼 system prompt
  4. loop(最多 max_iterations):
     a. prov.Chat(req{Messages, Tools, ToolChoice:auto, Temperature})
     b. if choice.FinishReason == tool_calls:
        - 把 assistant message(含 ToolCalls)加入 msgs
        - 对每个 ToolCall:mcp.CallTool(toolID, args) -> 结果
        - 结果作为 role=tool 消息加入 msgs
        - 继续 loop
     c. else(正常结束):
        - content 是最终回答 -> 流式推给 channel(注:Chat 非流式,拿完整 content)
        - break
  5. 达 max_iterations 仍未结束 -> 截断,返回当前 content + 提示
```

注:工具调用阶段用 Chat(非流式,需完整 tool_calls);最终回答若要流式,可在最后一轮用 StreamChat。MVP 先用 Chat 拿完整回答(简单),流式增强留后续。

## 5. 接口(architecture §10.2)

```go
// chat 域声明,agent 域实现,app.go 注入
type AgentRunner interface {
    Run(ctx, agentID int64, msgs []llm.Message) (<-chan llm.StreamChunk, error)
}
// agent.Service 结构化满足此接口(chat 不 import agent.Service,经接口)
```

## 6. mcp 域暴露给 agent

agent 调 mcp:
- `mcp.Service.ListTools(ctx) ([]MCPTool, error)` -- 列启用工具
- `mcp.Service.CallTool(ctx, toolID, args) (result string, isError bool, err error)`

agent 声明接口(不 import mcp.Service):
```go
type ToolProvider interface {
    ListTools(ctx) ([]Tool, error)
    CallTool(ctx, toolID int64, args map[string]any) (result string, isError bool, err error)
}
```
mcp.Service 结构化满足,app.go 注入。

## 7. chat 调 agent

chat.StreamChat:若 app.type==agent -> 调 agent.Runner.Run -> 流式转发。
- agent app 不走 chat 的 StreamChat 逻辑(不预存 assistant msg / 不拼历史),走 agent FC loop。
- 复用 chat 的 SSE 端点(POST /conversations/:id/chat/stream):type=agent 时转给 agent。

## 8. 推进顺序

1. AGENT-001:迁移 + agent 域 + agent_configs CRUD + 开放建 agent app
2. AGENT-002:FC runner(自研)
3. AGENT-003:接入 mcp + chat 调 agent + 联调 mock server 闭环

## 9. 变更记录

- **2026-07-09**:首版。llm 包已支持 FC;agent_configs.tool_ids JSONB(不建关联表);Chat 非流式拿完整回答。
