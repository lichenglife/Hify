# 阶段 0 浏览器端到端冒烟(P0-QA-002)

> 对应 TASKS.md P0-QA-002。在真实浏览器中走查阶段 0 全流程:登录 → 配模型 → 聊天 → 上传文档 → RAG 问答。
> API 链路已由 `run-all.sh`(P0-QA-001)验证;本文档是浏览器 UI 层的端到端走查。

---

## 1. 环境准备

### 1.1 启动后端

```bash
# 方式 A(推荐):持久化启动脚本(加载 .env + 动态容器 IP)
make dev-backend

# 方式 B:二进制直跑(联调长跑,避免 go run 源码变更退出)
cd backend && go build -o /tmp/hify-server ./cmd/server
set -a; . deployments/.env; set +a
PG_IP=$(docker inspect deployments-postgres-1 --format '{{(index .NetworkSettings.Networks "deployments_default").IPAddress}}')
REDIS_IP=$(docker inspect deployments-redis-1 --format '{{(index .NetworkSettings.Networks "deployments_default").IPAddress}}')
export DATABASE_URL="postgres://hify:hify@$PG_IP:5432/hify?sslmode=disable"
export REDIS_URL="redis://$REDIS_IP:6379"
/tmp/hify-server
```

验证:`curl http://127.0.0.1:8080/api/health` → `{"status":"ok","db":"ok","redis":"ok"}`。

### 1.2 启动前端(打真后端)

```bash
cd web
VITE_USE_MOCK=false pnpm dev
# 输出 Local: http://localhost:5173/ (若端口被占会自动换 5174)
```

> `VITE_USE_MOCK=false` 关闭 MSW mock,走 vite proxy `/api` → `:8080` 真后端。
> 已验证:vite proxy 转发 `/api/health`、`/api/auth/login` 正常。

### 1.3 浏览器打开

访问 vite 输出的 Local 地址(如 `http://localhost:5174/`)。自动跳转登录页。

### 1.4 LLM provider 就绪(若 DB 无)

浏览器登录后,进入「模型配置」页(admin),确保:
- 一个 **DeepSeek chat** provider(api_key + base_url + `deepseek-v4-pro` llm model,enabled)。
- 一个 **通义 embedding** provider(api_key + base_url + `text-embedding-v3` embedding model,dim=1024,enabled)。

> 或用 `bash docs/dev/api-smoke/setup-llm.sh` 自动就绪(从 `.env` 读 key)。

---

## 2. 冒烟步骤

每步标注:操作 → 预期 → 通过标记。

### 步骤 1:登录

- **操作**:用户名 `admin` / 密码 `admin12345`,点登录。
- **预期**:跳转首页;顶栏显示 `admin` + 角色标签。
- 通过:[ ]

### 步骤 2:配置 DeepSeek chat 模型(若未配)

- **操作**:进入「模型配置」→ 新建供应商:
  - name: `deepseek`(任意)
  - type: `openai_compat`
  - base_url: `https://api.deepseek.com/v1`
  - api_key: `sk-...(真实 DeepSeek key)`
  - 挂 model:`deepseek-v4-pro` / `llm` / enabled
- **预期**:列表显示供应商(`api_key` 只显示 `***末4位`);详情含 model。
- 通过:[ ]

### 步骤 3:创建 chat 应用

- **操作**:进入「应用」→ admin 新建(或用已有 `deepseek知识问答`)。
  - name: `deepseek知识问答`
  - type: `chat`
  - provider_model: 选 DeepSeek `deepseek-v4-pro`
  - system_prompt: `你是 Hify 助手,简洁回答`
- **预期**:应用列表含新建项。
- 通过:[ ]

### 步骤 4:普通对话(非 RAG)

- **操作**:进入「聊天」→ 选 app `deepseek知识问答` → 新建会话 → 输入"你好,介绍一下你自己"→ 发送。
- **预期**:消息流式出现(SSE,逐字);助手回复正常;消息列表含 user + assistant。
- 通过:[ ]

### 步骤 5:配置通义 embedding 模型(若未配)

- **操作**:「模型配置」→ 新建供应商:
  - name: `tongyi-embed`(任意)
  - type: `openai_compat`
  - base_url: `https://dashscope.aliyuncs.com/compatible-mode/v1`
  - api_key: `sk-...(真实通义 key)`
  - 挂 model:`text-embedding-v3` / `embedding` / embedding_dim `1024` / enabled
- **预期**:详情含 embedding model,dim=1024。
- 通过:[ ]

### 步骤 6:创建知识库

- **操作**:进入「知识库」→ 新建:
  - name: `产品手册`
  - embedding 模型:选 `tongyi / text-embedding-v3 (1024)`
- **预期**:列表显示知识库,维度 1024,文档数 0。
- 通过:[ ]

### 步骤 7:上传文档

- **操作**:点知识库进入详情 → 上传 Markdown(如 `退款流程.md`,内容含退款步骤 + 修改密码说明)。
- **预期**:文档列表显示;status 从 pending → indexed;chunk_count > 0。
- 通过:[ ]

### 步骤 8:RAG 对话

- **操作**:回「聊天」→ 选 app → 新建会话 → 右侧「知识库」多选勾选 `产品手册` → 输入"退款流程是什么?"→ 发送。
- **预期**:助手回复以"根据资料"或类似措辞开头,准确复述上传文档的退款步骤(非自由发挥)。
- 通过:[ ]

### 步骤 9:RAG 多轮(同会话连续提问)

- **操作**:在同一会话继续问"那怎么改密码?"。
- **预期**:助手基于资料回答修改密码步骤(不再 400;commit 79e77bf 修复了空 assistant 历史触发 DeepSeek 400 的 bug)。
- 通过:[ ]

### 步骤 10:错误态

- **操作 A**:上传 `.pdf` 文件 → 预期 400 `unsupported_file_type` 提示。
- **操作 B**:普通用户(非 owner)尝试删除他人知识库 → 预期 403 `forbidden`。
- 通过:[ ]

---

## 3. 验收标准

全部步骤通过 = 阶段 0 浏览器端到端冒烟通过:

- [x] 前端可达 + vite proxy 连后端(已验证:`/api/health` + `/api/auth/login` 通)
- [ ] 步骤 1-10 全部通过(人工走查)

> API 层全链路已由 `run-all.sh` 自动验证(P0-QA-001);本文档是 UI 层补充走查。
> 已知限制:`openaiProvider` 未开 `StreamOptions.IncludeUsage`(OpenAI 末帧 usage,DeepSeek 默认发,不影响功能)。

---

## 4. 走查记录

| 日期 | 走查人 | 结果 | 备注 |
|---|---|---|---|
| 2026-07-07 | (待人工) | — | 前端 + 后端已就绪,API 链路 run-all 验证通过 |

---

## 变更记录

- **2026-07-07**:首版。前端 vite proxy 验证通;冒烟步骤文档化;LLM provider 就绪方式说明。
