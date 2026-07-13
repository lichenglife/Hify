# Hify 发布检查清单(MVP-OPS-003)

> 对应 TASKS.md MVP-OPS-003。发布前必须逐项确认,符合 `.claude/release-standard.md`。
> 适用于:本地开发验证 -> 内部发布。

---

## 1. 代码就绪

- [ ] `cd backend && go build ./...` 通过
- [ ] `cd backend && go vet ./...` 无警告
- [ ] `cd backend && go test ./...`(单元)全绿
- [ ] `cd backend && go test ./... -tags=integration -p 1`(集成)全绿
  - 前置:`DATABASE_URL` 指向 hify_test 库
- [ ] `cd web && pnpm build`(vue-tsc 类型检查 + vite 构建)通过
- [ ] 架构矩阵自检:`go list -deps ./internal/<域>/ | grep Hify/backend/internal` 合规(对照 architecture.md §12)
- [ ] 无未提交改动(`git status` 干净)
- [ ] 未跟踪文件已处理(提交 or 删除)

## 2. 数据库迁移

- [ ] 迁移文件只追加不改历史(已有迁移文件未修改)
- [ ] `go run ./cmd/migrate up` 在 dev 库跑通,`status` 显示 clean
- [ ] 新增迁移有 up + down(可逆)
- [ ] 迁移集成测试全绿(各域 DownUp + 约束 + 级联)

## 3. 构建

- [ ] `docker compose -f deployments/docker-compose.yml config` 有效
- [ ] `docker compose build`(api/parser/web)成功
- [ ] backend Dockerfile 多阶段构建产出 ~30MB 镜像
- [ ] parser Dockerfile 构建(unstructured 依赖装全)

## 4. 部署验证(端到端)

- [ ] `docker compose up -d` 5 容器(caddy/api/postgres/redis/parser/web)全起
- [ ] `curl http://localhost/api/health` -> `{"status":"ok","db":"ok","redis":"ok"}`
- [ ] 浏览器访问 `http://localhost` -> 登录页
- [ ] 登录 admin/admin12345 -> 首页
- [ ] API 冒烟集合 `docs/dev/api-smoke/run-all.sh` 端到端跑通(01->19)

## 5. 功能冒烟(浏览器)

- [ ] 登录:admin/admin12345
- [ ] 模型配置:配 DeepSeek + 通义 embedding(密文入库)
- [ ] chat:建 chat app + 流式对话(DeepSeek 回答)
- [ ] RAG:建知识库 + 上传 MD + 选知识库 RAG 对话("根据资料"回答)
- [ ] RAG parser:上传 PDF(走 parser,indexed 或 failed 可见)
- [ ] workflow:建 workflow app + JSON 编辑 DSL + 发布 + 运行(SSE 执行日志)
- [ ] agent:建 agent app + 配 MCP 工具 + 聊天(FC 调工具回答)
- [ ] MCP 工具页:配 server + 发现工具 + 调试调用
- [ ] 日志页:按 app 过滤,展示 token/耗时/错误
- [ ] 用户管理:列表 + 创建用户 + 重置密码

## 6. 安全检查

- [ ] `.env` 未提交(`git check-ignore deployments/.env` 确认 gitignored)
- [ ] 真实 API key 仅存 `deployments/.env`(gitignored),DB 中密文加密
- [ ] `docs/dev/api-smoke/08-llm-chat.sh`(含真 key)已 gitignore
- [ ] 日志无 API key 明文(grep 后端日志确认)
- [ ] 普通用户不能访问 admin 端点(/users /model-providers /mcp-servers 等)

## 7. 备份

- [ ] `bash deployments/scripts/backup-postgres.sh` 生成备份文件
- [ ] 备份保留 7 天(旧备份自动清理)
- [ ] 恢复步骤有文档(脚本输出含恢复命令)

## 8. 版本与文档

- [ ] TASKS.md 完成记录已补
- [ ] CHANGELOG 更新(如有)
- [ ] git tag 打版本(如 v0.1.0-mvp)
- [ ] 关键设计文档(docs/dev/*-design.md)与实现一致

## 9. 回滚预案

- [ ] 知道如何回滚迁移:`make migrate-down`(或 `go run ./cmd/migrate down N`)
- [ ] 知道如何回滚镜像:`docker compose down` + 用旧镜像 `up`
- [ ] 数据库备份可在回滚后恢复:`pg_restore -d hify -1 <file>.dump`

---

## 发布记录

| 版本 | 日期 | 范围 | 备注 |
|---|---|---|---|
| (待填) | | | |
