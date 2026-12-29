package guard

import (
	"testing"

	"goboard/internal/node"
	"goboard/internal/store/db"
)

func TestRewriteDomainsPreservesOriginalTLSAndHost(t *testing.T) {
	original := []db.Server{
		{
			ID: 1, Name: "vmess", Protocol: node.VMess, Host: "node.example.com",
			Config: node.Config{StreamType: node.StreamWS, TLSType: node.TLS},
			Client: node.Client{SNI: "node.example.com"},
		},
		{
			ID: 2, Name: "xhttp", Protocol: node.VLess, Host: "x.example.com",
			Config: node.Config{StreamType: node.StreamXHTTP, TLSType: node.TLS, XHTTPSettings: &node.XHTTPSettings{}},
			Client: node.Client{SNI: "x.example.com"},
		},
		{
			ID: 3, Name: "plain", Protocol: node.VMess, Host: "plain.example.com",
			Config: node.Config{StreamType: node.StreamWS, TLSType: node.TLSNone},
		},
	}
	rules := []DomainRewriteRule{
		{UA: "Clash", Domain: "node.example.com", IP: "203.0.113.10"},
		{UA: "clash", Domain: "x.example.com", IP: "203.0.113.11"},
		{UA: "CLASH", Domain: "plain.example.com", IP: "203.0.113.12"},
	}
	got := RewriteDomains(original, rules, "ClashMeta/1.0")
	if got[0].Host != "203.0.113.10" || got[0].Client.SNI != "node.example.com" || got[0].Client.Host != "node.example.com" {
		t.Fatalf("vmess rewrite = %+v", got[0])
	}
	if got[1].Host != "203.0.113.11" || got[1].Client.SNI != "x.example.com" ||
		got[1].Config.XHTTPSettings == nil || got[1].Config.XHTTPSettings.Host != "x.example.com" {
		t.Fatalf("xhttp rewrite = %+v", got[1])
	}
	if got[2].Host != "203.0.113.12" || got[2].Client.SNI != "" || got[2].Client.Host != "plain.example.com" {
		t.Fatalf("plain rewrite = %+v", got[2])
	}
	if original[0].Host != "node.example.com" || original[1].Config.XHTTPSettings.Host != "" {
		t.Fatal("rewrite mutated the input servers")
	}
	if unchanged := RewriteDomains(original, rules, "Shadowrocket"); unchanged[0].Host != "node.example.com" {
		t.Fatalf("non-matching UA changed host: %+v", unchanged[0])
	}
}

func TestExternalNodeWhitelistKeyMatchesNegativeServerID(t *testing.T) {
	servers := []db.Server{
		{ID: 7, Name: "internal", Protocol: node.VMess},
		{ID: -9, Name: "external", Protocol: node.VMess},
	}
	rules := []NodeWhitelistRule{
		{UA: "internal-client", Nodes: []NodeRef{{Type: string(node.VMess), ID: 7}}},
		{UA: "external-client", Nodes: []NodeRef{{Type: "external", ID: 9}}},
	}
	got := applyNodeWhitelist(servers, rules, "internal-client")
	if len(got) != 1 || got[0].ID != 7 {
		t.Fatalf("internal whitelist = %+v", got)
	}
	got = applyNodeWhitelist(servers, rules, "external-client")
	if len(got) != 1 || got[0].ID != -9 {
		t.Fatalf("external whitelist = %+v", got)
	}
}
