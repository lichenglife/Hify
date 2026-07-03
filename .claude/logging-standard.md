# Hify 日志规范

> 适用范围：后端服务、worker、LLM 调用、Parser 调用、任务执行。  
> 统一库：只使用标准库 `log/slog`。

## 必须

- 日志必须结构化，不用拼接长字符串承载字段。
- 请求入口记录一次请求摘要：method、path、status、latency_ms、request_id、user_id。
- 业务 service 只记录关键业务节点，如任务开始/完成、状态迁移、外部调用结果。
- 错误只在边界层记录一次；下层返回 wrapped error，不重复刷日志。
- LLM 调用日志记录 provider、model、token、latency_ms、status、error_code，不记录完整 prompt。
- worker 日志记录 task_type、task_id、attempt、status、latency_ms。
- 所有可关联日志尽量带：`request_id`、`user_id`、`domain`、`operation`。

## 推荐字段

- 通用：`request_id`、`user_id`、`domain`、`operation`、`latency_ms`。
- 业务：`app_id`、`dataset_id`、`document_id`、`workflow_id`、`conversation_id`。
- LLM：`provider`、`model`、`prompt_tokens`、`completion_tokens`、`total_tokens`、`cost_microusd`。
- 错误：`error_code`、`error_kind`、`retryable`。

## 禁止

- 禁止记录 API Key、密码、password_hash、provider key 明文、JWT、Cookie。
- 禁止记录完整 Prompt、完整模型输出、上传文档全文、embedding 向量。
- 禁止在 repo 层为每条 SQL 打业务日志；慢查询交给 DB / ORM 观测。
- 禁止 `fmt.Sprintf` 拼接结构化字段后再传给 slog。
- 禁止同一个错误在 repo、service、handler 多层重复记录。

## AI 执行检查清单

- [ ] 使用 `slog`，没有新增其他日志库。
- [ ] 日志字段结构化，关键字段没有藏在 message 中。
- [ ] 没有敏感信息、完整 Prompt、文档全文、向量。
- [ ] 错误只在 handler / middleware / worker 边界记录一次。
- [ ] LLM 日志符合 `.claude/llm-reliability.md` 的可观测性要求。
