package service

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"strings"
	"testing"
)

func decryptSubscription(t *testing.T, body []byte, key, iv string) []byte {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(string(body))
	if err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		t.Fatal(err)
	}
	out := make([]byte, len(raw))
	cipher.NewCBCDecrypter(block, []byte(iv)).CryptBlocks(out, raw)
	if len(out) == 0 {
		t.Fatal("empty decrypted body")
	}
	pad := int(out[len(out)-1])
	if pad <= 0 || pad > aes.BlockSize || pad > len(out) {
		t.Fatalf("bad padding %d", pad)
	}
	return out[:len(out)-pad]
}

func TestEncryptSubscriptionAES128AndAES256(t *testing.T) {
	for _, key := range []string{"0123456789abcdef", "0123456789abcdef0123456789abcdef"} {
		settings := SubscribeSettings{
			EncryptionEnabled: true, EncryptionKey: Secret(key), EncryptionIV: "abcdef0123456789",
		}
		body := []byte("proxies:\n  - name: test\n")
		encrypted, headers, applied, err := encryptSubscription(body, settings, 1, 0, "ClashMeta", "")
		if err != nil {
			t.Fatal(err)
		}
		if !applied || bytes.Equal(encrypted, body) {
			t.Fatalf("not encrypted for key length %d", len(key))
		}
		if got := decryptSubscription(t, encrypted, key, "abcdef0123456789"); !bytes.Equal(got, body) {
			t.Fatalf("decrypted = %q, want %q", got, body)
		}
		headerText := ""
		for _, h := range headers {
			headerText += h[0] + "=" + h[1] + ";"
		}
		if !strings.Contains(headerText, "X-Encrypted=1") || !strings.Contains(headerText, "Vary=User-Agent, X-IV") {
			t.Fatalf("headers = %v", headers)
		}
	}
}

func TestEncryptSubscriptionScopeAndXIV(t *testing.T) {
	settings := SubscribeSettings{
		EncryptionEnabled: true, EncryptionKey: Secret("0123456789abcdef"), EncryptionIV: "1111111111111111",
		EncryptionPlanIDs: []int64{5}, EncryptionUserAgents: []string{"Clash"},
	}
	body := []byte("payload")
	if _, _, applied, err := encryptSubscription(body, settings, 1, 5, "ClashMeta/1.0", ""); err != nil || !applied {
		t.Fatalf("matching scope applied=%v err=%v", applied, err)
	}
	if _, _, applied, _ := encryptSubscription(body, settings, 1, 6, "ClashMeta", ""); applied {
		t.Fatal("plan scope did not filter")
	}
	if _, _, applied, _ := encryptSubscription(body, settings, 1, 5, "Shadowrocket", ""); applied {
		t.Fatal("UA scope did not filter")
	}
	encrypted, _, applied, err := encryptSubscription(body, settings, 1, 5, "ClashMeta", "2222222222222222")
	if err != nil || !applied {
		t.Fatal(err)
	}
	if got := decryptSubscription(t, encrypted, "0123456789abcdef", "2222222222222222"); !bytes.Equal(got, body) {
		t.Fatalf("X-IV decrypted = %q", got)
	}
	if _, _, _, err := encryptSubscription(body, settings, 1, 5, "ClashMeta", "short"); err == nil {
		t.Fatal("invalid X-IV was accepted")
	}
	empty := SubscribeSettings{EncryptionEnabled: true, EncryptionKey: Secret("0123456789abcdef"), EncryptionIV: "1111111111111111"}
	if _, _, applied, err := encryptSubscription(nil, empty, 1, 0, "", ""); err != nil || applied {
		t.Fatalf("empty body applied=%v err=%v", applied, err)
	}
}

func TestSubscriptionQueryGuardUAFallback(t *testing.T) {
	if got := (SubscriptionQuery{UserAgent: "ClashMeta", Flag: "shadowrocket"}).guardUA(); got != "ClashMeta" {
		t.Fatalf("raw UA should win, got %q", got)
	}
	if got := (SubscriptionQuery{Flag: "clash"}).guardUA(); got != "clash" {
		t.Fatalf("flag fallback = %q", got)
	}
}
