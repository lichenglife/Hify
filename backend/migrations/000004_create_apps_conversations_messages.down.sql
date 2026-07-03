-- 000004_create_apps_conversations_messages.down.sql
-- 回退 Chat 域三张表(会丢失会话与消息,仅本地开发)。
-- 先删 messages,再 conversations,再 apps(依赖反向顺序)。

DROP INDEX IF EXISTS idx_messages_user_created;
DROP INDEX IF EXISTS idx_messages_app_created;
DROP INDEX IF EXISTS idx_messages_conversation_created;
DROP TABLE IF EXISTS messages;

DROP INDEX IF EXISTS idx_conversations_user_created;
DROP INDEX IF EXISTS idx_conversations_app_created;
DROP TABLE IF EXISTS conversations;

DROP INDEX IF EXISTS idx_apps_provider_model_id;
DROP INDEX IF EXISTS idx_apps_created;
DROP INDEX IF EXISTS idx_apps_owner_created;
DROP TABLE IF EXISTS apps;
