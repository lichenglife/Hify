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
- **2026-07-09**:新增 SQL MCP server + client(`backend/cmd/mcp-servers/sql`、`backend/cmd/mcp-clients/sql`),见 §10。

---

## 10. SQL MCP server / client(只读查库)

> 用途:把 Hify Postgres 以只读 MCP 工具暴露,经独立 client 查询全库数据。
> 不属于 §3 的智能客服 demo;是独立的「DB 即工具」能力,方便排查/导出/后续接 agent。

### 10.1 定位与边界

- **独立进程 + SSE 传输**(同 order/ticket 约定,真 MCP 协议),不嵌主 API、不依赖 `internal/mcp` 域。
- 协议兼容:server 用标准 MCP SSE,因此**也可**后续注册进 `internal/mcp` 域经 agent FC 调用(本期不做)。
- client 是独立 CLI,直接用 `mcp-go` SSE client;不经过主服务、不要求登录。

### 10.2 sql-mcp-server(`backend/cmd/mcp-servers/sql`,默认 :9003)

连 `$DATABASE_URL`(或 `--dsn`),pgx `database/sql` 驱动,暴露 4 个只读工具:

| 工具 | 参数 | 返回 | 说明 |
|---|---|---|---|
| `list_tables` | - | `[{name, est_rows}]` | public 模式所有基表 + `pg_class.reltuples` 估算行数 |
| `describe_table` | `table_name` | `[{name, data_type, is_nullable, default}]` | 列定义;表须存在 public |
| `read_table` | `table_name, limit?` | `{columns, rows, row_count, truncated}` | `SELECT *` 整表读,limit 默认 100、上限 1000 |
| `query` | `sql` | `{columns, rows, row_count, truncated}` | 只读 SQL,行数硬上限 1000 |

### 10.3 只读安全模型(三重防护)

1. **首 token 白名单**:`query` 经 `isReadOnly` 校验,去掉前导注释后首 token 必须为 `SELECT`/`WITH`/`VALUES`,否则拒绝。
2. **`BEGIN READ ONLY` 事务 + `ROLLBACK`**:Postgres 在只读事务中拒绝一切写(DML/DDL/CTE 写入);即便首 token 是 `WITH` 内含 `INSERT` 也被拦截。
3. **pgx 扩展协议单语句**:不支持 `;` 堆叠查询,杜绝 `; DROP TABLE ...` 注入。
   - `read_table` 另用 `information_schema` 校验表存在 + `quoteIdentifier` 双引号转义标识符。

集成测试(`cmd/mcp-servers/sql/main_test.go`,`//go:build integration`)覆盖:`list_tables` 含核心表、`describe_table`/`read_table` 对存在与不存在表、`query` 只读与拒绝 7 种写语句(UPDATE/DELETE/INSERT/DROP/CREATE/TRUNCATE/CTE 写入)。

### 10.4 sql-mcp-client(`backend/cmd/mcp-clients/sql`)

```
go run ./cmd/mcp-clients/sql --server-url http://localhost:9003/sse [flags]
```

| flag | 默认 | 说明 |
|---|---|---|
| `--server-url` | `http://localhost:9003/sse` | server SSE 端点 |
| `--limit` | `100` | 每表读取行数上限(≤1000) |
| `--table` | - | 只导出该表(默认全部) |
| `--list-tools` | false | 仅发现并打印工具名,不导出 |
| `--out` | - | 导出 JSON 写入文件(默认 stdout) |
| `--timeout` | `60s` | 总超时 |

流程:Initialize → ListTools → `list_tables` → 逐表 `read_table` → 汇总 JSON。
输出结构:`{_tables:[...], _limit:N, <表名>:{columns,rows,row_count,truncated}, ...}`。

### 10.5 联调步骤

```bash
# 1) 起 server(DATABASE_URL 指向 Hify 库)
export DATABASE_URL=postgres://hify:hify@127.0.0.1:5432/hify?sslmode=disable
make run-mcp-sql-server            # 监听 :9003

# 2) client 全量导出
make run-mcp-sql-client -- --limit 100 --out db-export.json

# 3) 仅发现工具
make run-mcp-sql-client -- --list-tools

# 4) 集成测试(用 hify_test 库,会 DROP SCHEMA,勿指 dev 库)
DATABASE_URL=postgres://hify:hify@127.0.0.1:5432/hify_test?sslmode=disable \
  go test ./cmd/mcp-servers/sql -tags=integration -count=1
```

### 10.6 与 §3-§5 的关系

- §3 的 order/ticket 是**业务 demo server**(模拟外部工具系统),供 agent FC 联调。
- §10 的 sql server 是**基础设施 server**(把自家 DB 工具化),供运维排查/数据导出/后续 agent 查库。
- 两者协议一致(标准 MCP SSE),都经 mcp-go;sql server 暂不进 `mcp_servers` 表,按需手动注册。
