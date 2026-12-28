package subscribe

import (
	"encoding/base64"
	"strings"
	"testing"

	"goboard/internal/node"
	"goboard/internal/store/db"
)

func TestExternalNodeCredentialsOverrideUserUUID(t *testing.T) {
	user := &db.User{ID: 7, Uuid: "real-user-uuid-0000000000000000"}
	servers := []db.Server{
		{
			ID: -1, Name: "vmess-ext", Protocol: node.VMess, Host: "v.example.com", Port: 443,
			Config: node.Config{StreamType: node.StreamTCP, TLSType: node.TLS},
			Client: node.Client{SNI: "v.example.com", FixedUUID: "external-vmess-uuid"},
		},
		{
			ID: -2, Name: "vless-ext", Protocol: node.VLess, Host: "r.example.com", Port: 443,
			Config: node.Config{StreamType: node.StreamTCP, TLSType: node.TLSReality, ServerNames: []string{"r.example.com"}},
			Client: node.Client{SNI: "r.example.com", FixedUUID: "external-vless-uuid", RealityPublicKey: "external-public-key", RealityShortID: "abcd"},
		},
		{
			ID: -3, Name: "trojan-ext", Protocol: node.Trojan, Host: "t.example.com", Port: 443,
			Config: node.Config{StreamType: node.StreamTCP, TLSType: node.TLS},
			Client: node.Client{SNI: "t.example.com", FixedPassword: "external-trojan-password"},
		},
		{
			ID: -4, Name: "ss-ext", Protocol: node.Shadowsocks, Host: "s.example.com", Port: 8388,
			Config: node.Config{Cipher: "aes-128-gcm", Obfs: node.ObfsPlain},
			Client: node.Client{FixedPassword: "external-ss-password"},
		},
	}
	req := &Request{User: user, Servers: servers, Client: Client{Format: Links}}
	body, _, err := req.Render()
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := base64.StdEncoding.DecodeString(string(body))
	if err != nil {
		t.Fatal(err)
	}
	text := string(decoded)
	for _, want := range []string{"external-vless-uuid", "external-public-key", "external-trojan-password"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in rendered links:\n%s", want, text)
		}
	}
	if !strings.Contains(text, externalEncodedSS("external-ss-password")) {
		t.Fatalf("missing encoded SS password in rendered links:\n%s", text)
	}
	if strings.Contains(text, "real-user-uuid") {
		t.Fatalf("panel user UUID leaked into external nodes:\n%s", text)
	}
	// VMess carries its id inside base64 JSON.
	if !strings.Contains(text, "vmess://") {
		t.Fatalf("missing vmess link:\n%s", text)
	}
	line := strings.Split(text, "\n")[0]
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(line, "vmess://"))
	if err != nil || !strings.Contains(string(raw), "external-vmess-uuid") {
		t.Fatalf("vmess id missing: %s (%v)", raw, err)
	}
}

func externalEncodedSS(password string) string {
	return base64.RawURLEncoding.EncodeToString([]byte("aes-128-gcm:" + password))
}
