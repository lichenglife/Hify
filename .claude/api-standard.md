# Hify API 规范

> 适用范围：Gin REST API、SSE 流式接口、OpenAPI 注释。  
> 配套约束：`.claude/code-organization.md`、`.claude/error-code-standard.md`、`.claude/logging-standard.md`。

## 路由

- API 统一挂载在 `/api`。
- 资源路径使用复数名词与 kebab-case：`/api/datasets`、`/api/model-providers`。
- ID 参数使用 `:id`；嵌套资源不得超过两层，复杂查询改用 query 参数。
- SSE 路径必须明确表达 stream，如 `/api/apps/:id/chat/stream`。
- handler 只注册本域路由：`func (h *Handler) Register(rg *gin.RouterGroup)`。

## 请求与响应

- DTO 命名使用 `XxxReq` / `XxxResp`；JSON 字段使用 `snake_case`。
- 请求 DTO 必须写 `binding` tag；禁止在 handler 中手写零散校验替代结构化校验。
- 响应禁止返回 GORM model、密钥、密码 hash、provider api key 明文、内部错误栈。
- 成功响应可以直接返回业务对象；错误响应必须走统一错误 envelope。

## HTTP 状态码

- `200`：查询、更新、普通操作成功。
- `201`：创建成功。
- `204`：删除成功且无响应体。
- `400`：参数格式或 binding 失败。
- `401`：未登录或 API Key 无效。
- `403`：已认证但无权限。
- `404`：资源不存在或不可见。
- `409`：唯一约束、状态冲突、重复操作。
- `422`：JSON 合法但业务语义不可处理。
- `429`：限流或 provider 配额限制。
- `500`：未预期内部错误。
- `503`：LLM、Parser、Redis 等上游不可用。

## 分页

- 大表默认使用 keyset pagination，排序必须带 `id` 作为稳定兜底。
- 小配置表可使用 `page` / `page_size`，但 `page_size <= 100`。
- 禁止无分页列表接口；禁止对大表深 `OFFSET`。
- 分页和索引规则必须符合 `docs/dev/database-design-spec.md`。

## SSE

- Gin handler 使用 `c.Stream()` 写事件；service 返回只读 channel 或明确的 stream 抽象。
- 生产者负责关闭 channel，并监听 `ctx.Done()`。
- SSE 事件必须包含类型；错误事件不得泄漏内部栈或密钥。
- Caddy 代理 SSE 时必须保持 `flush_interval -1`。

## OpenAPI

- 新增或修改 API 时同步更新 swaggo 注释。
- DTO 字段说明必须能解释业务含义、是否必填和枚举值。

## AI 执行检查清单

- [ ] 路由是 `/api` 下的复数 kebab-case 资源。
- [ ] DTO 使用 `snake_case` JSON tag 与 binding tag。
- [ ] handler 没有业务规则、SQL 或跨域具体类型调用。
- [ ] 错误响应走统一 envelope。
- [ ] 列表接口有分页、稳定排序和对应索引。
- [ ] SSE 监听取消并由生产者关闭流。
