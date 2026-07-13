package user

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

// repo 必须小写，仅在域内可见。
type repo struct {
	db *gorm.DB
}

func newRepo(db *gorm.DB) *repo { return &repo{db: db} }

func (r *repo) GetByUsername(ctx context.Context, username string) (*User, error) {
	var u User
	if err := r.db.WithContext(ctx).Where("username = ?", username).First(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return &u, nil
}

func (r *repo) GetByID(ctx context.Context, id int64) (*User, error) {
	var u User
	if err := r.db.WithContext(ctx).First(&u, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return &u, nil
}

// CreateIfAbsent 在用户名不存在时插入；存在时返回 ErrUsernameExists。
// 用于初始管理员 seed 与未来用户管理 API。
func (r *repo) CreateIfAbsent(ctx context.Context, u *User) error {
	tx := r.db.WithContext(ctx).Where("username = ?", u.Username).FirstOrCreate(u)
	if tx.Error != nil {
		return tx.Error
	}
	if tx.RowsAffected == 0 {
		return ErrUsernameExists
	}
	return nil
}

// ListUsers 列未软删用户(管理后台用)。
func (r *repo) ListUsers(ctx context.Context) ([]User, error) {
	var us []User
	err := r.db.WithContext(ctx).
		Where("deleted_at IS NULL").
		Order("created_at DESC, id DESC").
		Find(&us).Error
	return us, err
}

// ResetPassword 重置用户密码(更新 password_hash)。
func (r *repo) ResetPassword(ctx context.Context, id int64, passwordHash string) error {
	res := r.db.WithContext(ctx).Model(&User{}).Where("id = ?", id).Update("password_hash", passwordHash)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrUserNotFound
	}
	return nil
}