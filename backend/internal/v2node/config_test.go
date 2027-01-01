package v2node

import (
	"encoding/json"
	"strings"
	"testing"

	"goboard/internal/node"
	"goboard/internal/store/db"
)

func testServer(protocol node.Protocol, cfg node.Config) *db.Server {
	return &db.Server{ID: 7, Name: "hk-1", Protocol: protocol, Host: "edge.example.com", Port: 443, Enabled: true, Config: cfg}
}

func TestBuildVlessRealityConfig(t *testing.T) {
	server := testServer(node.VLess, node.Config{
		Port: 8443, StreamType: node.StreamTCP, TLSType: node.TLSReality,
		ServerNames: []string{"www.example.com"}, Dest: "www.example.com:443", PrivateKey: "private", ShortIDs: []string{"abcd", "ef01"}, Flow: node.FlowVision,
		Decryption: "none",
	})
	server.Client.SNI = "www.example.com"
	settings := &NodeSettings{ListenIP: "0.0.0.0", TrustedXForwardedFor: []string{"10.0.0.0/8"}}
	got, err := buildNodeConfig(server, settings, 60, 30)
	if err != nil {
		t.Fatal(err)
	}
	if got.Protocol != "vless" || got.TLS != 2 || got.ServerPort != 8443 || got.Flow != node.FlowVision {
		t.Fatalf("config = %+v", got)
	}
	if got.TLSSettings.ServerName != "www.example.com" || got.TLSSettings.PrivateKey != "private" ||
		got.TLSSettings.ShortID != "abcd" || len(got.TLSSettings.ShortIDs) != 2 {
		t.Fatalf("tls settings = %+v", got.TLSSettings)
	}
	if got.TLSSettings.CertMode != "" {
		t.Fatalf("reality should not emit a certificate mode, got %q", got.TLSSettings.CertMode)
	}
	if got.TLSSettings.Dest != "www.example.com" || got.TLSSettings.ServerPort != "443" {
		t.Fatalf("reality dest/port = %q:%q", got.TLSSettings.Dest, got.TLSSettings.ServerPort)
	}
	if len(got.TrustedXForwardedFor) != 1 || got.TrustedXForwardedFor[0] != "10.0.0.0/8" {
		t.Fatalf("trusted xff = %v", got.TrustedXForwardedFor)
	}
	if got.BaseConfig.PullInterval != 30 || got.BaseConfig.PushInterval != 60 {
		t.Fatalf("base config = %+v", got.BaseConfig)
	}
}

func TestBuildShadowsocks2022Config(t *testing.T) {
	server := testServer(node.Shadowsocks, node.Config{
		Port: 8388, Cipher: "2022-blake3-aes-256-gcm", Password: "server-key", Obfs: node.ObfsPlain,
	})
	got, err := buildNodeConfig(server, &NodeSettings{ListenIP: "0.0.0.0"}, 60, 60)
	if err != nil {
		t.Fatal(err)
	}
	if got.Protocol != "shadowsocks" || got.TLS != 0 || got.Cipher == "" || got.ServerKey != "server-key" {
		t.Fatalf("config = %+v", got)
	}
	if got.Network != "tcp" {
		t.Fatalf("network = %q", got.Network)
	}
}

func TestBuildHysteriaDefaultsTLS(t *testing.T) {
	server := testServer(node.Hysteria, node.Config{Port: 8443, UpMbps: 100, DownMbps: 200, Obfs: node.ObfsSalamander, ObfsPassword: "x"})
	server.Client.SNI = "hy.example.com"
	got, err := buildNodeConfig(server, &NodeSettings{ListenIP: "0.0.0.0", CertMode: "http"}, 60, 60)
	if err != nil {
		t.Fatal(err)
	}
	if got.Protocol != "hysteria2" || got.TLS != 1 || got.UpMbps != 100 || got.DownMbps != 200 {
		t.Fatalf("config = %+v", got)
	}
	if got.TLSSettings.CertMode != "http" || got.TLSSettings.ServerName != "hy.example.com" {
		t.Fatalf("tls settings = %+v", got.TLSSettings)
	}
	if got.IgnoreClientBandwidth {
		t.Fatal("non-zero bandwidth should not set ignore_client_bandwidth")
	}
}

func TestBuildVMessWebSocketNetwork(t *testing.T) {
	server := testServer(node.VMess, node.Config{Port: 443, StreamType: node.StreamWS, TLSType: node.TLS, Path: "/ws"})
	server.Client.SNI = "cdn.example.com"
	server.Client.Host = "cdn.example.com"
	got, err := buildNodeConfig(server, &NodeSettings{ListenIP: "0.0.0.0", CertMode: "http"}, 60, 60)
	if err != nil {
		t.Fatal(err)
	}
	networkSettings, ok := got.NetworkSettings.(map[string]any)
	if !ok || networkSettings["path"] != "/ws" {
		t.Fatalf("network settings = %#v", got.NetworkSettings)
	}
	headers, ok := networkSettings["headers"].(map[string]string)
	if !ok || headers["Host"] != "cdn.example.com" {
		t.Fatalf("headers = %#v", networkSettings["headers"])
	}
}

func TestBuildHysteriaPlainObfsIsOmitted(t *testing.T) {
	server := testServer(node.Hysteria, node.Config{Port: 8443, Obfs: node.ObfsPlain, ObfsPassword: "stale"})
	got, err := buildNodeConfig(server, &NodeSettings{ListenIP: "0.0.0.0", CertMode: "http"}, 60, 60)
	if err != nil {
		t.Fatal(err)
	}
	if got.Obfs != "" || got.ObfsPassword != "" {
		t.Fatalf("plain hysteria obfs leaked into v2node config: %q/%q", got.Obfs, got.ObfsPassword)
	}
}

func TestBuildVLessEncryptionSettings(t *testing.T) {
	server := testServer(node.VLess, node.Config{Port: 443, StreamType: node.StreamTCP, TLSType: node.TLS,
		Decryption: "mlkem768x25519plus.native.600s.THISISALONGBASE64PRIVATEKEYVALUE1234567890"})
	server.Client.SNI = "v.example.com"
	got, err := buildNodeConfig(server, &NodeSettings{ListenIP: "0.0.0.0", CertMode: "http"}, 60, 60)
	if err != nil {
		t.Fatal(err)
	}
	if got.Encryption != "mlkem768x25519plus" {
		t.Fatalf("encryption = %q", got.Encryption)
	}
	es, ok := got.EncryptionSettings.(map[string]any)
	if !ok || es["mode"] != "native" || es["ticket"] != "600s" || es["private_key"] != "THISISALONGBASE64PRIVATEKEYVALUE1234567890" || es["server_padding"] != "" {
		t.Fatalf("encryption_settings = %#v", got.EncryptionSettings)
	}
}

func TestBuildShadowsocksHTTPObfsUsesConfigHost(t *testing.T) {
	server := testServer(node.Shadowsocks, node.Config{Port: 8388, Cipher: "aes-128-gcm", Obfs: node.ObfsHTTP, Host: "obfs.example.com", Path: "/obfs"})
	server.Client.Host = "wrong.example.com"
	got, err := buildNodeConfig(server, &NodeSettings{ListenIP: "0.0.0.0"}, 60, 60)
	if err != nil {
		t.Fatal(err)
	}
	if got.Network != "http" {
		t.Fatalf("network = %q", got.Network)
	}
	ns, ok := got.NetworkSettings.(map[string]any)
	if !ok || ns["Host"] != "obfs.example.com" || ns["path"] != "/obfs" {
		t.Fatalf("network settings = %#v", got.NetworkSettings)
	}
}

func TestBuildMieruConfig(t *testing.T) {
	server := testServer(node.Mieru, node.Config{Port: 2012, Transport: node.TransportUDP, TrafficPattern: "AAAA"})
	server.Client.Multiplexing = "MULTIPLEXING_MIDDLE"
	got, err := buildNodeConfig(server, &NodeSettings{ListenIP: "0.0.0.0", MTU: 1400, ServerPortRange: "2012-2022", UserHintIsMandatory: true}, 60, 60)
	if err != nil {
		t.Fatal(err)
	}
	if got.Protocol != "mieru" || got.Network != "udp" || got.MTU != 1400 || !got.UserHintIsMandatory {
		t.Fatalf("config = %+v", got)
	}
	if len(got.PortBindings) != 1 || got.PortBindings[0].Protocol != "UDP" || got.PortBindings[0].PortRange != "2012-2022" {
		t.Fatalf("port bindings = %+v", got.PortBindings)
	}
	ns, ok := got.NetworkSettings.(map[string]any)
	if !ok || ns["multiplexing"] != "MULTIPLEXING_MIDDLE" {
		t.Fatalf("network settings = %#v", got.NetworkSettings)
	}
}

func TestProtocolCompatibility(t *testing.T) {
	cases := []struct {
		protocol node.Protocol
		want     bool
	}{
		{node.VMess, true}, {node.VLess, true}, {node.Trojan, true}, {node.Shadowsocks, true},
		{node.Hysteria, true}, {node.AnyTLS, true}, {node.Mieru, true}, {node.Socks, false},
	}
	for _, c := range cases {
		server := testServer(c.protocol, node.Config{Port: 443, Cipher: "aes-128-gcm", Obfs: node.ObfsPlain})
		if got := supportsV2Node(server); got != c.want {
			t.Errorf("supportsV2Node(%s) = %v, want %v", c.protocol, got, c.want)
		}
	}
}

func TestBuildTUICConfig(t *testing.T) {
	server := testServer(node.TUIC, node.Config{
		Port: 443, TLSType: node.TLS, CongestionControl: "bbr",
		UDPRelayMode: "native", ZeroRTTHandshake: true,
	})
	server.Client.SNI = "tuic.example.com"
	settings := &NodeSettings{ListenIP: "0.0.0.0"}
	got, err := buildNodeConfig(server, settings, 60, 30)
	if err != nil {
		t.Fatal(err)
	}
	if got.Protocol != "tuic" || got.CongestionControl != "bbr" || !got.ZeroRTTHandshake ||
		got.TLSSettings.ServerName != "tuic.example.com" {
		t.Fatalf("TUIC config = %+v tls=%+v", got, got.TLSSettings)
	}
}

func TestBuildTrojanConfig(t *testing.T) {
	server := testServer(node.Trojan, node.Config{
		Port: 443, StreamType: node.StreamWS, TLSType: node.TLS, Path: "/trojan",
	})
	server.Client.SNI = "trojan.example.com"
	settings := &NodeSettings{ListenIP: "0.0.0.0", CertMode: "http"}
	got, err := buildNodeConfig(server, settings, 60, 30)
	if err != nil {
		t.Fatal(err)
	}
	if got.Protocol != "trojan" || got.TLS != 1 || got.ServerPort != 443 || got.Network != "ws" {
		t.Fatalf("Trojan config = %+v", got)
	}
	if got.TLSSettings.ServerName != "trojan.example.com" || got.TLSSettings.CertMode != "http" {
		t.Fatalf("Trojan tls = %+v", got.TLSSettings)
	}
	ns, ok := got.NetworkSettings.(map[string]any)
	if !ok || ns["path"] != "/trojan" {
		t.Fatalf("Trojan network settings = %#v", got.NetworkSettings)
	}
}

func TestBuildNodeConfigIncludesOxriftPolicies(t *testing.T) {
	server := testServer(node.VLess, node.Config{Port: 443, StreamType: node.StreamTCP, TLSType: node.TLS})
	server.Client.SNI = "v.example.com"
	routing := json.RawMessage(`{"schema_version":1,"outbounds":{"direct":{"protocol":"direct"}},"routing":{"default_outbound":"direct"}}`)
	multiplex := json.RawMessage(`{"enabled":true,"protocols":["h2mux"],"max_streams_per_connection":16}`)
	settings := &NodeSettings{
		ListenIP: "0.0.0.0", CertMode: "http",
		OxriftRouting: routing, OxriftMultiplex: multiplex,
	}
	got, err := buildNodeConfig(server, settings, 60, 60)
	if err != nil {
		t.Fatal(err)
	}
	if string(got.OxriftRouting) != string(routing) || string(got.OxriftMultiplex) != string(multiplex) {
		t.Fatalf("oxrift fields = %s / %s", got.OxriftRouting, got.OxriftMultiplex)
	}
	if got.OxriftTuic != nil {
		t.Fatalf("unset oxrift_tuic = %s", got.OxriftTuic)
	}
	body, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"oxrift_routing":{`) ||
		!strings.Contains(string(body), `"oxrift_multiplex":{`) {
		t.Fatalf("config JSON = %s", body)
	}
	if strings.Contains(string(body), `"oxrift_tuic"`) {
		t.Fatalf("unset oxrift_tuic was serialized: %s", body)
	}
}
