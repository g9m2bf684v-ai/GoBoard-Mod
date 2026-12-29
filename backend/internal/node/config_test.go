package node

import (
	"crypto/sha256"
	"encoding/base64"
	"testing"
)

func TestSS2022PasswordDerivations(t *testing.T) {
	cfg := Config{Cipher: cipher2022AES128}
	uuid := "12345678-90ab-cdef-1234-567890abcdef"
	sum := sha256.Sum256([]byte(uuid))
	wantStandard := base64.StdEncoding.EncodeToString(sum[:16])
	if got := cfg.UserPassword(uuid); got != wantStandard {
		t.Fatalf("standard = %q, want %q", got, wantStandard)
	}
	wantV2Node := base64.StdEncoding.EncodeToString([]byte(uuid[:16]))
	if got := cfg.UserPasswordV2Node(uuid); got != wantV2Node {
		t.Fatalf("v2node = %q, want %q", got, wantV2Node)
	}
	if cfg.UserPasswordV2Node(uuid) == cfg.UserPassword(uuid) {
		t.Fatal("the two derivations must differ")
	}
	if got := cfg.UserPassword(uuid); cfg.UserPassword("") == got {
		t.Fatal("different users must derive different passwords")
	}
}
