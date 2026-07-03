# Hify 阶段 0 API 冒烟脚本

> 与 `docs/dev/stage0-api-contracts.md` 一一对应。  
> 阶段 0 仅依赖 curl + jq；阶段 0 任何新增 API 必须在此目录补一条冒烟脚本，否则该接口不算完成。

## 目录约定

- `lib.sh`：通用环境变量与 helper（base URL、token 缓存、JSON pretty）。
- `00-health.sh`：健康检查。
- `01-auth-login.sh`：登录、保存 token。
- `02-me.sh`：当前用户。
- `03-provider-list.sh`：列出模型供应商（需 token）。
- `04-provider-create.sh`：创建供应商 + 挂 llm 模型 + 详情；写入 `.provider_id` / `.provider_name`。
- `05-provider-test.sh`：连通性测试 + 软删 + 同名重建（依赖 04）。
- `06-chat-app-create.sh`：创建 chat app（admin,复用 04 的 llm model）；写入 `.app_id`。
- `07-chat-stream.sh`：建会话 → SSE `/chat/stream` → 列历史消息（依赖 06）。
- 后续接口按 `NN-domain-action.sh` 追加。

> provider 脚本需要后端设置 `LLM_KEY_ENCRYPTION_KEY` 环境变量（AES-256-GCM master key,`openssl rand -hex 32`），否则创建供应商返回 503 `encryption_unavailable`。

## 运行方式

依赖：`bash`、`curl`、`jq`。

```bash
# 启动后端（参考 backend/Makefile run）
DATABASE_URL=postgres://hify:hify@127.0.0.1:5432/hify?sslmode=disable \
REDIS_URL=redis://127.0.0.1:6379 \
JWT_SECRET=dev-secret \
make -C backend run

# 在另一个终端执行：
cd docs/dev/api-smoke
./00-health.sh
./01-auth-login.sh   # 会写入 .token
./02-me.sh
```

环境变量覆盖：

| 变量 | 默认值 |
|------|--------|
| `HIFY_API` | `http://127.0.0.1:8080` |
| `HIFY_USERNAME` | `admin` |
| `HIFY_PASSWORD` | `admin123` |

token 缓存：`docs/dev/api-smoke/.token`（已在 `.gitignore` 忽略，下方一并提交）。