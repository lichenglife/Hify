package crypto

import (
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"testing"
)

// validHexKey 生成一个 32 字节(256-bit)AES key 的 64 字符 hex 表示。
func validHexKey() string {
	// 固定值便于复现:32 字节全 0x01..循环。
	b := make([]byte, 32)
	for i := range b {
		b[i] = byte(i + 1)
	}
	return hex.EncodeToString(b)
}

// TestLoadMasterKey_FromEnv 验收:从环境变量 LLM_KEY_ENCRYPTION_KEY 读取 hex key 并构造可用 Service。
func TestLoadMasterKey_FromEnv(t *testing.T) {
	key := validHexKey()
	t.Setenv(EnvMasterKey, key)

	svc, err := LoadMasterKey()
	if err != nil {
		t.Fatalf("expected ok, got %v", err)
	}
	// 构造出的 Service 应可加解密
	ct, _, err := svc.Encrypt("sk-probe")
	if err != nil {
		t.Fatalf("encrypt via loaded service: %v", err)
	}
	if _, err := svc.Decrypt(ct); err != nil {
		t.Fatalf("decrypt via loaded service: %v", err)
	}
}

// TestLoadMasterKey_MissingFails 验收:master key 缺失时返回错误(不 panic,不 fallback 明文)。
func TestLoadMasterKey_MissingFails(t *testing.T) {
	// 确保环境变量确实不存在
	t.Setenv(EnvMasterKey, "")
	os.Unsetenv(EnvMasterKey)

	_, err := LoadMasterKey()
	if err == nil {
		t.Fatal("expected error when master key missing, got nil")
	}
	if !errors.Is(err, ErrMasterKeyMissing) {
		t.Errorf("expected ErrMasterKeyMissing, got %v", err)
	}
}

// TestLoadMasterKey_WrongLengthFails 验收:长度不对(非 32 字节 hex)时返回错误。
func TestLoadMasterKey_WrongLengthFails(t *testing.T) {
	cases := []struct {
		name string
		key  string
	}{
		{"too short (16 bytes)", hex.EncodeToString(make([]byte, 16))},
		{"too long (64 bytes)", hex.EncodeToString(make([]byte, 64))},
		{"not hex", "zzzz...not-hex...64-chars-but-invalid-zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz"},
		{"empty", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(EnvMasterKey, c.key)
			_, err := LoadMasterKey()
			if err == nil {
				t.Fatalf("expected error for %s, got nil", c.name)
			}
		})
	}
}

// TestEncryptDecrypt_RoundTrip 验收:Encrypt 后 Decrypt 还原明文。
func TestEncryptDecrypt_RoundTrip(t *testing.T) {
	key := validHexKey()
	svc, err := NewService(key)
	if err != nil {
		t.Fatalf("new service: %v", err)
	}

	cases := []string{
		"sk-test-12345678",
		"cr-Eric_short_key",
		"a",
		strings.Repeat("x", 256),
	}
	for _, plain := range cases {
		t.Run(plain[:min(len(plain), 12)], func(t *testing.T) {
			ct, _, err := svc.Encrypt(plain)
			if err != nil {
				t.Fatalf("encrypt: %v", err)
			}
			got, err := svc.Decrypt(ct)
			if err != nil {
				t.Fatalf("decrypt: %v", err)
			}
			if got != plain {
				t.Errorf("round trip mismatch: got %q want %q", got, plain)
			}
		})
	}
}

// TestEncrypt_NonDeterministic 验收:同一明文两次加密产生不同密文(nonce 随机)。
func TestEncrypt_NonDeterministic(t *testing.T) {
	svc, _ := NewService(validHexKey())
	ct1, _, _ := svc.Encrypt("sk-same")
	ct2, _, _ := svc.Encrypt("sk-same")
	if ct1 == ct2 {
		t.Error("expected different ciphertexts due to random nonce, got identical")
	}
}

// TestEncrypt_CiphertextNotPlaintext 验收:密文不得包含明文片段。
func TestEncrypt_CiphertextNotPlaintext(t *testing.T) {
	svc, _ := NewService(validHexKey())
	plain := "sk-SECRET-VALUE-12345"
	ct, _, _ := svc.Encrypt(plain)
	if strings.Contains(ct, plain) {
		t.Error("ciphertext contains plaintext substring — not encrypted")
	}
}

// TestDecrypt_TamperDetected 验收:篡改密文(GCM tag 校验失败)时返回错误。
func TestDecrypt_TamperDetected(t *testing.T) {
	svc, _ := NewService(validHexKey())
	ct, _, _ := svc.Encrypt("sk-tamper-me")

	// 翻转最后一个字符(篡改 GCM tag 区)。
	tampered := ct[:len(ct)-1]
	if ct[len(ct)-1] == 'A' {
		tampered += "B"
	} else {
		tampered += "A"
	}

	_, err := svc.Decrypt(tampered)
	if err == nil {
		t.Fatal("expected tamper detection error, got nil")
	}
	if !errors.Is(err, ErrDecryptionFailed) {
		t.Errorf("expected ErrDecryptionFailed, got %v", err)
	}
}

// TestDecrypt_GarbageInput 验收:非 base64 / 长度不足的输入返回错误,不 panic。
func TestDecrypt_GarbageInput(t *testing.T) {
	svc, _ := NewService(validHexKey())
	cases := []string{
		"",
		"not-base64!!!",
		"tooshort",
	}
	for _, in := range cases {
		_, err := svc.Decrypt(in)
		if err == nil {
			t.Errorf("expected error for %q, got nil", in)
		}
	}
}

// TestDecrypt_WrongKey 验收:用不同 master key 解密 → GCM tag 失败。
func TestDecrypt_WrongKey(t *testing.T) {
	keyA := validHexKey()
	keyB := make([]byte, 32)
	for i := range keyB {
		keyB[i] = byte(200 - i)
	}
	svcA, _ := NewService(keyA)
	svcB, _ := NewService(hex.EncodeToString(keyB))

	ct, _, _ := svcA.Encrypt("sk-cross-key")
	_, err := svcB.Decrypt(ct)
	if err == nil {
		t.Fatal("expected decryption failure with wrong key, got nil")
	}
}

// TestHint_Format 验收:Hint 格式为 "sk-***" + 末 4 位(或更短明文的退化)。
func TestHint_Format(t *testing.T) {
	svc, _ := NewService(validHexKey())

	// 长明文:取末 4 位
	ct, hint, err := svc.Encrypt("sk-abcd1234")
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if !strings.HasPrefix(hint, "***") {
		t.Errorf("hint should mask with *** prefix, got %q", hint)
	}
	if !strings.HasSuffix(hint, "1234") {
		t.Errorf("hint should end with last 4 chars, got %q", hint)
	}
	// hint 不得包含完整明文
	if strings.Contains(hint, "sk-abcd1234") {
		t.Errorf("hint leaked full key: %q", hint)
	}
	// 密文与 hint 应不同
	if ct == hint {
		t.Error("ciphertext equals hint")
	}
}

// TestHint_ShortPlaintext 验收:明文短于 4 位时退化,不 panic,仍脱敏。
func TestHint_ShortPlaintext(t *testing.T) {
	svc, _ := NewService(validHexKey())
	_, hint, err := svc.Encrypt("ab")
	if err != nil {
		t.Fatalf("encrypt short: %v", err)
	}
	if strings.Contains(hint, "ab") && !strings.HasPrefix(hint, "***") {
		t.Errorf("short plaintext hint should still mask: %q", hint)
	}
}

// TestNewService_InvalidKey 验收:NewService 接受非法 key 返回错误。
func TestNewService_InvalidKey(t *testing.T) {
	cases := []string{
		"",
		"too-short",
		hex.EncodeToString(make([]byte, 16)), // 16 字节,非 32
		"zz" + strings.Repeat("0", 62),       // 64 字符但非 hex
	}
	for _, k := range cases {
		_, err := NewService(k)
		if err == nil {
			t.Errorf("expected error for key %q, got nil", k)
		}
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
