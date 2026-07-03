package user

import "errors"

// 域 sentinel 错误：handler/平台层通过 errors.Is 映射到稳定错误码。
var (
	ErrUserNotFound      = errors.New("user: not found")
	ErrUsernameExists    = errors.New("user: username already exists")
	ErrInvalidCredential = errors.New("user: invalid credential")
)