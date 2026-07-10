# Hify 后端 Makefile
#
# 仅放置开发/构建辅助命令；不得承载业务逻辑。
# 详细约束见 .claude/directory-standard.md 与 .claude/code-organization.md。
# 数据库迁移使用 golang-migrate，连接串来自环境变量 DATABASE_URL。

.PHONY: tidy build test test-integration run lint migrate-up migrate-down migrate-status run-mcp-sql-server run-mcp-sql-client run-mcp-order run-mcp-ticket run-mcp-mocks run-parser

# 安装 / 更新依赖
tidy:
	go mod tidy

# 编译 server 二进制到 ./bin/server
build:
	mkdir -p bin
	CGO_ENABLED=0 go build -ldflags="-s -w" -o bin/server ./cmd/server

# 编译 migrate 二进制到 ./bin/migrate
build-migrate:
	mkdir -p bin
	CGO_ENABLED=0 go build -ldflags="-s -w" -o bin/migrate ./cmd/migrate

# 运行全部测试
test:
	go test ./...

# 运行集成测试(需 DATABASE_URL 指向 hify_test)。
# -p 1:串行跑包——internal 与 internal/provider 共享 hify_test 库且各自 DROP SCHEMA,
#       并行会竞态(预存问题,RAG 加测试放大)。串行确定性通过。
test-integration:
	go test ./... -tags=integration -p 1 -count=1

# 本地运行 server（默认 :8080，可通过 APP_ADDR 覆盖）
run:
	go run ./cmd/server

# 占位：后续接入 golangci-lint，先用 go vet 兜底
lint:
	go vet ./...

# ── 数据库迁移 ─────────────────────────────────────────

# 应用全部未执行迁移
migrate-up:
	go run ./cmd/migrate up

# 回退最近一次迁移；回退多步指定 steps：make migrate-down steps=3
migrate-down:
	go run ./cmd/migrate down $(steps)

# 查看当前迁移版本（组件：version / dirty state）
migrate-status:
	go run ./cmd/migrate status

# ── SQL MCP server / client（只读查询 Hify 数据库）─────────────────
# server 连 $DATABASE_URL 暴露 list_tables / describe_table / read_table / query(SSE :9003)。
# 需先 export DATABASE_URL=postgres://hify:hify@<host>:5432/hify?sslmode=disable
run-mcp-sql-server:
	go run ./cmd/mcp-servers/sql

# client 连 server，list_tables -> 逐表 read_table，全量导出 JSON 到 stdout。
# 选项：--server-url / --limit / --table / --list-tools / --out / --timeout
run-mcp-sql-client:
	go run ./cmd/mcp-clients/sql

# ── Mock MCP server（智能客服 demo：订单 / 工单）──────────────────
# order server（:9001）：query_order 查订单 / refund_order 退款
# ticket server（:9002）：create_ticket 建工单 / query_ticket 查工单
# 用 mcp-go server 端 + SSE 传输，内存 mock 数据，供 Hify mcp 域联调。
# 用法：make run-mcp-order / make run-mcp-ticket / make run-mcp-mocks（一键起两个）
run-mcp-order:
	go run ./cmd/mcp-servers/order

run-mcp-ticket:
	go run ./cmd/mcp-servers/ticket

# 一键启动两个 mock server（后台，日志到 /tmp）。停止：pkill -f mcp-servers
run-mcp-mocks:
	@echo "启动 order(:9001) + ticket(:9002) mock MCP server..."
	@go run ./cmd/mcp-servers/order > /tmp/mcp-order.log 2>&1 &
	@go run ./cmd/mcp-servers/ticket > /tmp/mcp-ticket.log 2>&1 &
	@sleep 2
	@grep -h "listening" /tmp/mcp-order.log /tmp/mcp-ticket.log || echo "（查看 /tmp/mcp-*.log 排查）"
# ── Python parser 微服务(RAG-002 解析 PDF/Word/PPT/HTML)─────────
# 本地开发:uvicorn 直跑(需先 cd parser && pip install -r requirements.txt)。
# 生产:docker compose 起(见 deployments/docker-compose.yml parser 服务)。
run-parser:
	cd ../parser && python3 -m uvicorn main:app --host 0.0.0.0 --port 8000 --reload
