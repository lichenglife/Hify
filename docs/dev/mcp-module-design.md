# MCP 模块设计(MVP-MCP-001 ~ 002)

> 对应 TASKS.md §2.5 MCP 部分。上位约束:CLAUDE.md §2.1(Agent 只做 FC,工具来源 MCP)、§2.3(自定义工具二期)、architecture.md §10.2/§11/§12。

---

## 1. MCP 协议定位

MCP(Model Context Protocol)是 LLM 调用外部工具的标准化协议,把 N×M 集成降到 N+M,工具即插即用、可发现、可复用。Hify agent 域的 FC runner 经 mcp 域发现+调用工具。

详见对话调研:Go 生态选 `mark3labs/mcp-go`(社区最成熟、文档最好、Go 兼容)。

## 2. 与其他域关系(architecture §12)

```
apps(type=agent)── 归 chat 域(§11)
  └─ agent 域(FC runner)
       └─> mcp(⚠️ 经接口,工具来源)
            └─ mcp-go client
                 ├─ 连 order-mcp-server(mock,:9001)
                 └─ 连 ticket-mcp-server(mock,:9002)
mcp ❌ user/chat/agent/rag(平级;mcp 不感知 agent)
```

## 3. 模拟 MCP server(2 个 demo)

技术方案:**Go 独立进程 + SSE 传输**(真 MCP 协议,贴近外部工具系统)。

### Server 1:订单服务(order-mcp-server,:9001)
| 工具 | 参数 | 返回 | 场景 |
|---|---|---|---|
| `query_order` | order_id | 状态/金额/物流 | 查订单 |
| `refund_order` | order_id, reason | 退款结果 | 退款 |

数据:内存 mock(3-5 订单)。

### Server 2:工单服务(ticket-mcp-server,:9002)
| 工具 | 参数 | 返回 | 场景 |
|---|---|---|---|
| `create_ticket` | title, description, priority | 工单号/状态 | 升级人工 |
| `query_ticket` | ticket_id | 状态/处理人 | 查工单进度 |

数据:内存 mock + map 存储。

### 闭环演示(智能客服)
用户问"订单 12345 退款" -> Agent FC loop:
1. LLM 调 query_order(12345) -> "已发货 ¥199"
2. LLM 调 refund_order(12345, ...) -> "退款处理中"
3. LLM 生成回答

## 4. 数据模型(迁移 000008)

```sql
-- mcp_servers:MCP server 连接配置(admin 管理)。业务主表,软删除。
mcp_servers(id, name, transport(sse/http), url, enabled, owner_id, created_at, updated_at, deleted_at)

-- mcp_tools:从 server 发现的工具(缓存)。配置数据,硬删 + CASCADE。
--   (server_id + name) 唯一:同一 server 工具名唯一。
mcp_tools(id, server_id->mcp_servers CASCADE, name, description, input_schema JSONB, enabled, discovered_at)
```

## 5. mcp 域职责

- `mcp_servers` CRUD(admin 配置 server 连接)
- 工具发现:连 server -> mcp-go client.ListTools -> 存 `mcp_tools`(cache)
- 工具调用:agent 经接口 `CallTool(toolID, args)` -> mcp 域查 tool 所属 server -> client.CallTool
- 对 agent 暴露:`ListForAgent(agentID) ([]Tool)`(agent 绑定的工具,经 app_mcp_tools 关联,见 MVP-AGENT-001)

## 6. 接口(architecture §10.2)

```go
// agent 域声明,mcp 域实现,app.go 注入
type ToolProvider interface {
    ListForAgent(ctx, agentID) ([]Tool, error)         // agent 绑定的工具列表
    CallTool(ctx, toolID, args) (result, error)        // 调用工具(转发给 MCP server)
}
type Tool struct {
    ID, Name, Description string
    InputSchema map[string]any
}
```

## 7. 目录结构

```
backend/
├── cmd/
│   ├── server/main.go
│   └── mcp-servers/            # 模拟 MCP server(独立进程)
│       ├── order/main.go       # 订单 :9001
│       └── ticket/main.go      # 工单 :9002
└── internal/mcp/               # Hify mcp 域(client + 工具发现)
```

## 8. 推进顺序

1. mock MCP server(order + ticket),独立跑起来 ✓
2. mcp 域 + 表 + 六件套 + mcp-go client + 工具发现(MCP-001/002)
3. admin UI 配置 server + 触发发现
4. 联调 mock server

## 9. 变更记录

- **2026-07-09**:首版。选 mcp-go;2 个 mock server(order/ticket);SSE 传输。
