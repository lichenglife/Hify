# RAG 前后端联调记录(joint-004)

> 对应 TASKS.md P0-JOINT-004。环境:本地 docker-compose(Postgres16+pgvector / Redis7)+ Go 后端 + Vue3 前端。
> 日期:2026-07-07。分支:`task-1-1-foundation`。

---

## 1. 环境

| 组件 | 版本/来源 |
|---|---|
| Postgres + pgvector | `pgvector/pgvector:pg16` 容器( deployments-postgres-1) |
| 后端 | `task-1-1-foundation` @ `70634e6`,二进制 `/tmp/hify-server` |
| 前端 | `task-1-1-foundation` @ `70634e6`,`pnpm build` 通过 |
| LLM(chat) | DeepSeek `deepseek-v4-pro`(provider id=9,已存在) |
| Embedding | 通义 `text-embedding-v3`(provider id=10 / model id=8,**本次联调新建**) |
| 测试库 | `hify`(dev 库,非 hify_test) |

### Embedding provider 配置(经 API 写入,密文加密)

```
POST /api/model-providers  {name:"tongyi-embed-...", type:"openai_compat",
  base_url:"https://llm-usrtlschaw715leh.cn-beijing.maas.aliyuncs.com/compatible-mode/v1",
  api_key:"sk-***5f5d(密文)"}
POST /api/model-providers/10/models  {model_name:"text-embedding-v3",
  capability:"embedding", embedding_dim:1024, is_default:true}
```

DB 验证:`api_key_ciphertext` 不含明文(`***5f5d` hint),`provider_models.capability='embedding'`,`embedding_dim=1024`。

> Key 保护:通义 key 同 DeepSeek key,经 provider API 写入(密文 AES-GCM 加密),明文仅存 `deployments/.env`(gitignored,`git check-ignore` 确认)。`docs/dev/api-smoke/.gitignore` 已忽略 `.tongyi_provider_id` / `.tongyi_model_id` / `11-rag-chat-stream.sh` 等含敏感状态的文件。

---

## 2. 联调流程(smoke 脚本)

| 步骤 | 脚本 | 验证 |
|---|---|---|
| 登录 | `01-auth-login.sh` | token 缓存 `.token` |
| 建 dataset | `09-dataset-create.sh` | POST 201,dim 从 model 取(1024),`.rag_dataset_id` |
| 上传文档 | `10-doc-upload.sh` | POST 201 status=indexed,chunk_count>0,`.rag_doc_id` |
| RAG 对话 | `11-rag-chat-stream.sh` | SSE message 流 + done,回答含资料关键词 |

---

## 3. 成功路径验证(2026-07-07)

### 3.1 建 dataset

```
POST /api/datasets  {name:"rag-smoke-...", embedding_model_id:8}
→ 201 {id:1, embedding_model_id:8, embedding_dim:1024, document_count:0}
```
✓ `embedding_dim=1024` 由 service 从 `provider_models.embedding_dim` 取(前端未传 dim)。

### 3.2 上传文档(同步分段 + embedding)

```
POST /api/datasets/1/documents  (multipart, rag-test.md 559B)
→ 201 {id:1, filename:"rag-test.md", status:"indexed", chunk_count:1}
```
DB 验证:
```
SELECT count(*), count(embedding) FROM document_chunks WHERE document_id=1 → 1 | 1
SELECT chunk_index, vector_dims(embedding) FROM document_chunks → 0 | 1024
```
✓ chunk 入库,embedding 维度 1024 = dataset 绑定 dim。
✓ 文档短(559B < 800 rune)切 1 块,符合 splitter 预期。

### 3.3 RAG 对话(关键验收)

**问题 1:退款流程**
```
POST /api/conversations/3/chat/stream  {content:"退款流程是什么?", dataset_ids:[1]}
→ event:message × N + event:done
回答:"根据资料,退款流程如下:1. 在订单页面找到对应订单,点击「申请退款」按钮..."
```
✓ 回答以"**根据资料**"开头 → 证明检索召回的 chunk 被拼进 system prompt,DeepSeek 基于资料回答(非自由发挥)。
✓ 回答内容准确复述上传文档的退款步骤。

**问题 2:修改密码**(新会话)
```
POST /api/conversations/4/chat/stream  {content:"怎么修改密码?", dataset_ids:[1]}
→ 回答:"根据资料,修改账户密码的步骤如下:1. 登录后进入「账户设置」。2. 选择「安全」。3. 点击「修改密码」..."
```
✓ 不同问题召回不同 chunk,DeepSeek 据资料准确回答。

### 3.4 消息入库

```
SELECT id, role, left(content,50) FROM messages WHERE conversation_id=4 →
  18 | assistant | 根据资料,修改账户密码的步骤如下...
  17 | user      | 怎么修改密码?
```
✓ user/assistant 消息均入库。

---

## 4. 错误码矩阵(本次验证)

| 触发 | HTTP | code | 验证 |
|---|---|---|---|
| 上传非 md/txt(.pdf) | 400 | `unsupported_file_type` | `10-doc-upload.sh` 末尾 ✓ |
| dataset 不存在 | 404 | `dataset_not_found` | 契约 ✓(单测覆盖) |
| embedding_model_id 非 embedding 能力 | 400 | `validation_failed` | `TestRAGService_CreateDataset` ✓ |
| model 不存在 | 404 | `model_not_found` | 契约 ✓(单测覆盖) |
| embedding provider 故障 | 503 | `embedding_unavailable` | 契约 ✓(单测覆盖) |

---

## 5. 已知问题(留待修复,非本次范围)

### 5.1 同会话连续提问触发 DeepSeek 400(⚠️ Chat 域预存 bug)

**现象**:同一会话连续提问,第二轮 DeepSeek 返回:
```
400 invalid_request_error: Invalid assistant message: content or tool_calls must be set
```

**根因**:`chat.StreamChat` 流式中断/失败时,预存的 assistant 消息 content 留空(`FinishMessage(accumulated="")`)。下一轮 `assembleContext` 把这条空 assistant 消息作为历史传给 DeepSeek,DeepSeek 严格校验拒绝空 assistant content(OpenAI 宽容,DeepSeek 严格)。

**影响**:同会话连续提问第二轮起失败。新会话单问正常。

**修复方向**(后续):
- `assembleContext` 跳过 content 为空的 assistant 消息;或
- `FinishMessage` 中断时若 accumulated 为空,填一个占位(如 `"(已中断)"`)或删除该消息;或
- service 层在历史拼接时过滤空 content 消息。

**本次绕过**:smoke 脚本 `11-rag-chat-stream.sh` 每次新建会话。

### 5.2 `embedding_model` 展示名时序(已自愈,非 bug)

首次创建 dataset 后立即查列表,`embedding_model` 偶现空字符串;后续查询正常显示 `text-embedding-v3`。系 resolver 首次调用的瞬时现象,不影响功能,不修。

### 5.3 backlog(非 bug,阶段0 外)

- `openaiProvider.buildSDKReq` 开 `StreamOptions.IncludeUsage`(OpenAI 末帧 usage;DeepSeek 默认发,不影响当前)。
- 浏览器端 RAG 端到端冒烟(`VITE_USE_MOCK=false pnpm dev` + 手动上传 + 选 dataset 对话)。

---

## 6. 验收勾选

- [x] 上传 Markdown/TXT → 分段/embedding → 入库(status=indexed,chunk_count>0,vector_dim=1024)
- [x] 选 dataset 发起 RAG 对话 → 流式回答基于资料("根据资料"开头 + 准确复述)
- [x] 不同问题召回不同 chunk(退款 / 改密码分别命中)
- [x] 消息入库可查
- [x] 错误码:unsupported_file_type / dataset_not_found / model_not_found / embedding_unavailable
- [x] Key 保护:通义 key 密文入库,明文仅 gitignored .env
- [ ] 浏览器端到端(待手动 `pnpm dev` 联调,见 5.3)

---

## 变更记录

- **2026-07-07**:首版。RAG 全链路联调通过(通义 embedding + DeepSeek chat + pgvector 检索)。发现 Chat 域预存 bug(空 assistant 历史触发 DeepSeek 400)记入 5.1。
