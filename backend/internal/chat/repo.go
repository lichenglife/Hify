package chat

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
)

// repo 是域内私有数据访问层,只做 CRUD + keyset 查询,不含业务规则。
type repo struct {
	db *gorm.DB
}

func newRepo(db *gorm.DB) *repo { return &repo{db: db} }

// WithTx 让 service 控制事务边界(存消息 + 更新 last_message_at 同事务)。
func (r *repo) WithTx(tx *gorm.DB) *repo { return &repo{db: tx} }

// ── apps ─────────────────────────────────────────────────────────

func (r *repo) CreateApp(ctx context.Context, a *App) error {
	return r.db.WithContext(ctx).Create(a).Error
}

func (r *repo) GetAppByID(ctx context.Context, id int64) (*App, error) {
	var a App
	if err := r.db.WithContext(ctx).First(&a, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAppNotFound
		}
		return nil, err
	}
	return &a, nil
}

// ListApps 列未软删 app;typeFilter 非空时过滤类型。阶段0 不分页(小表,上限 100)。
// ownerID > 0 且非 admin 时只返回该 owner 的 app;admin(skipOwner=true)见全部。
func (r *repo) ListApps(ctx context.Context, typeFilter *AppType, ownerID int64, skipOwner bool) ([]App, error) {
	var apps []App
	q := r.db.WithContext(ctx).
		Where("deleted_at IS NULL").
		Order("created_at DESC, id DESC").
		Limit(100)
	if typeFilter != nil {
		q = q.Where("type = ?", *typeFilter)
	}
	if !skipOwner && ownerID > 0 {
		q = q.Where("owner_id = ?", ownerID)
	}
	return apps, q.Find(&apps).Error
}

// UpdateApp 按字段选择性更新(map 非空才改)。type 不可改(由 service 保证不传入)。
func (r *repo) UpdateApp(ctx context.Context, id int64, fields map[string]any) error {
	res := r.db.WithContext(ctx).Model(&App{}).Where("id = ?", id).Updates(fields)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrAppNotFound
	}
	return nil
}

// DeleteApp 软删除(GORM DeletedAt)。已被引用时由 service 层 in_use 检查拦截。
func (r *repo) DeleteApp(ctx context.Context, id int64) error {
	res := r.db.WithContext(ctx).Delete(&App{}, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrAppNotFound
	}
	return nil
}

// ── conversations ────────────────────────────────────────────────

func (r *repo) CreateConversation(ctx context.Context, c *Conversation) error {
	return r.db.WithContext(ctx).Create(c).Error
}

func (r *repo) GetConversationByID(ctx context.Context, id int64) (*Conversation, error) {
	var c Conversation
	if err := r.db.WithContext(ctx).First(&c, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrConversationNotFound
		}
		return nil, err
	}
	return &c, nil
}

// ListConversationsByApp 按 app + user keyset 倒序(最近在前)。
// skipUser=true 时 admin 见全部;limit 上限 100;多取 1 行判定 has_more。
func (r *repo) ListConversationsByApp(ctx context.Context, appID, userID int64, skipUser bool, limit int, cur *cursor) ([]Conversation, bool, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	q := r.db.WithContext(ctx).Model(&Conversation{}).Where("app_id = ?", appID)
	if !skipUser {
		q = q.Where("user_id = ?", userID)
	}
	if cur != nil {
		q = q.Where("(created_at < ? OR (created_at = ? AND id < ?))", cur.ts, cur.ts, cur.id)
	}
	var cs []Conversation
	if err := q.Order("created_at DESC, id DESC").Limit(limit + 1).Find(&cs).Error; err != nil {
		return nil, false, err
	}
	hasMore := len(cs) > limit
	if hasMore {
		cs = cs[:limit]
	}
	return cs, hasMore, nil
}

// DeleteConversation 硬删除(无 DeletedAt);FK ON DELETE CASCADE 连带删 messages。
func (r *repo) DeleteConversation(ctx context.Context, id int64) error {
	res := r.db.WithContext(ctx).Delete(&Conversation{}, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrConversationNotFound
	}
	return nil
}

// TouchConversation 更新 last_message_at + updated_at(消息存储事务内调用)。
func (r *repo) TouchConversation(ctx context.Context, id int64) error {
	return r.db.WithContext(ctx).Model(&Conversation{}).Where("id = ?", id).
		Updates(map[string]any{
			"last_message_at": gorm.Expr("now()"),
			"updated_at":      gorm.Expr("now()"),
		}).Error
}

// SetConversationTitleIfEmpty 会话无 title 时设置(首次发消息自动生成标题用)。
// 已有 title 不覆盖。返回是否更新(rowsAffected>0)。
func (r *repo) SetConversationTitleIfEmpty(ctx context.Context, id int64, title string) (bool, error) {
	res := r.db.WithContext(ctx).Model(&Conversation{}).
		Where("id = ? AND title IS NULL", id).
		Update("title", title)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

// ── messages ─────────────────────────────────────────────────────

func (r *repo) CreateMessage(ctx context.Context, m *Message) error {
	return r.db.WithContext(ctx).Create(m).Error
}

// FinishMessage 流式完成后 UPDATE assistant message:
// content + tokens + latency + error_code(成功 nil / 失败 set / 中断 nil)。
func (r *repo) FinishMessage(ctx context.Context, id int64, content string, prompt, completion, latencyMs int, errorCode *string) error {
	return r.db.WithContext(ctx).Model(&Message{}).Where("id = ?", id).
		Updates(map[string]any{
			"content":           content,
			"prompt_tokens":     prompt,
			"completion_tokens": completion,
			"total_tokens":      prompt + completion,
			"latency_ms":        latencyMs,
			"error_code":        errorCode,
		}).Error
}

// RecentMessages 返回会话最近 n 条消息(时间正序),供上下文拼接用。
// 内部按 DESC 取 n 条再反转,避免全量扫描。
func (r *repo) RecentMessages(ctx context.Context, convID int64, n int) ([]Message, error) {
	if n <= 0 {
		n = 20
	}
	var ms []Message
	if err := r.db.WithContext(ctx).Model(&Message{}).
		Where("conversation_id = ?", convID).
		Order("created_at DESC, id DESC").Limit(n).Find(&ms).Error; err != nil {
		return nil, err
	}
	for i, j := 0, len(ms)-1; i < j; i, j = i+1, j-1 {
		ms[i], ms[j] = ms[j], ms[i]
	}
	return ms, nil
}

// ListMessagesByConversation keyset 正序(聊天历史时间正序)。limit 上限 100。
func (r *repo) ListMessagesByConversation(ctx context.Context, convID int64, limit int, cur *cursor) ([]Message, bool, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	q := r.db.WithContext(ctx).Model(&Message{}).Where("conversation_id = ?", convID)
	if cur != nil {
		q = q.Where("(created_at > ? OR (created_at = ? AND id > ?))", cur.ts, cur.ts, cur.id)
	}
	var ms []Message
	if err := q.Order("created_at ASC, id ASC").Limit(limit + 1).Find(&ms).Error; err != nil {
		return nil, false, err
	}
	hasMore := len(ms) > limit
	if hasMore {
		ms = ms[:limit]
	}
	return ms, hasMore, nil
}

// ListLogs 日志查询(MVP-LOG-001):按 app/user 过滤,keyset 倒序(最近在前)。
// skipUser=true(admin)见全部;appID>0 过滤应用。limit 上限 100。
func (r *repo) ListLogs(ctx context.Context, userID int64, skipUser bool, appID int64, limit int, cur *cursor) ([]Message, bool, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	q := r.db.WithContext(ctx).Model(&Message{}).
		Where("role = ? OR role = ?", "user", "assistant") // 只看对话消息,过滤 system/tool
	if !skipUser {
		q = q.Where("user_id = ?", userID)
	}
	if appID > 0 {
		q = q.Where("app_id = ?", appID)
	}
	if cur != nil {
		q = q.Where("(created_at < ? OR (created_at = ? AND id < ?))", cur.ts, cur.ts, cur.id)
	}
	var ms []Message
	if err := q.Order("created_at DESC, id DESC").Limit(limit + 1).Find(&ms).Error; err != nil {
		return nil, false, err
	}
	hasMore := len(ms) > limit
	if hasMore {
		ms = ms[:limit]
	}
	return ms, hasMore, nil
}

// AppReferencesModel 判定是否有未软删 app 引用该 provider_model_id。
// 供 provider.ReferenceChecker.ModelInUse 调用(provider 域不读 apps 表,§11)。
func (r *repo) AppReferencesModel(ctx context.Context, modelID int64) (bool, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&App{}).
		Where("provider_model_id = ? AND deleted_at IS NULL", modelID).
		Count(&n).Error
	return n > 0, err
}

// ── 仪表盘统计(MVP dashboard)─────────────────────────────────────

// CountTodayConversations 今日创建的会话数(userID>0 且非 admin 时只统计该用户)。
func (r *repo) CountTodayConversations(ctx context.Context, userID int64, isAdmin bool) (int64, error) {
	q := r.db.WithContext(ctx).Model(&Conversation{}).
		Where("created_at >= date_trunc('day', now())")
	if !isAdmin && userID > 0 {
		q = q.Where("user_id = ?", userID)
	}
	var n int64
	return n, q.Count(&n).Error
}

// CountConversations 会话总数(userID>0 且非 admin 时只统计该用户)。
func (r *repo) CountConversations(ctx context.Context, userID int64, isAdmin bool) (int64, error) {
	q := r.db.WithContext(ctx).Model(&Conversation{})
	if !isAdmin && userID > 0 {
		q = q.Where("user_id = ?", userID)
	}
	var n int64
	return n, q.Count(&n).Error
}

// SumTodayTokens 今日 messages 的 token 总和(prompt+completion,只算 assistant)。
func (r *repo) SumTodayTokens(ctx context.Context, userID int64, isAdmin bool) (int64, error) {
	q := r.db.WithContext(ctx).Model(&Message{}).
		Where("role = ? AND created_at >= date_trunc('day', now())", "assistant")
	if !isAdmin && userID > 0 {
		q = q.Where("user_id = ?", userID)
	}
	var sum int64
	// total_tokens = prompt_tokens + completion_tokens(已在 FinishMessage 算好)。
	return sum, q.Select("COALESCE(sum(total_tokens), 0)").Scan(&sum).Error
}

// RecentConversations 全局最近 N 条会话(admin 全部;普通用户自己的)。倒序。
func (r *repo) RecentConversations(ctx context.Context, userID int64, isAdmin bool, limit int) ([]Conversation, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	q := r.db.WithContext(ctx).Order("created_at DESC, id DESC").Limit(limit)
	if !isAdmin && userID > 0 {
		q = q.Where("user_id = ?", userID)
	}
	var cs []Conversation
	return cs, q.Find(&cs).Error
}

// ── app_datasets(MVP-APP-003)──────────────────────────────────────

// ListAppDatasetIDs 返回 app 绑定的 dataset_id 列表。
func (r *repo) ListAppDatasetIDs(ctx context.Context, appID int64) ([]int64, error) {
	var ids []int64
	err := r.db.WithContext(ctx).Model(&AppDataset{}).
		Where("app_id = ?", appID).
		Pluck("dataset_id", &ids).Error
	return ids, err
}

// ReplaceAppDatasets 事务内替换 app 的绑定(全删 + 全插)。调用方负责权限校验。
func (r *repo) ReplaceAppDatasets(ctx context.Context, appID int64, datasetIDs []int64) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("app_id = ?", appID).Delete(&AppDataset{}).Error; err != nil {
			return err
		}
		if len(datasetIDs) == 0 {
			return nil
		}
		rows := make([]AppDataset, len(datasetIDs))
		for i, did := range datasetIDs {
			rows[i] = AppDataset{AppID: appID, DatasetID: did}
		}
		return tx.Create(&rows).Error
	})
}

// ── keyset cursor(不透明 base64)────────────────────────────────

// cursor 是 keyset 分页的游标内部表示 (created_at, id)。
type cursor struct {
	ts time.Time
	id int64
}

func encodeCursor(ts time.Time, id int64) (string, error) {
	b, err := json.Marshal(struct {
		TS string `json:"ts"`
		ID int64  `json:"id"`
	}{TS: ts.UTC().Format(time.RFC3339Nano), ID: id})
	if err != nil {
		return "", fmt.Errorf("encode cursor: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func decodeCursor(s string) (*cursor, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("decode cursor: %w", err)
	}
	var c struct {
		TS string `json:"ts"`
		ID int64  `json:"id"`
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("decode cursor: %w", err)
	}
	ts, err := time.Parse(time.RFC3339Nano, c.TS)
	if err != nil {
		return nil, fmt.Errorf("decode cursor ts: %w", err)
	}
	return &cursor{ts: ts, id: c.ID}, nil
}
