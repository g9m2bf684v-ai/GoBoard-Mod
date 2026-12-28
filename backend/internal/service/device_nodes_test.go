package service

import (
	"encoding/base64"
	"strings"
	"testing"

	"goboard/internal/store/db"
	"goboard/internal/subscribe"
)

func TestDeviceWarningServersAreEightAndHideUUID(t *testing.T) {
	servers := deviceWarningServers()
	if len(servers) != 8 {
		t.Fatalf("warning servers = %d", len(servers))
	}
	user := &db.User{ID: 7, Uuid: "00000000-0000-0000-0000-000000000000"}
	r := &subscribe.Request{User: user, Servers: servers, Client: subscribe.Client{Format: subscribe.Links}}
	body, _, err := r.Render()
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := base64.StdEncoding.DecodeString(string(body))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(decoded)), "\n")
	if len(lines) != 8 {
		t.Fatalf("rendered nodes = %d\n%s", len(lines), decoded)
	}
	placeholder := base64.StdEncoding.EncodeToString([]byte("aes-128-gcm:00000000-0000-0000-0000-000000000000"))
	if strings.Count(string(decoded), placeholder) != 8 {
		t.Fatalf("expected placeholder credential in every warning node:\n%s", decoded)
	}
}
