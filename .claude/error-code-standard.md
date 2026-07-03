# Hify 错误码规范

> 适用范围：API 错误响应、业务域错误、上游依赖错误映射。  
> 目标：对用户稳定、对日志可检索、对代码保留 wrapped error chain。

## 错误响应格式

所有 API 错误统一返回：

```json
{
  "error": {
    "code": "dataset_not_found",
    "message": "dataset not found",
    "request_id": "req_xxx"
  }
}
```

可选字段：

```json
{
  "error": {
    "code": "validation_failed",
    "message": "validation failed",
    "request_id": "req_xxx",
    "field_errors": [{"field": "name", "message": "required"}],
    "details": {"status": "indexed"}
  }
}
```

## 必须

- 错误码使用稳定 `snake_case`，不得包含 Go 包名、函数名、数据库表名细节。
- 域内 sentinel error 放在 `errors.go`，如 `ErrDatasetNotFound`。
- repo 层把 `gorm.ErrRecordNotFound` 转成域错误。
- service 层保留错误链：`fmt.Errorf("xxx: %w", err)`。
- HTTP 映射集中在平台层辅助包中处理，handler 不散落 switch HTTP 状态。
- 未预期错误对外统一为 `internal_error`，内部日志保留真实错误。

## 常用错误码

- 通用：`validation_failed`、`unauthorized`、`forbidden`、`not_found`、`conflict`、`internal_error`。
- 限流/上游：`rate_limited`、`provider_unavailable`、`llm_timeout`、`llm_rate_limited`、`parser_unavailable`。
- 业务：`app_not_found`、`dataset_not_found`、`document_not_found`、`workflow_not_found`、`workflow_run_failed`、`api_key_invalid`。

## 禁止

- 禁止把 `err.Error()` 原样返回给用户作为未预期错误 message。
- 禁止错误码频繁改名；改名视为 API 兼容性变更。
- 禁止在错误响应中返回 SQL、密钥、内部 URL、堆栈。
- 禁止在业务域错误里绑定 HTTP 状态码；业务域不理解 HTTP。

## AI 执行检查清单

- [ ] 新业务错误定义在本域 `errors.go`。
- [ ] repo 已转换底层 not found / constraint 错误。
- [ ] service 使用 `%w` 保留错误链。
- [ ] HTTP 状态码和错误码有集中映射。
- [ ] 对外 message 不泄漏内部实现和敏感数据。
