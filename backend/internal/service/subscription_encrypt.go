package service

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"

	"goboard/internal/httpx"
)

// encryptSubscription applies the optional AES-CBC payload encryption. It
// returns applied=false when the request does not match the configured scope.
func encryptSubscription(body []byte, settings SubscribeSettings, userID, planID int64, userAgent, ivHeader string) ([]byte, [][2]string, bool, error) {
	_ = userID
	if !settings.EncryptionEnabled || len(body) == 0 {
		return body, nil, false, nil
	}
	if len(settings.EncryptionPlanIDs) > 0 {
		matched := false
		for _, id := range settings.EncryptionPlanIDs {
			if id == planID {
				matched = true
				break
			}
		}
		if !matched {
			return body, nil, false, nil
		}
	}
	if len(settings.EncryptionUserAgents) > 0 {
		lower := strings.ToLower(userAgent)
		matched := false
		for _, keyword := range settings.EncryptionUserAgents {
			if strings.Contains(lower, strings.ToLower(keyword)) {
				matched = true
				break
			}
		}
		if !matched {
			return body, nil, false, nil
		}
	}
	key := []byte(string(settings.EncryptionKey))
	if len(key) != 16 && len(key) != 32 {
		return nil, nil, false, httpx.Invalid("订阅加密密钥必须是 16 字节或 32 字节")
	}
	iv := strings.TrimSpace(ivHeader)
	if iv == "" {
		iv = strings.TrimSpace(settings.EncryptionIV)
	}
	ivBytes := []byte(iv)
	if len(ivBytes) != aes.BlockSize {
		return nil, nil, false, httpx.Invalid("X-IV 必须是 16 字节")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, nil, false, err
	}
	plain := pkcs7Pad(body, aes.BlockSize)
	out := make([]byte, len(plain))
	cipher.NewCBCEncrypter(block, ivBytes).CryptBlocks(out, plain)
	encoded := base64.StdEncoding.EncodeToString(out)
	sum := sha256.Sum256(body)
	headers := [][2]string{
		{"X-Encrypted", "1"},
		{"X-Content-Sha", hex.EncodeToString(sum[:])[:16]},
		{"Vary", "User-Agent, X-IV"},
	}
	return []byte(encoded), headers, true, nil
}

func pkcs7Pad(b []byte, size int) []byte {
	n := size - len(b)%size
	return append(append([]byte{}, b...), bytes.Repeat([]byte{byte(n)}, n)...)
}

// describeEncryption is used by tests and diagnostics without exposing key bytes.
func describeEncryption(key string) string {
	switch len([]byte(key)) {
	case 16:
		return "aes-128-cbc"
	case 32:
		return "aes-256-cbc"
	default:
		return fmt.Sprintf("invalid-%d", len([]byte(key)))
	}
}
