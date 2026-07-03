# Hify 数据库迁移

本目录使用 [`golang-migrate`](https://github.com/golang-migrate/migrate) 管理 Postgres 迁移。

## 命名约定

- 文件名格式：`NNNNNN_<snake_case_summary>.up.sql` / `.down.sql`，序号 6 位 0 填充。
- 例：`000001_create_users.up.sql`、`000001_create_users.down.sql`。
- 每个数据库变更必须同时提供 `up` 与 `down` 两个文件；不可执行的 `down` 写入注释说明。
- 索引、扩展开启等非数据破坏性操作可以放在同一迁移；DDL/DML 拆分时按业务粒度。

## 本地运行

在 `backend/` 目录执行：

```bash
# 应用全部未执行迁移
make migrate-up

# 回退最近一次迁移
make migrate-down

# 查看当前迁移版本与状态
make migrate-status
```

底层命令使用 `go run`，无需额外安装 `migrate` 二进制；
连接串读取自环境变量 `DATABASE_URL`（默认匹配 `deployments/.env.example`）。

## 注意事项

- 迁移文件 **只允许追加**，不修改已合并的历史迁移。
- 破坏性迁移（删除字段/表）必须在 PR 说明中标注备份要求。
- 迁移脚本不得依赖运行时业务代码。
- pgvector 等扩展通过单独迁移启用，见 P0-DB-002。

## 数据库初始化（P0-DB-002）

容器首次启动时，Postgres 镜像会执行 `/docker-entrypoint-initdb.d/*.sql`。
我们将 `deployments/postgres/init/000-extensions.sql` 挂载到该目录，
保证空库一启动就具备 pgvector：

```sql
CREATE EXTENSION IF NOT EXISTS vector;
```

业务表 schema 仍由本目录下的迁移文件管理。
对已存在的数据库（未走 docker init），执行 `make migrate-up`
也会通过 `000001_enable_extensions.up.sql` 启用扩展，二者幂等不冲突。
