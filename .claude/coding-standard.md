# Hify 编码规范

> 适用范围：Go 后端、Vue 前端、Parser 与测试代码。  
> 配套约束：`.claude/code-organization.md`、`.claude/llm-reliability.md`。

## 必须

- Go 使用 1.22+，提交前通过 `gofmt`、`go vet`，有条件时运行 `golangci-lint run`。
- service / repo / 外部调用函数的第一个参数必须是 `ctx context.Context`。
- HTTP 请求链路必须传递 `c.Request.Context()`，禁止丢弃上游取消信号。
- Go 错误包装使用 `%w`，业务判断使用 `errors.Is` / `errors.As`。
- repo 层必须 `db.WithContext(ctx)`，不得泄漏 GORM 原始 not found 错误到 handler。
- handler 只做参数绑定、调用 service、返回响应；业务规则放 service。
- model 与 DTO 必须分离；禁止直接返回 GORM model。
- 外部 LLM 调用必须经 `provider.Service.Get(ctx, name)` 获取已包装 provider。
- Vue 使用 Vue 3 + Composition API + `<script setup>`；接口调用统一封装在 `web/src/api/`。
- 新依赖必须说明收益、替代方案和维护成本，默认优先标准库与项目已选型库。

## 禁止

- 禁止在请求路径中 `panic`；异常统一返回错误。
- 禁止在请求路径中使用 `context.Background()` 或无超时外部调用。
- 禁止新增 zap / logrus / zerolog；日志只用 `log/slog`。
- 禁止业务域直接 import 其他域的具体 `Service` 类型；跨域能力由调用方声明 interface。
- 禁止为了“未来可能需要”引入重框架、复杂抽象、代码生成链路或新中间件。
- 禁止把密钥、密码、完整 Prompt、文档全文、向量写入会被日志打印的结构。

## 测试规则

- service 单元测试通过接口 fake / mock 隔离外部依赖。
- repo 集成测试必须显式标记或隔离真实数据库依赖。
- LLM、HTTP、Parser 等外部依赖测试默认使用 fake，不访问真实网络。
- bug fix 应优先补回归测试；复杂 workflow / agent 逻辑至少覆盖成功、失败、取消三类路径。

## AI 执行检查清单

- [ ] 所有新增 Go 文件可 `gofmt`。
- [ ] 请求链路没有丢失 `ctx`。
- [ ] 没有裸调外部 LLM SDK。
- [ ] 没有新增未解释的第三方依赖。
- [ ] handler / service / repo 职责没有混淆。
- [ ] 敏感信息不会进入日志、错误响应或测试快照。
