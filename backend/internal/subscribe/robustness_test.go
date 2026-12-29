package subscribe

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"

	"goboard/internal/node"
	"goboard/internal/store/db"
)

func allProtocolServers() []db.Server {
	wgKey := base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901"))
	return []db.Server{
		{ID: 1, Name: "vmess", Protocol: node.VMess, Host: "vmess.example.com", Port: 443,
			Config: node.Config{TLSType: node.TLS, StreamType: node.StreamTCP},
			Client: node.Client{SNI: "vmess.example.com"}},
		{ID: 2, Name: "vless", Protocol: node.VLess, Host: "vless.example.com", Port: 443,
			Config: node.Config{TLSType: node.TLS, StreamType: node.StreamWS, Path: "/ws"},
			Client: node.Client{SNI: "vless.example.com"}},
		{ID: 3, Name: "trojan", Protocol: node.Trojan, Host: "trojan.example.com", Port: 443,
			Config: node.Config{TLSType: node.TLS, StreamType: node.StreamTCP},
			Client: node.Client{SNI: "trojan.example.com"}},
		{ID: 4, Name: "shadowsocks", Protocol: node.Shadowsocks, Host: "ss.example.com", Port: 8388,
			Config: node.Config{Cipher: "aes-128-gcm", Obfs: node.ObfsPlain}},
		{ID: 5, Name: "hysteria2", Protocol: node.Hysteria, Host: "hy2.example.com", Port: 443,
			Config: node.Config{TLSType: node.TLS, Obfs: node.ObfsPlain},
			Client: node.Client{SNI: "hy2.example.com"}},
		{ID: 6, Name: "hysteria1", Protocol: node.Hysteria1, Host: "hy1.example.com", Port: 443,
			Config: node.Config{TLSType: node.TLS},
			Client: node.Client{SNI: "hy1.example.com"}},
		{ID: 7, Name: "tuic", Protocol: node.TUIC, Host: "tuic.example.com", Port: 443,
			Config: node.Config{TLSType: node.TLS, CongestionControl: "cubic", UDPRelayMode: "native"},
			Client: node.Client{SNI: "tuic.example.com"}},
		{ID: 8, Name: "naive", Protocol: node.Naive, Host: "naive.example.com", Port: 443,
			Config: node.Config{TLSType: node.TLS, Transport: node.TransportTCP},
			Client: node.Client{SNI: "naive.example.com"}},
		{ID: 9, Name: "ssr", Protocol: node.SSR, Host: "ssr.example.com", Port: 8388,
			Config: node.Config{TLSType: node.TLSNone, Cipher: "aes-128-gcm", SSRProtocol: "origin", SSRObfs: "plain"}},
		{ID: 10, Name: "wireguard", Protocol: node.WireGuard, Host: "wg.example.com", Port: 51820,
			Config: node.Config{TLSType: node.TLSNone, WireGuardPrivateKey: wgKey, WireGuardPeerPublicKey: wgKey,
				WireGuardAddress: []string{"10.0.0.2/32"}}},
		{ID: 11, Name: "anytls", Protocol: node.AnyTLS, Host: "anytls.example.com", Port: 443,
			Config: node.Config{TLSType: node.TLS},
			Client: node.Client{SNI: "anytls.example.com"}},
		{ID: 12, Name: "mieru", Protocol: node.Mieru, Host: "mieru.example.com", Port: 443,
			Config: node.Config{Transport: node.TransportTCP}},
		{ID: 13, Name: "socks", Protocol: node.Socks, Host: "socks.example.com", Port: 1080,
			Config: node.Config{TLSType: node.TLSNone}},
	}
}

func TestAllProtocolsAllFormatsRenderWithoutPanic(t *testing.T) {
	formats := []Format{Links, ClashMeta, Clash, Stash, SingBox, Shadowrocket, QuantumultX, Loon, Surge, Surfboard, SIP008}
	servers := allProtocolServers()
	for _, format := range formats {
		t.Run(string(format), func(t *testing.T) {
			body, _ := renderFormat(t, format, servers)
			switch format {
			case ClashMeta, Clash, Stash:
				var parsed any
				if err := yaml.Unmarshal(body, &parsed); err != nil {
					t.Fatalf("%s YAML is invalid: %v", format, err)
				}
			case SingBox, SIP008:
				var parsed any
				if err := json.Unmarshal(body, &parsed); err != nil {
					t.Fatalf("%s JSON is invalid: %v", format, err)
				}
			case Surge, Surfboard, Loon, QuantumultX, Shadowrocket:
				if strings.TrimSpace(string(body)) == "" {
					t.Fatalf("%s rendered empty body", format)
				}
			case Links:
				decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(body)))
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(string(decoded), "://") {
					t.Fatalf("links did not contain a URI: %s", decoded)
				}
			}
		})
	}
}

func TestRenderUnknownFormatReturnsError(t *testing.T) {
	req := &Request{User: &db.User{ID: 1, Uuid: "u"}, Client: Client{Format: Format("unknown")}}
	if _, _, err := req.Render(); err == nil {
		t.Fatal("unknown format rendered successfully")
	}
	if (Client{Format: Format("unknown")}).supports(&db.Server{}) {
		t.Fatal("unknown format supports nodes")
	}
}

func TestRenderEntryRecoversPanic(t *testing.T) {
	value, ok, err := renderEntry(func(endpoint) (string, bool, error) {
		panic("boom")
	}, endpoint{})
	if err == nil || ok || value != "" {
		t.Fatalf("renderEntry = %q, %v, %v", value, ok, err)
	}
}

func TestRenderMissingUserReturnsError(t *testing.T) {
	req := &Request{Client: Client{Format: Links}}
	if _, _, err := req.Render(); err == nil {
		t.Fatal("nil user rendered successfully")
	}
}
