-- 000006_create_app_datasets.up.sql
-- app_datasets 关系表:应用绑定知识库(MVP-APP-003)。
-- 归 chat 域(apps 归 chat,关联表随主表;rag 不感知 app,§11)。
-- 多对多:一个 app 可绑多个 dataset;一个 dataset 可被多个 app 引用。
--
-- 关键决策(见 docs/dev/app-crud-design.md §MVP-APP-003):
--   * 复合主键 (app_id, dataset_id),无单独 id(纯关系表)。
--   * 双 FK:app 删(软删)不连带删绑定(保留以便恢复);dataset 硬删 CASCADE 连带删绑定。
--   * 无唯一约束外的索引:主键已覆盖 (app_id, dataset_id) 查询;
--     反查"哪些 app 绑了某 dataset"用 (dataset_id, app_id) 索引(删 dataset 前查 in_use 用)。

CREATE TABLE IF NOT EXISTS app_datasets (
    app_id      BIGINT  NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
    dataset_id  BIGINT  NOT NULL REFERENCES datasets(id) ON DELETE CASCADE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (app_id, dataset_id)
);

-- 反查:某 dataset 被哪些 app 绑定(rag 删 dataset 前 / provider in_use 检查用)。
CREATE INDEX IF NOT EXISTS idx_app_datasets_dataset
    ON app_datasets (dataset_id);
