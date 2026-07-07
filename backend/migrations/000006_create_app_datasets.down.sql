-- 000006_create_app_datasets.down.sql
-- 回退 app_datasets 关系表。

DROP INDEX IF EXISTS idx_app_datasets_dataset;
DROP TABLE IF EXISTS app_datasets;
