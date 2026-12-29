package subscribe

import (
	"encoding/base64"
	"strings"
	"testing"

	"goboard/internal/node"
	"goboard/internal/store/db"
)

func newProtocolFixture() ([]db.Server, *db.User) {
	wgKey := base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901"))
	user := &db.User{ID: 7, Uuid: "12345678-90ab-cdef-1234-567890abcdef"}
	servers := []db.Server{
		{
			ID: 1, Name: "tuic-node", Protocol: node.TUIC, Host: "tuic.example.com", Port: 443,
			Config: node.Config{TLSType: node.TLS, CongestionControl: "cubic", UDPRelayMode: "native"},
			Client: node.Client{SNI: "tuic.example.com"},
		},
		{
			ID: 2, Name: "naive-node", Protocol: node.Naive, Host: "naive.example.com", Port: 443,
			Config: node.Config{TLSType: node.TLS, Transport: node.TransportTCP},
			Client: node.Client{SNI: "naive.example.com"},
		},
		{
			ID: 3, Name: "hy1-node", Protocol: node.Hysteria1, Host: "hy1.example.com", Port: 443,
			Config: node.Config{TLSType: node.TLS, Obfs: node.ObfsPlain},
			Client: node.Client{SNI: "hy1.example.com"},
		},
		{
			ID: 4, Name: "ssr-node", Protocol: node.SSR, Host: "ssr.example.com", Port: 8388,
			Config: node.Config{TLSType: node.TLSNone, Cipher: "aes-128-gcm", SSRProtocol: "origin", SSRObfs: "plain"},
		},
		{
			ID: 5, Name: "wg-node", Protocol: node.WireGuard, Host: "wg.example.com", Port: 51820,
			Config: node.Config{TLSType: node.TLSNone, WireGuardPrivateKey: wgKey, WireGuardPeerPublicKey: wgKey, WireGuardAddress: []string{"10.0.0.2/32"}},
		},
	}
	return servers, user
}

func renderFormat(t *testing.T, format Format, servers []db.Server) ([]byte, string) {
	t.Helper()
	req := &Request{User: &db.User{ID: 7, Uuid: "12345678-90ab-cdef-1234-567890abcdef"}, Servers: servers, Client: Client{Format: format}}
	switch format {
	case ClashMeta, Clash, Stash, SingBox, Surge, Surfboard:
		template, err := format.NewTemplate(format.DefaultTemplate())
		if err != nil {
			t.Fatal(err)
		}
		req.Template = template
	}
	body, contentType, err := req.Render()
	if err != nil {
		t.Fatalf("%s render: %v", format, err)
	}
	if len(body) == 0 {
		t.Fatalf("%s rendered empty body", format)
	}
	return body, contentType
}

func TestNewProtocolSupportAcrossAllFormats(t *testing.T) {
	servers, _ := newProtocolFixture()
	expected := map[Format]map[node.Protocol]bool{
		Links:        {node.TUIC: true, node.Naive: true, node.Hysteria1: true, node.SSR: true, node.WireGuard: false},
		ClashMeta:    {node.TUIC: true, node.Naive: false, node.Hysteria1: true, node.SSR: true, node.WireGuard: true},
		Clash:        {node.TUIC: false, node.Naive: false, node.Hysteria1: false, node.SSR: false, node.WireGuard: false},
		Stash:        {node.TUIC: true, node.Naive: false, node.Hysteria1: true, node.SSR: false, node.WireGuard: false},
		SingBox:      {node.TUIC: true, node.Naive: true, node.Hysteria1: true, node.SSR: false, node.WireGuard: true},
		Shadowrocket: {node.TUIC: false, node.Naive: false, node.Hysteria1: false, node.SSR: false, node.WireGuard: false},
		QuantumultX:  {node.TUIC: false, node.Naive: false, node.Hysteria1: false, node.SSR: false, node.WireGuard: false},
		Loon:         {node.TUIC: false, node.Naive: false, node.Hysteria1: false, node.SSR: false, node.WireGuard: false},
		Surge:        {node.TUIC: false, node.Naive: false, node.Hysteria1: false, node.SSR: false, node.WireGuard: false},
		Surfboard:    {node.TUIC: false, node.Naive: false, node.Hysteria1: false, node.SSR: false, node.WireGuard: false},
		SIP008:       {node.TUIC: false, node.Naive: false, node.Hysteria1: false, node.SSR: false, node.WireGuard: false},
	}
	for format, protocols := range expected {
		for _, server := range servers {
			got := (Client{Format: format}).supports(&server)
			if want := protocols[server.Protocol]; got != want {
				t.Errorf("%s %s supports = %v, want %v", format, server.Protocol, got, want)
			}
		}
		renderFormat(t, format, servers)
	}
}

func TestNewProtocolRenderers(t *testing.T) {
	servers, _ := newProtocolFixture()
	// Links: SSR/TUIC/Naive/Hysteria1 are URI schemes; WireGuard has no generic link.
	body, _ := renderFormat(t, Links, servers)
	decoded := body
	if b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(body))); err == nil {
		decoded = b
	}
	for _, want := range []string{"tuic://", "naive+https://", "hysteria://", "ssr://"} {
		if !strings.Contains(string(decoded), want) {
			t.Errorf("links missing %q:\n%s", want, decoded)
		}
	}
	if strings.Contains(string(decoded), "wireguard") {
		t.Errorf("links unexpectedly rendered wireguard:\n%s", decoded)
	}

	clash, _ := renderFormat(t, ClashMeta, servers)
	for _, want := range []string{`"type":"tuic"`, `"type":"hysteria"`, `"type":"ssr"`, `"type":"wireguard"`} {
		if !strings.Contains(string(clash), want) {
			t.Errorf("ClashMeta missing %q:\n%s", want, clash)
		}
	}
	if strings.Contains(string(clash), `"type":"naive"`) {
		t.Errorf("ClashMeta unexpectedly rendered naive:\n%s", clash)
	}

	box, _ := renderFormat(t, SingBox, servers)
	for _, want := range []string{`"type":"tuic"`, `"type":"naive"`, `"type":"hysteria"`, `"type":"wireguard"`} {
		if !strings.Contains(string(box), want) {
			t.Errorf("SingBox missing %q:\n%s", want, box)
		}
	}
	if strings.Contains(string(box), `"type":"ssr"`) {
		t.Errorf("SingBox unexpectedly rendered ssr:\n%s", box)
	}
}

func TestNewProtocolServerNamesAreGracefullySkippedInUnknownFormat(t *testing.T) {
	servers, _ := newProtocolFixture()
	body, _ := renderFormat(t, SIP008, servers)
	if strings.Contains(string(body), "tuic-node") || strings.Contains(string(body), "wg-node") {
		t.Fatalf("unsupported protocols leaked into SIP008: %s", body)
	}
}
