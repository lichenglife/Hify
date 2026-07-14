# Hify 顶层 Makefile —— 仓库统一开发入口
#
# 设计原则：
#   1. 仅放开发/构建/测试/部署的辅助命令，不承载任何业务逻辑。
#   2. 后端命令委托给 backend/Makefile，避免重复；前端命令用 pnpm 包装。
#   3. 命名约定：be-* = 后端 / web-* = 前端 / 无前缀 = 全栈聚合或部署。
#   4. 任何新增命令必须在 `make help` 中可见。
#
# 详细约束见：
#   - .claude/directory-standard.md
#   - .claude/coding-standard.md

# ── 配置 ─────────────────────────────────────────────────────────────
SHELL := /bin/bash
BACKEND_DIR := backend
WEB_DIR     := web
DEPLOY_DIR  := deployments

# 前端包管理器（CLAUDE.md §3.3 锁定 pnpm 9.x）
PNPM := pnpm

# Compose 文件路径
COMPOSE := docker compose -f $(DEPLOY_DIR)/docker-compose.yml

.DEFAULT_GOAL := help
.PHONY: help \
        install web-install be-tidy \
        dev web-dev be-dev be-run dev-backend dev-all dev-stop \
        build web-build be-build be-build-migrate images-build images-build-api images-build-parser images-build-web \
        test be-test web-typecheck \
        lint be-lint \
        migrate-up migrate-down migrate-status \
        compose-up compose-rebuild compose-start compose-down compose-logs compose-ps \
        clean

# ── 帮助 ─────────────────────────────────────────────────────────────
help: ## 列出所有命令
	@echo "Hify 开发命令一览（make <target>）："
	@echo
	@awk 'BEGIN{FS=":.*##"; printf "  \033[36m%-22s\033[0m %s\n","目标","说明"} \
	      /^[a-zA-Z0-9_-]+:.*##/ {printf "  \033[36m%-22s\033[0m %s\n",$$1,$$2}' \
	      $(MAKEFILE_LIST)

# ── 依赖安装 ─────────────────────────────────────────────────────────
install: be-tidy web-install ## 安装前后端所有依赖

be-tidy: ## 后端：go mod tidy
	$(MAKE) -C $(BACKEND_DIR) tidy

web-install: ## 前端：pnpm install
	cd $(WEB_DIR) && $(PNPM) install

# ── 本地开发 ─────────────────────────────────────────────────────────
dev: ## 提示如何并行启动前后端（make 不擅长长驻并行，用两个终端最稳）
	@echo "请在两个终端分别执行："
	@echo "  终端 A:  make dev-backend  # 后端 :8080(加载 deployments/.env + 动态容器 IP)"
	@echo "  终端 B:  VITE_USE_MOCK=false make web-dev   # 前端打真后端(默认 true 走 MSW)"
	@echo ""
	@echo "或一键全启动:make dev-all(前后端+parser+mcp-mocks 全后台)"

be-dev: be-run ## 后端：本地启动（go run；如装了 air 可自行替换）
be-run: ## 后端：go run ./cmd/server
	$(MAKE) -C $(BACKEND_DIR) run

dev-backend: ## 后端：source deployments/.env(含 LLM_KEY_ENCRYPTION_KEY)+ 动态取容器 IP + go run(联调用)
	bash deployments/run-dev.sh

web-dev: ## 前端：vite dev server
	cd $(WEB_DIR) && $(PNPM) dev

# 一键全启动(后台):parser(:8000)+ mcp-mocks(:9001/9002)+ 后端(:8080)+ 前端(:5173)。
# 日志:/tmp/hify-{parser,backend,frontend,mcp-*,web}.log。停止:make dev-stop。
# 前置:docker compose up -d postgres redis(基础设施)。
dev-all: ## 一键后台启动前后端 + parser + mcp-mocks(日志 /tmp/hify-*.log)
	@echo "启动中... 日志 /tmp/hify-*.log"
	@# 1. parser(Python,:8000)
	@pgrep -f "uvicorn main:app" >/dev/null || (cd parser && nohup python3 -m uvicorn main:app --host 0.0.0.0 --port 8000 > /tmp/hify-parser.log 2>&1 &)
	@# 2. mock mcp servers(:9001 order / :9002 ticket)
	@pgrep -f "mcp-servers/order" >/dev/null || (cd backend && nohup go run ./cmd/mcp-servers/order > /tmp/hify-mcp-order.log 2>&1 &)
	@pgrep -f "mcp-servers/ticket" >/dev/null || (cd backend && nohup go run ./cmd/mcp-servers/ticket > /tmp/hify-mcp-ticket.log 2>&1 &)
	@# 3. 后端(:8080,加载 .env + 动态容器 IP)
	@pgrep -f "hify-server\|go run ./cmd/server" >/dev/null || (nohup bash deployments/run-dev.sh > /tmp/hify-backend.log 2>&1 &)
	@# 4. 前端(:5173,打真后端)
	@pgrep -f "vite" >/dev/null || (cd web && VITE_USE_MOCK=false nohup $(PNPM) dev > /tmp/hify-frontend.log 2>&1 &)
	@sleep 5
	@echo "✓ 全部启动(各进程后台运行)"
	@echo "  前端:   http://localhost:5173  (VITE_USE_MOCK=false)"
	@echo "  后端:   http://localhost:8080"
	@echo "  parser: http://localhost:8000  (RAG PDF/Word 解析)"
	@echo "  mcp:    :9001 order / :9002 ticket  (Agent 工具)"
	@echo ""
	@echo "日志:tail -f /tmp/hify-backend.log /tmp/hify-frontend.log /tmp/hify-parser.log"
	@echo "停止:make dev-stop"

dev-stop: ## 停止 dev-all 启动的所有进程
	@pkill -f "uvicorn main:app" 2>/dev/null || true
	@pkill -f "mcp-servers/" 2>/dev/null || true
	@pkill -f "hify-server" 2>/dev/null || true
	@pkill -f "go run ./cmd/server" 2>/dev/null || true
	@pkill -f "vite" 2>/dev/null || true
	@echo "✓ 已停止(parser/mcp/backend/frontend)"

# ── 构建 ─────────────────────────────────────────────────────────────
build: be-build web-build ## 构建前后端产物(本地二进制 + dist)

be-build: ## 后端：编译 server 二进制 -> backend/bin/server
	$(MAKE) -C $(BACKEND_DIR) build

be-build-migrate: ## 后端：编译 migrate 二进制 -> backend/bin/migrate
	$(MAKE) -C $(BACKEND_DIR) build-migrate

web-build: ## 前端：vue-tsc + vite build -> web/dist
	cd $(WEB_DIR) && $(PNPM) build

# ── Docker 镜像构建 ──────────────────────────────────────────────────
# 构建所有 compose 镜像(api/parser/web),不启动容器。便于排错与缓存。
images-build: ## 构建 Docker 镜像(api + parser + web),不启动
	$(COMPOSE) build

images-build-api: ## 单独构建 api 镜像
	$(COMPOSE) build api

images-build-parser: ## 单独构建 parser 镜像
	$(COMPOSE) build parser

images-build-web: ## 单独构建 web 镜像
	$(COMPOSE) build web

# ── 测试 ─────────────────────────────────────────────────────────────
test: be-test ## 运行所有测试（当前仅后端）

be-test: ## 后端：go test ./...
	$(MAKE) -C $(BACKEND_DIR) test

web-typecheck: ## 前端：vue-tsc 类型检查（暂代替 lint）
	cd $(WEB_DIR) && $(PNPM) exec vue-tsc --noEmit -p tsconfig.json

# ── 静态检查 ─────────────────────────────────────────────────────────
lint: be-lint web-typecheck ## 后端 vet + 前端类型检查

be-lint: ## 后端：go vet（golangci-lint 接入后会自动升级）
	$(MAKE) -C $(BACKEND_DIR) lint

# ── 数据库迁移 ───────────────────────────────────────────────────────
migrate-up: ## 应用全部未执行迁移
	$(MAKE) -C $(BACKEND_DIR) migrate-up

migrate-down: ## 回退最近一次迁移；指定步数: make migrate-down steps=3
	$(MAKE) -C $(BACKEND_DIR) migrate-down steps=$(steps)

migrate-status: ## 查看当前迁移版本
	$(MAKE) -C $(BACKEND_DIR) migrate-status

# ── 本地 Docker Compose ──────────────────────────────────────────────
# compose-up:先构建镜像再启动(确保镜像最新)。--build 强制重建已变更的镜像。
compose-up: ## 构建镜像 + 启动全栈容器(后台,5 容器)
	$(COMPOSE) up -d --build

compose-rebuild: ## 强制重建所有镜像(无缓存)+ 启动
	$(COMPOSE) build --no-cache
	$(COMPOSE) up -d

compose-start: ## 仅启动已有镜像的容器(--no-build;镜像须已存在,缺镜像会报错)
	$(COMPOSE) up -d --no-build

compose-down: ## 停止并移除全栈容器（保留 volume）
	$(COMPOSE) down

compose-ps: ## 查看 compose 服务状态
	$(COMPOSE) ps

compose-logs: ## 跟踪 compose 日志（Ctrl-C 退出）
	$(COMPOSE) logs -f --tail=200

# ── 清理 ─────────────────────────────────────────────────────────────
clean: ## 清理构建产物（保留依赖缓存与 node_modules）
	rm -rf $(BACKEND_DIR)/bin
	rm -rf $(WEB_DIR)/dist
