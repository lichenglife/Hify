-- 000003_create_model_providers.down.sql
-- 回退模型供应商两张表。注意:会丢失已配置的供应商与模型,仅用于本地开发。
-- 先删 provider_models(引用 model_providers),再删 model_providers。

DROP INDEX IF EXISTS idx_provider_models_provider;
DROP INDEX IF EXISTS uq_provider_models_default;
DROP INDEX IF EXISTS uq_provider_models_provider_name_cap;
DROP TABLE IF EXISTS provider_models;

DROP INDEX IF EXISTS idx_model_providers_owner_created;
DROP INDEX IF EXISTS uq_model_providers_name;
DROP TABLE IF EXISTS model_providers;
