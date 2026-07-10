# Hify 阶段 0 API 冒烟脚本(P0-QA-001)

> 与 `docs/dev/stage0-api-contracts.md` 一一对应。
> 阶段 0 仅依赖 curl + jq;阶段 0 任何新增 API 必须在此目录补一条冒烟脚本,否则该接口不算完成。

## 快速复现(一键全跑)

前置:后端运行中(`make dev-backend` 或 `/tmp/hify-server` :8080 健康),`deployments/.env` 含通义 embedding key(`DASHSCOPE_EMBEDDING_*`)。

```bash
# 一键全跑(推荐)
bash docs/dev/api-smoke/run-all.sh

# 详细输出(各脚本完整输出)
bash docs/dev/api-smoke/run-all.sh -v

# 跳过 setup-llm(用已有 provider,不重新配置)
bash docs/dev/api-smoke/run-all.sh --skip-setup
```

## 脚本顺序与依赖

| # | 脚本 | 验证 | 写入状态 |
|---|---|---|---|
| 00 | `00-health.sh` | 健康检查(db/redis) | — |
| 01 | `01-auth-login.sh` | 登录,缓存 token | `.token` |
| — | `setup-llm.sh` | 确保真实 LLM provider 就绪(DeepSeek chat + 通义 embedding,从 `.env` 读 key) | `.provider_id` `.deepseek_model_id` `.tongyi_model_id` |
| 02 | `02-me.sh` | 当前用户 | — |
| 03 | `03-provider-list.sh` | provider 列表 | — |
| 04 | `04-provider-create.sh` | 创建 provider + 挂模型 + 密文校验 | `.provider_id` |
| 05 | `05-provider-test.sh` | 连通性测试 + 软删 + name 占用 409 | — |
| 06 | `06-chat-app-create.sh` | 建 chat app | `.app_id` |
| 07 | `07-chat-stream.sh` | SSE 流式对话 + 历史入库 | — |
| 09 | `09-dataset-create.sh` | 建知识库(绑 embedding model) | `.rag_dataset_id` |
| 10 | `10-doc-upload.sh` | 上传 MD → 分段+embedding → indexed | `.rag_doc_id` |
| 11 | `11-rag-chat-stream.sh` | RAG 对话(基于资料回答) | — |
| 12 | `12-apps-crud.sh` | 应用 CRUD(chat only/详情/PATCH/删除) | — |
| 13 | `13-app-preview.sh` | Prompt 调试(单轮 SSE,不入库) | — |
| 14 | `14-app-datasets.sh` | 应用绑定知识库 + 聊天默认检索 | — |
| 15 | `15-retrieval-test.sh` | 知识库检索调试(命中 chunk/score) | - |
| 16 | `16-workflow-crud.sh` | 工作流 CRUD + 版本 + 发布 | - |
| 17 | `17-mcp-discover-call.sh` | MCP server 配置/工具发现/调用 | - |
| 18 | `18-agent-fc.sh` | Agent FC 闭环(建 agent app/配工具/聊天调工具) | - |
| 19 | `19-rag-parser.sh` | RAG parser(md本地/PDF走parser) | - |

**跳过 `08-llm-chat.sh`**:含真实 DeepSeek key,已 gitignore,其验证场景由 04+06+07+11 真实流程覆盖。
**后续接口**按 `NN-domain-action.sh` 追加。

> provider 脚本需要后端设置 `LLM_KEY_ENCRYPTION_KEY` 环境变量(AES-256-GCM master key,`openssl rand -hex 32`),否则创建供应商返回 503 `encryption_unavailable`。

## 环境变量

| 变量 | 默认 | 说明 |
|---|---|---|
| `HIFY_API` | `http://127.0.0.1:8080` | 后端地址 |
| `HIFY_USERNAME` | `admin` | 登录用户 |
| `HIFY_PASSWORD` | `admin12345` | 登录密码 |
| `ENV_FILE` | `<repo>/deployments/.env` | setup-llm 读 key 的 env 文件 |

依赖:`bash`、`curl`、`jq`。

## Key 保护

- 真实 key(DeepSeek / 通义)明文仅存 `deployments/.env`(gitignored)。
- provider 记录经 API 写入 DB,api_key AES-GCM 密文加密。
- `.gitignore` 忽略所有含 id/token 的状态文件 + `08-llm-chat.sh`。
- token 缓存:`.token`(已 gitignore)。