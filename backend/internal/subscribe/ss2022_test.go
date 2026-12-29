package subscribe

import (
	"crypto/sha256"
	"encoding/base64"
	"testing"

	"goboard/internal/node"
	"goboard/internal/store/db"
)

func TestSS2022V2NodePasswordDerivation(t *testing.T) {
	uuid := "12345678-90ab-cdef-1234-567890abcdef"
	user := &db.User{ID: 7, Uuid: uuid}
	cfg := node.Config{Cipher: "2022-blake3-aes-128-gcm", Password: "server-key", Obfs: node.ObfsPlain}
	standard := db.Server{ID: 1, Protocol: node.Shadowsocks, Host: "s.example.com", Port: 8388, Config: cfg}
	e := endpoint{user: user, server: &standard}
	sum := sha256.Sum256([]byte(uuid))
	wantStandard := "server-key:" + base64.StdEncoding.EncodeToString(sum[:16])
	if got := e.shadowsocksPassword(); got != wantStandard {
		t.Fatalf("standard password = %q, want %q", got, wantStandard)
	}
	compat := standard
	compat.SS2022V2Node = true
	e = endpoint{user: user, server: &compat}
	wantCompat := "server-key:" + base64.StdEncoding.EncodeToString([]byte(uuid[:16]))
	if got := e.shadowsocksPassword(); got != wantCompat {
		t.Fatalf("v2node password = %q, want %q", got, wantCompat)
	}
}
