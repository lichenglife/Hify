# Hify 发布规范

> 适用范围：本地 Docker Compose 部署、版本 tag、发布说明、回滚。  
> 原则：单人维护可执行，优先可靠，不追求复杂发布平台。

## 发布前检查

- 工作区无意外变更；确认本次发布包含的 commit。
- 后端可运行：`go test ./...`，有条件时运行 `go vet ./...` 与 `golangci-lint run`。
- 前端存在时运行 lint / build。
- 数据库迁移已 review，破坏性迁移已有备份说明。
- Docker Compose 关键服务可启动。
- SSE 聊天、登录、RAG 检索、Workflow 基础链路按当前阶段做冒烟。

## 发布说明

发布说明至少包含：

- Added：新增能力。
- Changed：行为变化。
- Fixed：修复。
- Breaking：破坏性变化。
- Migration：数据库 / 配置 / 部署步骤。
- Known issues：已知问题。

## Tag

- 使用 `vX.Y.Z` annotated tag。
- 未经用户明确要求，AI 不自动创建 tag、不 push。
- tag 前确认版本号符合 `.claude/versioning-standard.md`。

## 回滚

- 应用回滚：切回上一版本镜像或二进制。
- 数据库回滚：默认从备份恢复，不依赖 down migration。
- 发布前如有破坏性迁移，必须先做 Postgres 备份。

## 禁止

- 禁止测试失败仍标记发布完成。
- 禁止没有迁移说明就发布破坏性 DB 变更。
- 禁止为了发布引入 K8s / Helm / 复杂 CI，除非 `CLAUDE.md` 已更新。
- 禁止把 Redis 当作必须备份的数据源。

## AI 执行检查清单

- [ ] 版本号和 tag 规则正确。
- [ ] 测试、构建、迁移检查已执行或明确说明跳过原因。
- [ ] 发布说明包含 Breaking 和 Migration。
- [ ] 已说明回滚方式和 DB 备份要求。
- [ ] 未经用户要求没有自动 tag / push。
