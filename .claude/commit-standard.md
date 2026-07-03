# Hify Commit 规范

> 适用范围：Git commit message、变更拆分、提交说明。  
> 原则：让单人维护和 AI review 快速看懂“改了什么、为什么改”。

## 格式

使用简化 Conventional Commits：

```text
<type>(optional-scope): <subject>

<body>
```

常用 type：

- `feat`：新功能。
- `fix`：缺陷修复。
- `docs`：文档。
- `refactor`：不改变行为的重构。
- `test`：测试。
- `chore`：杂项维护。
- `build`：构建、依赖、Docker。
- `ci`：CI 配置。

示例：

```text
feat(rag): add document indexing task
fix(api): return stable error code for missing dataset
docs: add database design spec
```

## 必须

- subject 使用祈使/描述动作的短句，首字母小写，不以句号结尾。
- 非显而易见变更必须在 body 说明原因。
- 涉及迁移、配置、部署、兼容性时必须在 body 写影响。
- 每个 commit 聚焦一个主题；不要混合无关格式化和功能变更。
- Claude Code 代提交时，按环境要求追加 Co-Authored-By。

## 禁止

- 禁止提交信息只写 `update`、`fix bug`、`wip`、`misc`。
- 禁止把 secrets、真实密钥、生产日志提交进历史。
- 禁止把大规模格式化与业务修改混在同一 commit。
- 禁止未经用户要求自动 commit 或 push。

## AI 执行检查清单

- [ ] type 能准确描述变更类别。
- [ ] scope 如存在，使用业务域或模块名。
- [ ] subject 简短明确，无句号。
- [ ] body 说明了非显然原因和迁移/部署影响。
- [ ] commit 前确认没有 secrets 和无关文件。
