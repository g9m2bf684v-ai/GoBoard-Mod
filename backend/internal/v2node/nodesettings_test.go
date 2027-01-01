package v2node

import (
	"encoding/json"
	"strings"
	"testing"

	"goboard/internal/node"
)

func TestNormalizeNodeSettingsTLSDefault(t *testing.T) {
	server := testServer(node.Trojan, node.Config{Port: 443, TLSType: node.TLS})
	got, err := normalizeNodeSettings(server, NodeSettingsInput{})
	if err != nil {
		t.Fatal(err)
	}
	if got.ListenIP != "0.0.0.0" || got.CertMode != "http" {
		t.Fatalf("defaults = %+v", got)
	}
	if _, err := normalizeNodeSettings(server, NodeSettingsInput{ListenIP: "999.1.1.1"}); err == nil {
		t.Fatal("invalid listen IP must fail")
	}
	if _, err := normalizeNodeSettings(server, NodeSettingsInput{ListenIP: "0.0.0.0", TrustedXForwardedFor: []string{"not-an-ip"}}); err == nil {
		t.Fatal("invalid trusted header must fail")
	}
	if _, err := normalizeNodeSettings(server, NodeSettingsInput{ListenIP: "0.0.0.0", CertMode: "file"}); err == nil {
		t.Fatal("file certificate mode without files must fail")
	}
	if got, err := normalizeNodeSettings(server, NodeSettingsInput{ListenIP: "0.0.0.0", CertMode: "none"}); err != nil || got.CertMode != "none" {
		t.Fatalf("none cert mode = %+v, %v", got, err)
	}
}

func TestNormalizeNodeSettingsMieru(t *testing.T) {
	server := testServer(node.Mieru, node.Config{Port: 2012, Transport: node.TransportUDP})
	got, err := normalizeNodeSettings(server, NodeSettingsInput{ListenIP: "0.0.0.0", ServerPortRange: "2012-2022"})
	if err != nil {
		t.Fatal(err)
	}
	if got.MTU != 1400 || got.ServerPortRange != "2012-2022" {
		t.Fatalf("mieru settings = %+v", got)
	}
	if _, err := normalizeNodeSettings(server, NodeSettingsInput{ListenIP: "0.0.0.0", MTU: 1501}); err == nil {
		t.Fatal("MTU above 1500 must fail")
	}
	if _, err := normalizeNodeSettings(server, NodeSettingsInput{ListenIP: "0.0.0.0", ServerPortRange: "3000-2000"}); err == nil {
		t.Fatal("descending port range must fail")
	}
}

func TestParsePortPair(t *testing.T) {
	cases := []struct {
		in       string
		from, to int
		ok       bool
	}{
		{"2012", 2012, 2012, true},
		{"2012-2022", 2012, 2022, true},
		{"0-1", 0, 0, false},
		{"65536", 0, 0, false},
		{"3000-2000", 0, 0, false},
		{"abc", 0, 0, false},
	}
	for _, c := range cases {
		from, to, ok := parsePortPair(c.in)
		if ok != c.ok || (ok && (from != c.from || to != c.to)) {
			t.Errorf("parsePortPair(%q) = %d,%d,%v; want %d,%d,%v", c.in, from, to, ok, c.from, c.to, c.ok)
		}
	}
}

func TestSupportsV2NodeRejectsChildAndSocks(t *testing.T) {
	parent := int64(1)
	server := testServer(node.VLess, node.Config{Port: 443})
	server.ParentID = &parent
	if supportsV2Node(server) {
		t.Fatal("child node must not be run by v2node")
	}
	server = testServer(node.Socks, node.Config{Port: 443})
	if supportsV2Node(server) {
		t.Fatal("socks5 is not implemented by v2node")
	}
	server = testServer(node.Shadowsocks, node.Config{Port: 443, Obfs: node.ObfsTLS, Cipher: "aes-128-gcm"})
	if supportsV2Node(server) {
		t.Fatal("SS TLS obfs has no v2node equivalent")
	}
	server = testServer(node.Shadowsocks, node.Config{Port: 443, Obfs: node.ObfsPlain, Cipher: "2022-blake3-aes-256-gcm"})
	if !supportsV2Node(server) {
		t.Fatal("SS2022 is supported with the v2node compatibility derivation")
	}
	server = testServer(node.Shadowsocks, node.Config{Port: 443, Obfs: node.ObfsPlain, Cipher: "aes-128-gcm"})
	if !supportsV2Node(server) {
		t.Fatal("legacy shadowsocks is supported by v2node")
	}
	server = testServer(node.VLess, node.Config{Port: 443, StreamType: node.StreamH2, TLSType: node.TLS})
	if supportsV2Node(server) {
		t.Fatal("H2 transport is not implemented by v2node")
	}
	server = testServer(node.VLess, node.Config{Port: 443, StreamType: node.StreamXHTTP, TLSType: node.TLS})
	if !supportsV2Node(server) {
		t.Fatal("XHTTP is supported by v2node")
	}
	server = testServer(node.VLess, node.Config{Port: 443, StreamType: node.StreamTCP, TLSType: node.TLS,
		Decryption: "mlkem768x25519plus.native.600s.THISISALONGBASE64PRIVATEKEYVALUE1234567890.ANOTHERSECRETKEYVALUE1234567890"})
	if supportsV2Node(server) {
		t.Fatal("multi-key VLESS encryption cannot be represented by v2node v1")
	}
}

func TestNodeSettingsViewJSONHidesHashes(t *testing.T) {
	view := &NodeSettingsView{Enabled: true, NodeID: 7, Name: "n", Protocol: "vless", NodeToken: "token"}
	// NodeSettings itself has no token hashes; assert the public struct does
	// not gain a field accidentally in the future is done in token_test.
	b, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "token_hash") {
		t.Fatalf("view leaked a token hash: %s", b)
	}
}

func TestNormalizeNodeSettingsSS2022Compat(t *testing.T) {
	server := testServer(node.Shadowsocks, node.Config{Port: 443, Obfs: node.ObfsPlain, Cipher: "2022-blake3-aes-256-gcm"})
	got, err := normalizeNodeSettings(server, NodeSettingsInput{ListenIP: "0.0.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	if got.SS2022Mode != "v2node" {
		t.Fatalf("SS2022 mode = %q, want v2node", got.SS2022Mode)
	}
	if _, err := normalizeNodeSettings(server, NodeSettingsInput{ListenIP: "0.0.0.0", SS2022Mode: "standard"}); err == nil {
		t.Fatal("standard derivation must be rejected for SS2022 v2node")
	}
	legacy := testServer(node.Shadowsocks, node.Config{Port: 443, Obfs: node.ObfsPlain, Cipher: "aes-128-gcm"})
	got, err = normalizeNodeSettings(legacy, NodeSettingsInput{ListenIP: "0.0.0.0"})
	if err != nil || got.SS2022Mode != "standard" {
		t.Fatalf("legacy mode = %+v, %v", got, err)
	}
}

func TestSupportsV2NodeTUICAndNewSogaProtocols(t *testing.T) {
	if !supportsV2Node(testServer(node.TUIC, node.Config{Port: 443, TLSType: node.TLS})) {
		t.Fatal("TUIC must be supported by v2node")
	}
	for _, protocol := range []node.Protocol{node.Naive, node.Hysteria1, node.SSR, node.WireGuard} {
		if supportsV2Node(testServer(protocol, node.Config{Port: 443})) {
			t.Fatalf("%s must stay on soga", protocol)
		}
	}
}

func TestNormalizeNodeSettingsAuditEnabled(t *testing.T) {
	server := testServer(node.VMess, node.Config{Port: 443, StreamType: node.StreamTCP, TLSType: node.TLS})
	got, err := normalizeNodeSettings(server, NodeSettingsInput{ListenIP: "0.0.0.0", AuditEnable: true})
	if err != nil {
		t.Fatal(err)
	}
	if !got.AuditEnable {
		t.Fatal("audit_enable must be accepted")
	}
}

func TestNormalizeNodeSettingsOxriftFields(t *testing.T) {
	vless := testServer(node.VLess, node.Config{Port: 443, StreamType: node.StreamTCP, TLSType: node.TLS})
	in := NodeSettingsInput{
		ListenIP: "0.0.0.0", CertMode: "http",
		OxriftRouting:   json.RawMessage(`{"schema_version":1,"outbounds":{"direct":{"protocol":"direct"}},"routing":{"default_outbound":"direct"}}`),
		OxriftMultiplex: json.RawMessage(`{"enabled":true,"protocols":["h2mux"],"max_streams_per_connection":16}`),
	}
	got, err := normalizeNodeSettings(vless, in)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.OxriftRouting) == 0 || len(got.OxriftMultiplex) == 0 || got.OxriftTuic != nil {
		t.Fatalf("oxrift settings = %s / %s / %s", got.OxriftRouting, got.OxriftMultiplex, got.OxriftTuic)
	}
	if _, err := normalizeNodeSettings(vless, NodeSettingsInput{ListenIP: "0.0.0.0", CertMode: "http", OxriftTuic: json.RawMessage(`{"brutal_mbps":100}`)}); err == nil {
		t.Fatal("oxrift_tuic accepted on a VLESS node")
	}
	if _, err := normalizeNodeSettings(vless, NodeSettingsInput{ListenIP: "0.0.0.0", CertMode: "http", OxriftMultiplex: json.RawMessage(`{"protocols":["h2mux","h2mux"]}`)}); err == nil {
		t.Fatal("duplicate multiplex protocols accepted")
	}

	tuic := testServer(node.TUIC, node.Config{Port: 443, TLSType: node.TLS})
	got, err = normalizeNodeSettings(tuic, NodeSettingsInput{ListenIP: "0.0.0.0", CertMode: "http", OxriftTuic: json.RawMessage(`{"brutal_mbps":100}`)})
	if err != nil || len(got.OxriftTuic) == 0 {
		t.Fatalf("tuic settings = %s, %v", got.OxriftTuic, err)
	}
	if _, err := normalizeNodeSettings(tuic, NodeSettingsInput{ListenIP: "0.0.0.0", CertMode: "http", OxriftMultiplex: json.RawMessage(`{"enabled":true}`)}); err == nil {
		t.Fatal("oxrift_multiplex accepted on a TUIC node")
	}
	empty, err := normalizeNodeSettings(vless, NodeSettingsInput{ListenIP: "0.0.0.0", CertMode: "http", OxriftRouting: json.RawMessage("null")})
	if err != nil || empty.OxriftRouting != nil {
		t.Fatalf("null routing = %#v, %v", empty.OxriftRouting, err)
	}
}
