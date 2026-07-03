// Package crypto 提供 Hify 敏感字段(模型供应商 API Key 等)的对称加密。
//
// 选型:AES-256-GCM(stdlib crypto/aes + crypto/cipher)。
//   - 同时提供机密性(加密)与完整性(GCM tag),篡改密文必失败。
//   - 不引入任何第三方加密库,降低单人维护负担。
//
// master key 来源:环境变量 LLM_KEY_ENCRYPTION_KEY(64 字符 hex = 32 字节)。
// 缺失或长度不对时 LoadMasterKey 返回错误,app.go 据此拒启(见 .claude/coding-standard.md:
// 敏感信息只存密文,绝不 fallback 明文)。
//
// 落库格式:base64( nonce[12] || ciphertext || tag[16] ),GCM 标准。
// nonce 每次随机生成,因此同一明文多次加密产生不同密文。
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
)

// EnvMasterKey 是 master key 的环境变量名。
const EnvMasterKey = "LLM_KEY_ENCRYPTION_KEY"

// 密钥长度:AES-256 → 32 字节。
const masterKeyLen = 32

// 哨兵错误:handler/平台层用 errors.Is 判别。
var (
	// ErrMasterKeyMissing:环境变量未设置或为空。
	ErrMasterKeyMissing = errors.New("crypto: master key missing")
	// ErrMasterKeyInvalid:长度不对或非合法 hex。
	ErrMasterKeyInvalid = errors.New("crypto: master key invalid")
	// ErrDecryptionFailed:密文损坏 / 篡改 / key 不匹配(GCM tag 校验失败)。
	ErrDecryptionFailed = errors.New("crypto: decryption failed")
)

// Service 是对称加解密器,实现 provider.KeyEncryptor 接口。
// 零值不可用,必须经 NewService 构造。
type Service struct {
	gcm cipher.AEAD
}

// NewService 用 hex 编码的 master key 构造加解密器。
// key 必须是 64 字符 hex(32 字节);非法返回错误,不 panic。
func NewService(hexKey string) (*Service, error) {
	key, err := decodeMasterKey(hexKey)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("crypto: create aes cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("crypto: new gcm: %w", err)
	}
	return &Service{gcm: gcm}, nil
}

// LoadMasterKey 从环境变量读取 master key 并构造 Service。
// 缺失或非法返回错误;调用方(app.go)应据此拒启。
func LoadMasterKey() (*Service, error) {
	raw := os.Getenv(EnvMasterKey)
	if raw == "" {
		return nil, ErrMasterKeyMissing
	}
	return NewService(raw)
}

// Encrypt 加密明文,返回 base64 密文 + 用于 UI 展示的 hint。
// hint 取明文末 4 位(不足则全脱敏),前缀 "***",绝不回显完整明文。
func (s *Service) Encrypt(plaintext string) (ciphertext, hint string, err error) {
	nonce := make([]byte, s.gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", "", fmt.Errorf("crypto: gen nonce: %w", err)
	}
	// Seal 把密文+tag 追加到 nonce 后。
	sealed := s.gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	ciphertext = base64.StdEncoding.EncodeToString(sealed)
	hint = makeHint(plaintext)
	return ciphertext, hint, nil
}

// Decrypt 解密 base64 密文,返回明文。
// 篡改 / key 不匹配 / 格式错误 → ErrDecryptionFailed。
func (s *Service) Decrypt(ciphertext string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", fmt.Errorf("%w: base64 decode: %v", ErrDecryptionFailed, err)
	}
	ns := s.gcm.NonceSize()
	if len(raw) < ns+s.gcm.Overhead() {
		return "", fmt.Errorf("%w: ciphertext too short", ErrDecryptionFailed)
	}
	nonce, ct := raw[:ns], raw[ns:]
	plain, err := s.gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrDecryptionFailed, err)
	}
	return string(plain), nil
}

// makeHint 生成脱敏 hint:末 4 位,不足 4 位则不回显任何明文片段。
func makeHint(plaintext string) string {
	if len(plaintext) <= 4 {
		// 明文太短:不暴露任何字符,只给占位。
		return "***"
	}
	return "***" + plaintext[len(plaintext)-4:]
}

// decodeMasterKey 把 hex 字符串解码为 32 字节 key,校验长度。
func decodeMasterKey(hexKey string) ([]byte, error) {
	key, err := hex.DecodeString(hexKey)
	if err != nil {
		return nil, fmt.Errorf("%w: not hex: %v", ErrMasterKeyInvalid, err)
	}
	if len(key) != masterKeyLen {
		return nil, fmt.Errorf("%w: want %d bytes, got %d", ErrMasterKeyInvalid, masterKeyLen, len(key))
	}
	return key, nil
}
