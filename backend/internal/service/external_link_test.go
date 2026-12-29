package service

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"

	"goboard/internal/node"
	"goboard/internal/store/db"
)

func TestParseExternalLinksSupportedProtocols(t *testing.T) {
	ssUser := base64.RawURLEncoding.EncodeToString([]byte("aes-128-gcm:sspass"))
	ssrPass := base64.RawURLEncoding.EncodeToString([]byte("ssrpass"))
	ssrRemarks := base64.RawURLEncoding.EncodeToString([]byte("SSR Node"))
	ssr := "ssr://" + base64.RawURLEncoding.EncodeToString([]byte(
		"ssr.example.com:8388:origin:aes-128-gcm:plain:"+ssrPass+"/?remarks="+ssrRemarks,
	))
	links := []string{
		"vless://11111111-1111-1111-1111-111111111111@v.example.com:443?security=tls&sni=v.example.com&type=ws&host=cdn.example.com&path=%2Fws#VLESS",
		"vless://22222222-2222-2222-2222-222222222222@r.example.com:443?security=reality&sni=www.example.com&fp=chrome&pbk=abcdefghijklmnopqrstuvwxyz0123456789&sid=abcd&type=tcp&flow=xtls-rprx-vision#Reality",
		"trojan://tpass@t.example.com:443?sni=t.example.com&type=grpc&serviceName=svc#Trojan",
		"ss://" + ssUser + "@ss.example.com:8388#SS",
		"hysteria2://h2pass@h2.example.com:443?sni=h2.example.com&insecure=1&obfs=salamander&obfs-password=op#Hysteria2",
		"tuic://33333333-3333-3333-3333-333333333333:tuicpass@tuic.example.com:443?congestion_control=bbr&udp_relay_mode=quic&sni=tuic.example.com&alpn=h3#TUIC",
		"wireguard://MDEyMzQ1Njc4OTAxMjM0NTY3ODkwMTIzNDU2Nzg5MDE=@wg.example.com:51820?publickey=MDEyMzQ1Njc4OTAxMjM0NTY3ODkwMTIzNDU2Nzg5MDE=&address=10.0.0.2/32&mtu=1420#WG",
		"naive+https://nuser:npass@n.example.com:443?sni=n.example.com#Naive",
		ssr,
	}
	inputs, failures := parseExternalLinks(strings.Join(links, "\n"))
	if len(failures) != 0 {
		t.Fatalf("failures = %v", failures)
	}
	if len(inputs) != len(links) {
		t.Fatalf("inputs = %d, want %d", len(inputs), len(links))
	}
	wantProtocols := []node.Protocol{
		node.VLess, node.VLess, node.Trojan, node.Shadowsocks, node.Hysteria,
		node.TUIC, node.WireGuard, node.Naive, node.SSR,
	}
	for i, input := range inputs {
		if input.Protocol != wantProtocols[i] {
			t.Errorf("input %d protocol = %s, want %s", i, input.Protocol, wantProtocols[i])
		}
		if _, err := normalizeExternalConfig(input.Protocol, input.Host, input.Port, input.Config, input.Client.node()); err != nil {
			t.Errorf("input %d normalize: %v", i, err)
		}
	}
	if inputs[0].Client.FixedUUID != "11111111-1111-1111-1111-111111111111" || inputs[0].Config.StreamType != node.StreamWS || inputs[0].Client.Host != "cdn.example.com" {
		t.Fatalf("vless ws = %+v", inputs[0])
	}
	if inputs[1].Config.TLSType != node.TLSReality || inputs[1].Client.RealityPublicKey != "abcdefghijklmnopqrstuvwxyz0123456789" || inputs[1].Config.Flow != node.FlowVision {
		t.Fatalf("vless reality = %+v", inputs[1])
	}
	if inputs[2].Client.FixedPassword != "tpass" || inputs[2].Config.StreamType != node.StreamGRPC || inputs[2].Config.ServiceName != "svc" {
		t.Fatalf("trojan = %+v", inputs[2])
	}
	if inputs[3].Config.Cipher != "aes-128-gcm" || inputs[3].Client.FixedPassword != "sspass" {
		t.Fatalf("ss = %+v", inputs[3])
	}
	if inputs[4].Config.Obfs != node.ObfsSalamander || inputs[4].Config.ObfsPassword != "op" || inputs[4].Client.FixedPassword != "h2pass" {
		t.Fatalf("hysteria2 = %+v", inputs[4])
	}
	if inputs[5].Client.FixedUUID != "33333333-3333-3333-3333-333333333333" || inputs[5].Client.FixedPassword != "tuicpass" || inputs[5].Config.CongestionControl != "bbr" || inputs[5].Config.UDPRelayMode != "quic" {
		t.Fatalf("tuic = %+v", inputs[5])
	}
	if inputs[6].Config.WireGuardPrivateKey == "" || inputs[6].Config.WireGuardPeerPublicKey == "" || len(inputs[6].Config.WireGuardAddress) != 1 || inputs[6].Config.WireGuardMTU != 1420 {
		t.Fatalf("wireguard = %+v", inputs[6])
	}
	if inputs[7].Client.FixedUsername != "nuser" || inputs[7].Client.FixedPassword != "npass" || inputs[7].Config.Transport != node.TransportTCP {
		t.Fatalf("naive = %+v", inputs[7])
	}
	if inputs[8].Name != "SSR Node" || inputs[8].Config.SSRProtocol != "origin" || inputs[8].Client.FixedPassword != "ssrpass" {
		t.Fatalf("ssr = %+v", inputs[8])
	}
}

func TestParseExternalLinksKeepsGoodLines(t *testing.T) {
	inputs, failures := parseExternalLinks("not-a-link\nvless://11111111-1111-1111-1111-111111111111@v.example.com:443?security=tls&sni=v.example.com#OK\n")
	if len(inputs) != 1 || len(failures) != 1 || !strings.Contains(failures[0], "第 1 行") {
		t.Fatalf("inputs=%d failures=%v", len(inputs), failures)
	}
}

func TestExternalImportRejectsEmptyAndUnknownSource(t *testing.T) {
	s := &ExternalNodes{}
	if _, err := s.Import(context.Background(), "links", "", ExternalImportOptions{}); err == nil {
		t.Fatal("empty import must fail")
	}
	if _, err := s.Import(context.Background(), "unknown", "vless://x", ExternalImportOptions{}); err == nil {
		t.Fatal("unknown source must fail")
	}
}

func TestExternalInputFromServerKeepsFixedCredentials(t *testing.T) {
	server := &db.Server{
		Name: "imported", Protocol: node.VLess, Host: "v.example.com", Port: 443,
		Config: node.Config{StreamType: node.StreamTCP, TLSType: node.TLS},
		Client: node.Client{FixedUUID: "uuid", SNI: "v.example.com"},
	}
	input := externalInputFromServer(server)
	if input.Name != "imported" || input.Protocol != node.VLess || input.Client.FixedUUID != "uuid" || !input.Show || !input.HealthEnabled {
		t.Fatalf("converted input = %+v", input)
	}
}
