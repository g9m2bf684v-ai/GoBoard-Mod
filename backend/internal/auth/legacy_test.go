package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func signLegacy(t *testing.T, secret []byte, claims jwt.MapClaims) string {
	t.Helper()
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secret)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestParseLegacyTokenVerified(t *testing.T) {
	secret := []byte(strings.Repeat("k", 32))
	token := signLegacy(t, secret, jwt.MapClaims{"id": 7, "session": "guid-1"})
	got, verified, err := ParseLegacyToken(token, secret)
	if err != nil || !verified {
		t.Fatalf("ParseLegacyToken = %+v, %v, %v", got, verified, err)
	}
	if got.AccountID != 7 || got.Session != "guid-1" {
		t.Fatalf("claims = %+v", got)
	}
}

func TestParseLegacyTokenFallsBackToRedisLookupWhenSignatureDiffers(t *testing.T) {
	token := signLegacy(t, []byte(strings.Repeat("old", 16)), jwt.MapClaims{"id": 9, "session": "guid-2"})
	got, verified, err := ParseLegacyToken("Bearer "+token, []byte(strings.Repeat("new", 16)))
	if err != nil || verified {
		t.Fatalf("ParseLegacyToken = %+v, %v, %v", got, verified, err)
	}
	if got.AccountID != 9 || got.Session != "guid-2" {
		t.Fatalf("claims = %+v", got)
	}
}

func TestParseLegacyTokenRejectsExpired(t *testing.T) {
	secret := []byte(strings.Repeat("k", 32))
	token := signLegacy(t, secret, jwt.MapClaims{"id": 1, "session": "guid", "exp": time.Now().Add(-time.Hour).Unix()})
	if _, _, err := ParseLegacyToken(token, nil); err == nil {
		t.Fatal("expired legacy token must be rejected")
	}
}

func TestParseLegacyTokenRejectsNonLegacyJWT(t *testing.T) {
	secret := []byte(strings.Repeat("k", 32))
	// GoBoard 自身 token 使用 sub/sid，没有 id/session。
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": "1", "sid": 2, "aud": "user", "exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString(secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := ParseLegacyToken(token, secret); err == nil {
		t.Fatal("GoBoard token must not be treated as a v3board token")
	}
}
