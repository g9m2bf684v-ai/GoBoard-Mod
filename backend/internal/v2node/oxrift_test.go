package v2node

import (
	"encoding/json"
	"strings"
	"testing"

	"goboard/internal/node"
)

const validOxriftPolicyJSON = `{
  "schema_version": 1,
  "outbounds": {
    "direct": {"protocol": "direct"},
    "proxy": {
      "protocol": "vless",
      "server": "edge.example.com",
      "port": 443,
      "uuid": "4b39503a-89ba-4e56-912b-99a97345983a",
      "transport": {"type": "ws", "path": "/ws"},
      "security": {"type": "tls", "server_name": "edge.example.com"}
    }
  },
  "dns": {
    "default_nameserver": "public",
    "nameserver": {
      "public": "https://dns.example.net/dns-query",
      "office": {"address": "udp://192.0.2.53", "via": "proxy"}
    }
  },
  "geodata": {
    "geosite": {"url": "https://example.com/geosite.dat"},
    "geoip": {"main": {"url": "https://example.com/geoip.dat"}}
  },
  "routing": {
    "default_outbound": "proxy",
    "resolve_destination": true,
    "rules": [
      {"match": {"domain_suffixes": ["example.com"], "user_ids": [1, 2]}, "outbound": "direct"},
      {"match": {"destination_ports": [80, 443], "and": [{"network": "tcp"}]}, "sub_rule": "web"}
    ],
    "sub_rules": {
      "web": [
        {"match": {"ip_cidrs": ["192.0.2.0/24"]}, "outbound": "direct"}
      ]
    }
  }
}`

func decodePolicy(t *testing.T, raw string) map[string]any {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var policy map[string]any
	if err := dec.Decode(&policy); err != nil {
		t.Fatal(err)
	}
	return policy
}

func policyJSON(t *testing.T, policy map[string]any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(policy)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestNormalizeOxriftRoutingAcceptsNativePolicy(t *testing.T) {
	got, err := normalizeOxriftRouting(json.RawMessage(validOxriftPolicyJSON))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 {
		t.Fatal("routing was dropped")
	}
	var body map[string]any
	if err := json.Unmarshal(got, &body); err != nil {
		t.Fatal(err)
	}
	if body["schema_version"] != float64(1) {
		t.Fatalf("schema_version = %#v", body["schema_version"])
	}
	if _, ok := body["outbounds"].(map[string]any)["proxy"]; !ok {
		t.Fatalf("outbounds = %#v", body["outbounds"])
	}
}

func TestNormalizeOxriftRoutingEmptyIsNil(t *testing.T) {
	for _, raw := range []json.RawMessage{nil, {}, json.RawMessage("null"), json.RawMessage("  ")} {
		got, err := normalizeOxriftRouting(raw)
		if err != nil || got != nil {
			t.Fatalf("normalize(%q) = %#v, %v", raw, got, err)
		}
	}
}

func TestNormalizeOxriftRoutingRejectsUnsupportedPolicy(t *testing.T) {
	base := decodePolicy(t, validOxriftPolicyJSON)
	tests := []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"outbound_groups", func(p map[string]any) { p["outbound_groups"] = map[string]any{} }},
		{"rule_providers", func(p map[string]any) { p["rule_providers"] = map[string]any{} }},
		{"top-level asn_file", func(p map[string]any) { p["asn_file"] = "GeoLite2-ASN.mmdb" }},
		{"routing asn_file", func(p map[string]any) {
			p["routing"].(map[string]any)["asn_file"] = "GeoLite2-ASN.mmdb"
		}},
		{"schema_version", func(p map[string]any) { p["schema_version"] = json.Number("2") }},
		{"xray settings", func(p map[string]any) {
			p["outbounds"].(map[string]any)["proxy"].(map[string]any)["settings"] = map[string]any{}
		}},
		{"xray streamSettings", func(p map[string]any) {
			p["outbounds"].(map[string]any)["proxy"].(map[string]any)["transport"].(map[string]any)["streamSettings"] = map[string]any{}
		}},
		{"xray vnext", func(p map[string]any) {
			p["outbounds"].(map[string]any)["proxy"].(map[string]any)["vnext"] = []any{}
		}},
		{"xray servers", func(p map[string]any) {
			p["outbounds"].(map[string]any)["proxy"].(map[string]any)["servers"] = []any{}
		}},
		{"xray tlsSettings", func(p map[string]any) {
			p["outbounds"].(map[string]any)["proxy"].(map[string]any)["security"].(map[string]any)["tlsSettings"] = map[string]any{}
		}},
		{"xray realitySettings", func(p map[string]any) {
			p["outbounds"].(map[string]any)["proxy"].(map[string]any)["security"].(map[string]any)["realitySettings"] = map[string]any{}
		}},
		{"xray allowInsecure", func(p map[string]any) {
			p["outbounds"].(map[string]any)["proxy"].(map[string]any)["security"].(map[string]any)["allowInsecure"] = true
		}},
		{"xray spiderX", func(p map[string]any) {
			p["outbounds"].(map[string]any)["proxy"].(map[string]any)["security"].(map[string]any)["spiderX"] = "/"
		}},
		{"local certificate_file", func(p map[string]any) {
			p["outbounds"].(map[string]any)["proxy"].(map[string]any)["security"].(map[string]any)["certificate_file"] = "/etc/cert.pem"
		}},
		{"local ca_file", func(p map[string]any) {
			p["outbounds"].(map[string]any)["proxy"].(map[string]any)["security"].(map[string]any)["ca_file"] = "/etc/ca.pem"
		}},
		{"local private_key", func(p map[string]any) {
			p["outbounds"].(map[string]any)["proxy"].(map[string]any)["security"].(map[string]any)["private_key"] = "secret"
		}},
		{"secret reference file", func(p map[string]any) {
			p["outbounds"].(map[string]any)["proxy"].(map[string]any)["uuid"] = map[string]any{"file": "/etc/uuid"}
		}},
		{"geodata file", func(p map[string]any) {
			p["geodata"].(map[string]any)["geosite"] = map[string]any{"file": "/etc/geosite.dat"}
		}},
		{"geodata named file", func(p map[string]any) {
			p["geodata"].(map[string]any)["geoip"] = map[string]any{"main": map[string]any{"file": "/etc/geoip.dat"}}
		}},
		{"selector asn", func(p map[string]any) {
			p["routing"].(map[string]any)["rules"].([]any)[0].(map[string]any)["match"].(map[string]any)["asn"] = []any{json.Number("13335")}
		}},
		{"selector source_asn", func(p map[string]any) {
			p["routing"].(map[string]any)["rules"].([]any)[0].(map[string]any)["match"].(map[string]any)["source_asn"] = []any{json.Number("4134")}
		}},
		{"users and user_ids", func(p map[string]any) {
			selector := p["routing"].(map[string]any)["rules"].([]any)[0].(map[string]any)["match"].(map[string]any)
			selector["users"] = []any{"alice"}
		}},
		{"unknown default outbound", func(p map[string]any) {
			p["routing"].(map[string]any)["default_outbound"] = "missing"
		}},
		{"unknown rule outbound", func(p map[string]any) {
			p["routing"].(map[string]any)["rules"].([]any)[0].(map[string]any)["outbound"] = "missing"
		}},
		{"unknown sub_rule", func(p map[string]any) {
			p["routing"].(map[string]any)["rules"].([]any)[1].(map[string]any)["sub_rule"] = "missing"
		}},
		{"dns unknown selection", func(p map[string]any) {
			p["dns"].(map[string]any)["default_nameserver"] = "missing"
		}},
		{"dns unknown via", func(p map[string]any) {
			p["dns"].(map[string]any)["nameserver"].(map[string]any)["office"].(map[string]any)["via"] = "missing"
		}},
		{"proxy missing server", func(p map[string]any) {
			delete(p["outbounds"].(map[string]any)["proxy"].(map[string]any), "server")
		}},
		{"proxy missing port", func(p map[string]any) {
			delete(p["outbounds"].(map[string]any)["proxy"].(map[string]any), "port")
		}},
		{"unsupported outbound protocol", func(p map[string]any) {
			p["outbounds"].(map[string]any)["proxy"].(map[string]any)["protocol"] = "tuic"
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			policy := decodePolicy(t, string(policyJSON(t, base)))
			tt.mutate(policy)
			if got, err := normalizeOxriftRouting(policyJSON(t, policy)); err == nil {
				t.Fatalf("normalize accepted invalid policy, got %s", got)
			}
		})
	}
}

func TestNormalizeOxriftRoutingRejectsNonObjectAndHuge(t *testing.T) {
	for _, raw := range []string{`"text"`, `[]`, `1`, `true`} {
		if _, err := normalizeOxriftRouting(json.RawMessage(raw)); err == nil {
			t.Fatalf("normalize accepted %s", raw)
		}
	}
	huge := `{"schema_version":1,"outbounds":{},"routing":{"default_outbound":"direct"},"dns":` +
		strings.Repeat(" ", maxOxriftPolicyBytes) + `}`
	if _, err := normalizeOxriftRouting(json.RawMessage(huge)); err == nil {
		t.Fatal("oversized policy was accepted")
	}
}

func TestNormalizeOxriftMultiplex(t *testing.T) {
	vless := testServer(node.VLess, node.Config{Port: 443})
	valid := json.RawMessage(`{"enabled":true,"protocols":["h2mux","smux"],"max_streams_per_connection":16,"require_padding":false}`)
	got, err := normalizeOxriftMultiplex(vless, valid)
	if err != nil || len(got) == 0 {
		t.Fatalf("valid multiplex = %s, %v", got, err)
	}
	for _, raw := range []json.RawMessage{nil, json.RawMessage("null"), json.RawMessage(" ")} {
		got, err := normalizeOxriftMultiplex(vless, raw)
		if err != nil || got != nil {
			t.Fatalf("empty multiplex(%q) = %#v, %v", raw, got, err)
		}
	}
	for _, server := range []*struct {
		protocol node.Protocol
		name     string
	}{
		{node.Shadowsocks, "shadowsocks"}, {node.TUIC, "tuic"}, {node.Hysteria, "hysteria2"},
		{node.Mieru, "mieru"}, {node.Trojan, "trojan"},
	} {
		s := testServer(server.protocol, node.Config{Port: 443})
		if _, err := normalizeOxriftMultiplex(s, valid); err == nil {
			t.Fatalf("multiplex accepted for %s", server.name)
		}
	}
	invalid := []string{
		`{"protocols":[]}`,
		`{"protocols":["h2mux","h2mux"]}`,
		`{"protocols":["unknown"]}`,
		`{"max_streams_per_connection":0}`,
		`{"max_streams_per_connection":129}`,
		`{"max_streams_per_connection":"16"}`,
		`{"unknown":true}`,
		`[]`,
		`{"enabled":true,"protocols":"h2mux"}`,
	}
	for _, raw := range invalid {
		if _, err := normalizeOxriftMultiplex(vless, json.RawMessage(raw)); err == nil {
			t.Fatalf("invalid multiplex accepted: %s", raw)
		}
	}
}

func TestNormalizeOxriftTuic(t *testing.T) {
	tuic := testServer(node.TUIC, node.Config{Port: 443})
	got, err := normalizeOxriftTuic(tuic, json.RawMessage(`{"brutal_mbps":100}`))
	if err != nil || len(got) == 0 {
		t.Fatalf("valid tuic = %s, %v", got, err)
	}
	for _, raw := range []json.RawMessage{nil, json.RawMessage("null")} {
		got, err := normalizeOxriftTuic(tuic, raw)
		if err != nil || got != nil {
			t.Fatalf("empty tuic(%q) = %#v, %v", raw, got, err)
		}
	}
	for _, raw := range []string{`"bbr"`, `{"brutal_mbps":0}`, `{"brutal_mbps":-1}`, `{"brutal_mbps":"100"}`, `{}`, `{"brutal_mbps":100,"x":1}`} {
		if _, err := normalizeOxriftTuic(tuic, json.RawMessage(raw)); err == nil {
			t.Fatalf("invalid tuic accepted: %s", raw)
		}
	}
	if _, err := normalizeOxriftTuic(testServer(node.VLess, node.Config{Port: 443}), json.RawMessage(`{"brutal_mbps":100}`)); err == nil {
		t.Fatal("tuic policy accepted for a VLESS node")
	}
}
