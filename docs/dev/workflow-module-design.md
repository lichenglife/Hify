# Workflow 模块设计(MVP-WF-001 ~ 006)

> 对应 TASKS.md §2.4。上位约束:CLAUDE.md §2.1(7 节点)、§3.4(自研引擎)、§7 红线 7(画布 6 周降级)、§7 红线 8(代码执行 admin-only)、architecture.md §10/§11/§12。
> 模式:module-delivery 六阶段;WF-003 走 JSON 编辑器降级路线(红线 7 预案),聚焦引擎跑通。

---

## 1. 业务定位

工作流 = 人预先画好的节点图(DAG),按顺序确定性执行。与 chat(一问一答)/ agent(LLM 自主决策)互补,适合**固定流程、重复执行、多步骤串联外部系统**的场景(客服分类、报告生成、文档处理)。

## 2. 与其他域关系(architecture §12)

```
apps(type=workflow)── 归 chat 域(§11)
  └─ workflow 域(独立引擎,不读 apps 表,经接口)
       ├─> provider(⚠️ 经接口,LLM 节点)
       ├─> rag(⚠️ 经接口 Retriever,知识检索节点)
       ├─> llm(✅ 类型)
       └─> mcp(⚠️ 经接口,二期)
workflow ❌ user / chat / agent(反向禁止)
```

## 3. 数据模型(迁移 000007)

```sql
-- workflows:工作流定义,版本化。业务主表,软删除。
workflows(id, app_id->apps, name, description, latest_version, active_version, owner_id->users, created_at, updated_at, deleted_at)

-- workflow_versions:DSL 版本(draft/active/archived)。配置数据,硬删除 + CASCADE。
workflow_versions(id, workflow_id->workflows, version, status CHECK, dsl JSONB, created_by->users, created_at)

-- workflow_runs:运行实例。大表(§5.4),不软删,keyset 分页。
workflow_runs(id uuid, workflow_id, version, status CHECK(running/succeeded/failed/canceled), inputs JSONB, outputs JSONB, error_code, error_msg, started_at, finished_at, duration_ms)

-- workflow_run_steps:每节点执行步骤。大表,FK CASCADE runs。
workflow_run_steps(id, run_id->workflow_runs CASCADE, node_id, node_type, step_index, status CHECK, inputs JSONB, outputs JSONB, error_code, error_msg, started_at, finished_at)
```

## 4. DSL 结构

```json
{
  "nodes": [
    {"id":"start","type":"start","data":{"inputs":{}}},
    {"id":"llm1","type":"llm","data":{"model_id":7,"prompt":"总结:{{start.input}}"}},
    {"id":"end","type":"end","data":{}}
  ],
  "edges": [{"source":"start","target":"llm1"},{"source":"llm1","target":"end"}]
}
```

变量引用:`{{node_id.field}}`,引擎解析替换。IF-ELSE 用 source_handle 标分支。

## 5. 节点类型(CLAUDE.md §2.1,7 种)

| 节点 | 作用 | 实现 |
|---|---|---|
| start/end | 入口出口 | 引擎内置 |
| llm | 调 LLM | provider.ResolveByModelID -> StreamChat |
| retrieval | 知识检索 | rag.Retriever.Retrieve |
| http | 外部 API | resty |
| if_else | 条件分支 | 求值选分支 |
| variable_assigner | 变量赋值 | 写上下文 |
| code | 代码执行 | **WF-005 评估,默认延后,admin-only(红线 8)** |

## 6. 执行引擎(WF-002,自研 ~300 行)

goroutine + channel DAG 调度:加载 DSL -> 拓扑排序(检测环)-> 建 run -> 从 start 按边调度 -> 每节点执行(拿上游输出 -> 跑逻辑 -> 写 step -> 推 StepEvent)-> done/failed。

节点执行器接口:`Execute(ctx, node, vars) (vars, error)`,每类节点一个实现。

## 7. SSE 执行日志(WF-006)

`POST /workflows/:id/runs/stream` -> event:step_start/step_end/step_error/done。复用 chat SSE 基建。客户端断开 -> ctx.Done() -> 停止后续节点。

## 8. 画布决策(WF-003)

**路线 B:JSON 编辑器 + 节点列表**(红线 7 降级预案)。先跑通引擎,画布作为增强后续评估。避免单人项目画布陷阱。

## 9. 推进顺序

1. WF-001 域 + 表 + CRUD(本批)
2. WF-002 引擎最小 DAG(start->llm->end)
3. WF-004 LLM 节点(最小闭环)
4. WF-006 SSE 日志
5. WF-003 JSON 编辑器
6. WF-004 其余节点
7. WF-005 代码执行评估(延后)

## 10. 变更记录

- **2026-07-08**:首版。WF-003 定 JSON 编辑器降级路线。
