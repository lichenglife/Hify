package user

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// TokenIssuer 抽象 JWT 签发能力，便于测试替换。
type TokenIssuer interface {
	Issue(userID int64, role Role, ttl time.Duration) (string, error)
	Parse(token string) (Claims, error)
}

// Claims 是解析后的 JWT 载荷。
type Claims struct {
	UserID int64
	Role   Role
}

// Service 是用户域唯一对外 export 的核心 struct。
type Service struct {
	repo   *repo
	issuer TokenIssuer
	ttl    time.Duration
}

// Config 控制 Service 行为。
type Config struct {
	JWTSecret string
	JWTTTL    time.Duration
}

// NewService 装配域 service。Config.JWTSecret 必填。
func NewService(db *gorm.DB, cfg Config) *Service {
	if cfg.JWTTTL <= 0 {
		cfg.JWTTTL = 24 * time.Hour
	}
	return &Service{
		repo:   newRepo(db),
		issuer: newJWTIssuer(cfg.JWTSecret),
		ttl:    cfg.JWTTTL,
	}
}

// TokenTTL 返回 service 当前使用的 JWT 过期时长，用于响应 expires_in。
func (s *Service) TokenTTL() time.Duration { return s.ttl }

// Login 校验用户名密码，成功返回 token + 用户实体。
func (s *Service) Login(ctx context.Context, username, password string) (string, *User, error) {
	if username == "" || password == "" {
		return "", nil, ErrInvalidCredential
	}
	u, err := s.repo.GetByUsername(ctx, strings.TrimSpace(username))
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return "", nil, ErrInvalidCredential
		}
		return "", nil, fmt.Errorf("get user: %w", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)); err != nil {
		return "", nil, ErrInvalidCredential
	}
	token, err := s.issuer.Issue(u.ID, u.Role, s.ttl)
	if err != nil {
		return "", nil, fmt.Errorf("issue token: %w", err)
	}
	return token, u, nil
}

// GetByID 暴露给 middleware / 个人信息接口使用。
func (s *Service) GetByID(ctx context.Context, id int64) (*User, error) {
	return s.repo.GetByID(ctx, id)
}

// VerifyToken 解析 JWT 并返回 claims；用于 auth middleware。
func (s *Service) VerifyToken(_ context.Context, token string) (Claims, error) {
	return s.issuer.Parse(token)
}

// EnsureInitialAdmin 用于阶段 0 seed：空库时创建一个初始管理员。
// 已存在则不报错；密码错误/弱密码由 service 校验。
func (s *Service) EnsureInitialAdmin(ctx context.Context, username, password string) error {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return errors.New("user: initial admin username/password required")
	}
	if len(password) < 8 {
		return errors.New("user: initial admin password must be at least 8 chars")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	u := &User{
		Username:     username,
		PasswordHash: string(hash),
		Role:         RoleAdmin,
	}
	if err := s.repo.CreateIfAbsent(ctx, u); err != nil && !errors.Is(err, ErrUsernameExists) {
		return fmt.Errorf("seed admin: %w", err)
	}
	return nil
}

// ── 用户管理(admin,MVP-ADMIN-001)──────────────────────────────

// ListUsers 列所有用户(admin 管理后台)。
func (s *Service) ListUsers(ctx context.Context) ([]User, error) {
	return s.repo.ListUsers(ctx)
}

// CreateUser 创建用户(admin)。role 默认 user;密码 >=8 字符。
func (s *Service) CreateUser(ctx context.Context, username, password, role string) (*User, error) {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return nil, errors.New("user: username/password required")
	}
	if len(password) < 8 {
		return nil, errors.New("user: password must be at least 8 chars")
	}
	r := Role(role)
	if r != RoleAdmin && r != RoleUser {
		r = RoleUser
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}
	u := &User{Username: username, PasswordHash: string(hash), Role: r}
	if err := s.repo.CreateIfAbsent(ctx, u); err != nil {
		return nil, err
	}
	return u, nil
}

// ResetPassword 重置用户密码(admin)。密码 >=8 字符。
func (s *Service) ResetPassword(ctx context.Context, id int64, password string) error {
	if len(password) < 8 {
		return errors.New("user: password must be at least 8 chars")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	return s.repo.ResetPassword(ctx, id, string(hash))
}

// ── JWT issuer 默认实现 ──────────────────────────────────────

type jwtIssuer struct {
	secret []byte
}

func newJWTIssuer(secret string) *jwtIssuer {
	return &jwtIssuer{secret: []byte(secret)}
}

type jwtClaims struct {
	UserID int64  `json:"uid"`
	Role   string `json:"role"`
	jwt.RegisteredClaims
}

func (j *jwtIssuer) Issue(userID int64, role Role, ttl time.Duration) (string, error) {
	claims := jwtClaims{
		UserID: userID,
		Role:   string(role),
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(ttl)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    "hify",
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return tok.SignedString(j.secret)
}

func (j *jwtIssuer) Parse(token string) (Claims, error) {
	parsed, err := jwt.ParseWithClaims(token, &jwtClaims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return j.secret, nil
	})
	if err != nil || !parsed.Valid {
		return Claims{}, errors.New("user: invalid token")
	}
	c, ok := parsed.Claims.(*jwtClaims)
	if !ok {
		return Claims{}, errors.New("user: invalid claims")
	}
	return Claims{UserID: c.UserID, Role: Role(c.Role)}, nil
}