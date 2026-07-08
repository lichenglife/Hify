-- 000007_create_workflows.down.sql
-- 回退 Workflow 域四张表(会丢失工作流/版本/运行日志,仅本地开发)。
-- 依赖反向顺序:steps -> runs -> versions -> workflows。

DROP INDEX IF EXISTS idx_wf_steps_run_index;
DROP TABLE IF EXISTS workflow_run_steps;

DROP INDEX IF EXISTS idx_wf_runs_status;
DROP INDEX IF EXISTS idx_wf_runs_workflow_started;
DROP TABLE IF EXISTS workflow_runs;

DROP INDEX IF EXISTS idx_wf_versions_status;
DROP INDEX IF EXISTS idx_wf_versions_workflow;
DROP TABLE IF EXISTS workflow_versions;

DROP INDEX IF EXISTS idx_workflows_app_id;
DROP INDEX IF EXISTS idx_workflows_created;
DROP INDEX IF EXISTS idx_workflows_owner_created;
DROP TABLE IF EXISTS workflows;
