package user

import "time"

// LoginReq 登录请求 DTO。
type LoginReq struct {
	Username string `json:"username" binding:"required,min=3,max=64"`
	Password string `json:"password" binding:"required,min=6,max=128"`
}

// LoginResp 登录响应；按 .claude/api-standard.md 不返回密码 hash。
type LoginResp struct {
	AccessToken string  `json:"access_token"`
	TokenType   string  `json:"token_type"`
	ExpiresIn   int64   `json:"expires_in"`
	User        UserDTO `json:"user"`
}

// UserDTO 是对外用户表示。
type UserDTO struct {
	ID        int64     `json:"id"`
	Username  string    `json:"username"`
	Role      Role      `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

func toUserDTO(u *User) UserDTO {
	return UserDTO{
		ID:        u.ID,
		Username:  u.Username,
		Role:      u.Role,
		CreatedAt: u.CreatedAt,
	}
}

// ── 用户管理(admin,MVP-ADMIN-001)──────────────────────────────

// CreateUserReq 创建用户(admin)。
type CreateUserReq struct {
	Username string `json:"username" binding:"required,min=3,max=64"`
	Password string `json:"password" binding:"required,min=8,max=128"`
	Role     string `json:"role" binding:"omitempty,oneof=admin user"`
}

// ResetPasswordReq 重置密码(admin)。
type ResetPasswordReq struct {
	Password string `json:"password" binding:"required,min=8,max=128"`
}

// UserListResp 用户列表。
type UserListResp struct {
	Items []UserDTO `json:"items"`
}