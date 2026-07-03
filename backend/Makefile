# Hify 后端 Makefile
#
# 仅放置开发/构建辅助命令；不得承载业务逻辑。
# 详细约束见 .claude/directory-standard.md 与 .claude/code-organization.md。
# 数据库迁移使用 golang-migrate，连接串来自环境变量 DATABASE_URL。

.PHONY: tidy build test run lint migrate-up migrate-down migrate-status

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