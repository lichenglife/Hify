//go:build integration

// Package internal 集成测试:验证 apps / conversations / messages 迁移(000004)
// 在真实 Postgres 上的约束、索引、级联、幂等性。
//
// 运行:
//
//	DATABASE_URL=postgres://hify:hify@127.0.0.1:5432/hify_test?sslmode=disable \
//	go test ./internal/... -tags=integration -run TestChatMigration -count=1
//
// 复用 provider_migration_integration_test.go 的 migrateUp/seedUser/insertProvider helper(同 package)。
package internal

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
)

// insertProviderModel 在 provider_models 插一条 llm model,返回 id。供 apps.provider_model_id 引用。
func insertProviderModel(t *testing.T, db *sql.DB, providerID int64, name string) int64 {
	t.Helper()
	var id int64
	err := db.QueryRow(`
		INSERT INTO provider_models (provider_id, model_name, capability)
		VALUES ($1, $2, 'llm') RETURNING id`, providerID, name).Scan(&id)
	if err != nil {
		t.Fatalf("insert provider_model %q: %v", name, err)
	}
	return id
}

// insertApp 插一条 chat app,返回 id。
func insertApp(t *testing.T, db *sql.DB, ownerID, modelID int64, name string) int64 {
	t.Helper()
	var id int64
	err := db.QueryRow(`
		INSERT INTO apps (name, type, provider_model_id, system_prompt, owner_id)
		VALUES ($1, 'chat', $2, '', $3) RETURNING id`, name, modelID, ownerID).Scan(&id)
	if err != nil {
		t.Fatalf("insert app %q: %v", name, err)
	}
	return id
}

func insertConversation(t *testing.T, db *sql.DB, appID, userID int64) int64 {
	t.Helper()
	var id int64
	err := db.QueryRow(`
		INSERT INTO conversations (app_id, user_id) VALUES ($1, $2) RETURNING id`, appID, userID).Scan(&id)
	if err != nil {
		t.Fatalf("insert conversation: %v", err)
	}
	return id
}

func insertMessage(t *testing.T, db *sql.DB, convID, appID, userID int64, role string) int64 {
	t.Helper()
	var id int64
	err := db.QueryRow(`
		INSERT INTO messages (conversation_id, app_id, user_id, role, content)
		VALUES ($1, $2, $3, $4, 'x') RETURNING id`, convID, appID, userID, role).Scan(&id)
	if err != nil {
		t.Fatalf("insert message: %v", err)
	}
	return id
}

// TestChatMigration_TablesExist 验收:up 后三张表存在。
func TestChatMigration_TablesExist(t *testing.T) {
	db := migrateUp(t)
	for _, table := range []string{"apps", "conversations", "messages"} {
		var exists bool
		err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = $1)`, table).Scan(&exists)
		if err != nil {
			t.Fatalf("check table %s: %v", table, err)
		}
		if !exists {
			t.Errorf("table %q missing after up", table)
		}
	}
}

// TestChatMigration_DownUp 验收:回退 000004 再 up 能恢复,迁移可逆。
func TestChatMigration_DownUp(t *testing.T) {
	dsn := testDSN(t)
	resetSchema(t, dsn)
	root := filepath.Join("..", "migrations")
	m, err := migrate.New("file://"+root, dsn)
	if err != nil {
		t.Fatalf("migrate init: %v", err)
	}
	defer func() { _, _ = m.Close() }()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("first up: %v", err)
	}
	if err := m.Steps(-5); err != nil { // 回退 000008(wf)+000006(app_datasets)+000005(rag)+000004(chat),drop apps
		t.Fatalf("down 4 steps: %v", err)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	var exists bool
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name='apps')`).Scan(&exists); err != nil {
		t.Fatalf("query: %v", err)
	}
	if exists {
		t.Fatal("apps should be dropped after down")
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("second up: %v", err)
	}
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name='apps')`).Scan(&exists); err != nil {
		t.Fatalf("query: %v", err)
	}
	if !exists {
		t.Fatal("apps should reappear after up")
	}
}

// TestChatMigration_AppTypeCheck 验收:apps.type 只接受 chat/agent/workflow。
func TestChatMigration_AppTypeCheck(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "p1")
	mid := insertProviderModel(t, db, pid, "gpt-4o-mini")

	_, err := db.Exec(`INSERT INTO apps (name, type, provider_model_id, owner_id) VALUES ('bad', 'chatbot', $1, $2)`, mid, owner)
	if err == nil {
		t.Fatal("expected CHECK violation on bad app type")
	}
}

// TestChatMigration_MessageRoleCheck 验收:messages.role 只接受 user/assistant/system/tool。
func TestChatMigration_MessageRoleCheck(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "p1")
	mid := insertProviderModel(t, db, pid, "gpt-4o-mini")
	aid := insertApp(t, db, owner, mid, "a1")
	cid := insertConversation(t, db, aid, owner)

	_, err := db.Exec(`INSERT INTO messages (conversation_id, app_id, user_id, role) VALUES ($1, $2, $3, 'bot')`, cid, aid, owner)
	if err == nil {
		t.Fatal("expected CHECK violation on bad message role")
	}
}

// TestChatMigration_AppNotNullName 验收:apps.name 非空。
func TestChatMigration_AppNotNullName(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "p1")
	mid := insertProviderModel(t, db, pid, "gpt-4o-mini")

	_, err := db.Exec(`INSERT INTO apps (type, provider_model_id, owner_id) VALUES ('chat', $1, $2)`, mid, owner)
	if err == nil {
		t.Fatal("expected NOT NULL violation on apps.name")
	}
}

// TestChatMigration_FKConversationsApp 验收:conversations.app_id 外键存在,bogus 值被拒。
func TestChatMigration_FKConversationsApp(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)

	_, err := db.Exec(`INSERT INTO conversations (app_id, user_id) VALUES (999999, $1)`, owner)
	if err == nil {
		t.Fatal("expected FK violation on bogus app_id")
	}
}

// TestChatMigration_CascadeDeleteConversation 验收:删 conversation 连带删 messages。
func TestChatMigration_CascadeDeleteConversation(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "p1")
	mid := insertProviderModel(t, db, pid, "gpt-4o-mini")
	aid := insertApp(t, db, owner, mid, "a1")
	cid := insertConversation(t, db, aid, owner)
	insertMessage(t, db, cid, aid, owner, "user")
	insertMessage(t, db, cid, aid, owner, "assistant")

	if _, err := db.Exec(`DELETE FROM conversations WHERE id = $1`, cid); err != nil {
		t.Fatalf("delete conversation: %v", err)
	}
	var n int64
	if err := db.QueryRow(`SELECT count(*) FROM messages WHERE conversation_id = $1`, cid).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 0 {
		t.Fatalf("messages should be cascade-deleted, got %d", n)
	}
}

// TestChatMigration_CascadeDeleteApp 验收:删 app 连带删 conversations + messages。
func TestChatMigration_CascadeDeleteApp(t *testing.T) {
	db := migrateUp(t)
	owner := seedUser(t, db)
	pid := insertProvider(t, db, owner, "p1")
	mid := insertProviderModel(t, db, pid, "gpt-4o-mini")
	aid := insertApp(t, db, owner, mid, "a1")
	cid := insertConversation(t, db, aid, owner)
	insertMessage(t, db, cid, aid, owner, "user")

	if _, err := db.Exec(`DELETE FROM apps WHERE id = $1`, aid); err != nil {
		t.Fatalf("delete app: %v", err)
	}
	var n int64
	if err := db.QueryRow(`SELECT count(*) FROM conversations WHERE app_id = $1`, aid).Scan(&n); err != nil {
		t.Fatalf("count conv: %v", err)
	}
	if n != 0 {
		t.Fatalf("conversations should be cascade-deleted, got %d", n)
	}
	if err := db.QueryRow(`SELECT count(*) FROM messages WHERE app_id = $1`, aid).Scan(&n); err != nil {
		t.Fatalf("count msg: %v", err)
	}
	if n != 0 {
		t.Fatalf("messages should be cascade-deleted, got %d", n)
	}
}

// TestChatMigration_Indexes 验收:关键索引存在(命名见迁移 000004)。
func TestChatMigration_Indexes(t *testing.T) {
	db := migrateUp(t)
	want := []string{
		"idx_apps_owner_created", "idx_apps_created", "idx_apps_provider_model_id",
		"idx_conversations_app_created", "idx_conversations_user_created",
		"idx_messages_conversation_created", "idx_messages_app_created", "idx_messages_user_created",
	}
	for _, name := range want {
		var exists bool
		err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE indexname = $1)`, name).Scan(&exists)
		if err != nil {
			t.Fatalf("check index %s: %v", name, err)
		}
		if !exists {
			t.Errorf("index %q missing", name)
		}
	}
}
