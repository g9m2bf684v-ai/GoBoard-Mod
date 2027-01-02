package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/goccy/go-yaml"
	"golang.org/x/net/dns/dnsmessage"

	"goboard/internal/node"
)

func TestNormalizeProxyAddress(t *testing.T) {
	valid := []string{
		"",
		"socks5://127.0.0.1:1080",
		"socks5h://user:pass@proxy.example.com:1080",
		"http://proxy.example.com:8080",
		"https://proxy.example.com",
		"vless://11111111-1111-1111-1111-111111111111@v.example.com:443?security=tls&sni=v.example.com",
		"trojan://secret@t.example.com:443?sni=t.example.com",
		"anytls://secret@a.example.com:443?sni=a.example.com",
		"naive+https://user:pass@n.example.com:443",
		"mierus://user:pass@m.example.com?port=1234&protocol=TCP",
	}
	for _, raw := range valid {
		got, err := normalizeProxyAddress(raw)
		if err != nil {
			t.Errorf("normalizeProxyAddress(%q): %v", raw, err)
			continue
		}
		if got != raw {
			t.Errorf("normalizeProxyAddress(%q) = %q", raw, got)
		}
	}
	for _, raw := range []string{
		"ftp://proxy.example.com:21",
		"socks5://proxy.example.com",
		"http://proxy.example.com/path",
		"vless://missing-host",
	} {
		if _, err := normalizeProxyAddress(raw); err == nil {
			t.Errorf("normalizeProxyAddress(%q) should fail", raw)
		}
	}
}

func TestExtractExternalDoHURL(t *testing.T) {
	conf := "# generated\nproxy-dns-server: \"https://dns.example.com/dns-query\" # primary\n"
	got, err := extractExternalDoHURL(conf, false)
	if err != nil || got != "https://dns.example.com/dns-query" {
		t.Fatalf("extract proxy-dns-server = %q, %v", got, err)
	}
	got, err = extractExternalDoHURL("custom = https://doh.example.com/query\n", false)
	if err != nil || got != "https://doh.example.com/query" {
		t.Fatalf("extract fallback URL = %q, %v", got, err)
	}
	if _, err := extractExternalDoHURL("nothing here", false); err == nil {
		t.Fatal("conf without DoH must fail")
	}
}

func TestExternalDoHJSONResolutionAndProxyTest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("name") != "source.example.test" {
			http.Error(w, "bad name", http.StatusBadRequest)
			return
		}
		if r.URL.Query().Get("type") == "AAAA" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Status": 0,
				"Answer": []map[string]any{{"type": 28, "data": "2001:db8::7"}},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Status": 0,
			"Answer": []map[string]any{{"type": 1, "data": "203.0.113.7"}},
		})
	}))
	defer server.Close()
	endpoint := server.URL + "/dns-query"
	v4, v6, err := resolveExternalSourceIPsViaDoH(context.Background(), endpoint, "", "source.example.test", true, "both")
	if err != nil {
		t.Fatal(err)
	}
	if v4 != "203.0.113.7" || v6 != "2001:db8::7" {
		t.Fatalf("DoH source = %q / %q", v4, v6)
	}
	s := &ExternalNodes{}
	result, err := s.TestProxy(context.Background(), ExternalProxyTestInput{
		ProxyDNSURL: endpoint, DDNSSourceDomain: "source.example.test", AllowPrivate: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.OK || result.IP != "203.0.113.7" {
		t.Fatalf("TestProxy = %+v", result)
	}
}

func TestExternalDoHWireFallback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			http.Error(w, "json unsupported", http.StatusBadRequest)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "read", http.StatusBadRequest)
			return
		}
		var query dnsmessage.Message
		if err := query.Unpack(body); err != nil {
			http.Error(w, "unpack", http.StatusBadRequest)
			return
		}
		response := dnsmessage.Message{
			Header:    dnsmessage.Header{Response: true, RecursionAvailable: true},
			Questions: query.Questions,
			Answers: []dnsmessage.Resource{{
				Header: dnsmessage.ResourceHeader{Name: query.Questions[0].Name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET, TTL: 60},
				Body:   &dnsmessage.AResource{A: [4]byte{198, 51, 100, 7}},
			}},
		}
		packed, err := response.Pack()
		if err != nil {
			http.Error(w, "pack", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/dns-message")
		_, _ = w.Write(packed)
	}))
	defer server.Close()
	ips, err := lookupExternalDoH(context.Background(), server.URL+"/dns-query", "", "source.example.test", 1, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(ips) != 1 || ips[0] != "198.51.100.7" {
		t.Fatalf("wire DoH IPs = %v", ips)
	}
}

func TestNodeProxyMihomoConfig(t *testing.T) {
	vless := ExternalNodeInput{
		Name: "node", Protocol: node.VLess, Host: "v.example.com", Port: 443,
		Config: node.Config{Port: 443, StreamType: node.StreamTCP, TLSType: node.TLS},
		Client: externalClient{Client: node.Client{SNI: "v.example.com"}, FixedUUID: "11111111-1111-1111-1111-111111111111"},
	}
	raw, err := buildNodeProxyMihomoConfig(vless, 21234)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{"socks-port: 21234", "type: vless", "MATCH,PROXY", "bind-address: 127.0.0.1"} {
		if !strings.Contains(text, want) {
			t.Fatalf("mihomo config missing %q:\n%s", want, text)
		}
	}
	var doc struct {
		DNS struct {
			Enable                bool     `yaml:"enable"`
			IPv6                  bool     `yaml:"ipv6"`
			EnhancedMode          string   `yaml:"enhanced-mode"`
			DefaultNameserver     []string `yaml:"default-nameserver"`
			Nameserver            []string `yaml:"nameserver"`
			ProxyServerNameserver []string `yaml:"proxy-server-nameserver"`
		} `yaml:"dns"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("mihomo config is not valid YAML: %v", err)
	}
	if !doc.DNS.Enable || doc.DNS.IPv6 || (doc.DNS.EnhancedMode != "normal" && doc.DNS.EnhancedMode != "redir-host") {
		t.Fatalf("mihomo dns block = %+v", doc.DNS)
	}
	for _, want := range []string{"223.5.5.5", "119.29.29.29", "1.1.1.1", "8.8.8.8"} {
		if !slices.Contains(doc.DNS.DefaultNameserver, want) {
			t.Fatalf("mihomo default-nameserver missing %q: %+v", want, doc.DNS.DefaultNameserver)
		}
	}
	for _, want := range []string{
		"https://223.5.5.5/dns-query", "https://1.1.1.1/dns-query", "https://dns.alidns.com/dns-query",
	} {
		if !slices.Contains(doc.DNS.Nameserver, want) {
			t.Fatalf("mihomo nameserver missing %q: %+v", want, doc.DNS.Nameserver)
		}
		if !slices.Contains(doc.DNS.ProxyServerNameserver, want) {
			t.Fatalf("mihomo proxy-server-nameserver missing %q: %+v", want, doc.DNS.ProxyServerNameserver)
		}
	}
	naive := ExternalNodeInput{
		Name: "node", Protocol: node.Naive, Host: "n.example.com", Port: 443,
		Config: node.Config{Port: 443, TLSType: node.TLS},
		Client: externalClient{Client: node.Client{SNI: "n.example.com"}, FixedUsername: "u", FixedPassword: "p"},
	}
	raw, err = buildNodeProxyMihomoConfig(naive, 21235)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "type: naive") {
		t.Fatalf("naive mihomo config = %s", raw)
	}
}

func TestCloudflareZoneLookupUsesCache(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Header.Get("Authorization") != "Bearer test-token" {
			_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "errors": []map[string]string{{"message": "bad token"}}})
			return
		}
		name := r.URL.Query().Get("name")
		result := []map[string]string{}
		if name == "example.com" {
			result = []map[string]string{{"id": "zone-123", "name": name}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": result})
	}))
	defer server.Close()
	oldBase, oldClient := cloudflareAPIBase, externalPublicHTTPClient
	cloudflareAPIBase = server.URL
	externalPublicHTTPClient = &http.Client{Timeout: 2 * time.Second}
	t.Cleanup(func() {
		cloudflareAPIBase = oldBase
		externalPublicHTTPClient = oldClient
	})
	s := NewExternalNodes(nil, &SettingsStore{})
	zone, err := s.lookupCloudflareZoneID(context.Background(), "test-token", "sub.example.com")
	if err != nil || zone != "zone-123" {
		t.Fatalf("zone = %q, %v", zone, err)
	}
	if requests != 2 {
		t.Fatalf("zone lookup requests = %d, want 2", requests)
	}
	if zone, err = s.lookupCloudflareZoneID(context.Background(), "test-token", "sub.example.com"); err != nil || zone != "zone-123" {
		t.Fatalf("cached zone = %q, %v", zone, err)
	}
	if requests != 2 {
		t.Fatalf("cache did not prevent lookup: %d requests", requests)
	}
}

func TestExternalHealthURLModeAndICMPFallback(t *testing.T) {
	useDirectURLProbe(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	s := &ExternalNodes{}
	n := &ExternalNode{Protocol: node.Naive, HealthMode: "url", HealthURL: server.URL, AllowPrivate: true}
	if err := s.probeExternalNode(context.Background(), n, time.Second); err != nil {
		t.Fatalf("url probe: %v", err)
	}
	n.HealthMode = "url"
	n.HealthURL = server.URL + "/missing"
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	if err := s.probeExternalNode(context.Background(), n, time.Second); err == nil {
		t.Fatal("URL 500 must fail")
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	dir := t.TempDir()
	script := filepath.Join(dir, "ping")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho 'ping: socket: Operation not permitted' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	icmp := &ExternalNode{
		Protocol: node.Naive, HealthMode: "icmp", Host: "127.0.0.1",
		Port: int32(listener.Addr().(*net.TCPAddr).Port), AllowPrivate: true,
	}
	if err := s.probeExternalNode(context.Background(), icmp, 5*time.Second); err != nil {
		t.Fatalf("ICMP probe should fall back to TCP: %v", err)
	}
}

func TestShouldResyncAfterHealthFailure(t *testing.T) {
	if shouldResyncAfterHealthFailure(&ExternalNode{DDNSEnabled: true, HealthFailCount: 1}) {
		t.Fatal("first failure must not resync")
	}
	if !shouldResyncAfterHealthFailure(&ExternalNode{DDNSEnabled: true, HealthFailCount: 2}) {
		t.Fatal("second consecutive failure should resync")
	}
	if shouldResyncAfterHealthFailure(&ExternalNode{DDNSEnabled: false, HealthFailCount: 2}) {
		t.Fatal("DDNS-disabled node must not resync")
	}
}

func TestNormalizeExternalIDs(t *testing.T) {
	ids, err := normalizeExternalIDs([]int64{3, 1, 3, 2})
	if err != nil || len(ids) != 3 || ids[0] != 3 || ids[2] != 2 {
		t.Fatalf("normalizeExternalIDs = %v, %v", ids, err)
	}
	if _, err := normalizeExternalIDs(nil); err == nil {
		t.Fatal("empty IDs must fail")
	}
	if _, err := normalizeExternalIDs([]int64{1, 0}); err == nil {
		t.Fatal("non-positive ID must fail")
	}
}

func TestFetchExternalDoHConfAndSSRFGuard(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "proxy-dns-server: https://dns.example.com/dns-query\n")
	}))
	defer server.Close()
	endpoint, err := fetchExternalDoHConf(context.Background(), server.URL+"/dns.conf", "", true)
	if err != nil || endpoint != "https://dns.example.com/dns-query" {
		t.Fatalf("fetch .conf = %q, %v", endpoint, err)
	}
	if _, err := fetchExternalDoHConf(context.Background(), server.URL+"/dns.conf", "", false); err == nil {
		t.Fatal("loopback .conf URL must be blocked without allow_private")
	}
}

func TestNodeProxySingBoxConfig(t *testing.T) {
	vless := ExternalNodeInput{
		Name: "node", Protocol: node.VLess, Host: "v.example.com", Port: 443,
		Config: node.Config{Port: 443, StreamType: node.StreamWS, TLSType: node.TLS, Path: "/ws"},
		Client: externalClient{Client: node.Client{SNI: "v.example.com", Host: "v.example.com"}, FixedUUID: "11111111-1111-4111-8111-111111111111"},
	}
	raw, fileName, err := buildNodeProxyConfig(vless, 21234, nodeProxyCoreSingBox)
	if err != nil {
		t.Fatal(err)
	}
	if fileName != "config.json" {
		t.Fatalf("sing-box config filename = %q", fileName)
	}
	var doc struct {
		DNS struct {
			Servers []map[string]any `json:"servers"`
			Final   string           `json:"final"`
		} `json:"dns"`
		Inbounds  []map[string]any `json:"inbounds"`
		Outbounds []map[string]any `json:"outbounds"`
		Route     map[string]any   `json:"route"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Inbounds) == 0 || doc.Inbounds[0]["type"] != "mixed" || doc.Inbounds[0]["listen_port"] != float64(21234) {
		t.Fatalf("sing-box inbounds = %+v", doc.Inbounds)
	}
	var nodeOutbound map[string]any
	for _, outbound := range doc.Outbounds {
		if outbound["tag"] == "node" {
			nodeOutbound = outbound
			break
		}
	}
	if nodeOutbound == nil || nodeOutbound["type"] != "vless" || nodeOutbound["uuid"] != vless.Client.FixedUUID {
		t.Fatalf("sing-box node outbound = %+v", nodeOutbound)
	}
	if nodeOutbound["transport"] == nil || nodeOutbound["tls"] == nil {
		t.Fatalf("sing-box node missing transport/tls: %+v", nodeOutbound)
	}
	var localDNS, udp223, doh1111 bool
	for _, server := range doc.DNS.Servers {
		switch server["type"] {
		case "local":
			localDNS = true
		case "udp":
			udp223 = udp223 || server["server"] == "223.5.5.5"
		case "https":
			doh1111 = doh1111 || server["server"] == "1.1.1.1"
		}
	}
	if !localDNS || !udp223 || !doh1111 || doc.DNS.Final == "" {
		t.Fatalf("sing-box dns servers = %+v (local=%v udp223=%v doh1111=%v)",
			doc.DNS.Servers, localDNS, udp223, doh1111)
	}
	defaultResolver, ok := doc.Route["default_domain_resolver"].(map[string]any)
	if !ok || defaultResolver["server"] == "" || defaultResolver["strategy"] != "prefer_ipv4" {
		t.Fatalf("sing-box route default_domain_resolver = %+v", doc.Route["default_domain_resolver"])
	}
	nodeResolver, ok := nodeOutbound["domain_resolver"].(map[string]any)
	if !ok || nodeResolver["server"] == "" || nodeResolver["strategy"] != "prefer_ipv4" {
		t.Fatalf("sing-box node domain_resolver = %+v", nodeOutbound["domain_resolver"])
	}
	if doc.Route["final"] != "proxy" {
		t.Fatalf("sing-box route = %+v", doc.Route)
	}

	mieru := ExternalNodeInput{
		Name: "node", Protocol: node.Mieru, Host: "m.example.com", Port: 443,
		Config: node.Config{Port: 443, Transport: node.TransportTCP},
		Client: externalClient{Client: node.Client{SNI: "m.example.com"}, FixedUsername: "u", FixedPassword: "p"},
	}
	if _, _, err := buildNodeProxyConfig(mieru, 21235, nodeProxyCoreSingBox); err == nil {
		t.Fatal("sing-box must reject mieru")
	}
}

func TestFindNodeProxyCoresPrefersMihomo(t *testing.T) {
	dir := t.TempDir()
	mihomo := filepath.Join(dir, "mihomo-test")
	singBox := filepath.Join(dir, "sing-box-test")
	for _, path := range []string{mihomo, singBox} {
		if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GOBOARD_MIHOMO_BIN", mihomo)
	t.Setenv("GOBOARD_SINGBOX_BIN", singBox)
	t.Setenv("GOBOARD_PROXY_CORE", "")
	t.Setenv("GVB_PROXY_CORE", "")
	cores := findNodeProxyCores()
	mihomoIndex, singBoxIndex := -1, -1
	for i, core := range cores {
		switch core.path {
		case mihomo:
			mihomoIndex = i
			if core.kind != nodeProxyCoreMihomo {
				t.Fatalf("mihomo kind = %s", core.kind)
			}
		case singBox:
			singBoxIndex = i
			if core.kind != nodeProxyCoreSingBox {
				t.Fatalf("sing-box kind = %s", core.kind)
			}
		}
	}
	if mihomoIndex < 0 || singBoxIndex < 0 || mihomoIndex > singBoxIndex {
		t.Fatalf("core order = %+v (mihomo=%d, sing-box=%d)", cores, mihomoIndex, singBoxIndex)
	}
}

func TestTestProxyNodeLinkMissingCoreIsReported(t *testing.T) {
	oldCandidates := nodeProxyCoreCandidates
	nodeProxyCoreCandidates = func() []nodeProxyCore { return nil }
	t.Cleanup(func() { nodeProxyCoreCandidates = oldCandidates })
	result, err := (&ExternalNodes{}).TestProxy(context.Background(), ExternalProxyTestInput{
		ProxyURL: "vless://11111111-1111-4111-8111-111111111111@93.184.216.34:443?security=tls&sni=v.example.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result == nil || result.OK || !strings.Contains(result.Error, "缺少代理核心") {
		t.Fatalf("proxy test result = %+v", result)
	}
}

func TestTestProxyAggregatesAllCandidates(t *testing.T) {
	oldProbe := externalProxyTestProbe
	t.Cleanup(func() { externalProxyTestProbe = oldProbe })
	var probes atomic.Int32
	externalProxyTestProbe = func(_ *ExternalNodes, _ context.Context, candidate proxyPoolCandidate, _ ExternalProxyTestInput, _, _ string) (string, int64, error) {
		probes.Add(1)
		switch candidate.URI {
		case "socks5://node1.example:1080":
			return "", 0, errors.New("无法解析目标域名 node1.example")
		case "socks5://node2.example:1080":
			return "", 0, context.DeadlineExceeded
		default:
			return "", 12, nil
		}
	}
	pool := strings.Join([]string{
		"socks5://node1.example:1080",
		"socks5://node2.example:1080",
		"socks5://node3.example:1080",
	}, "\n")
	result, err := (&ExternalNodes{}).TestProxy(context.Background(), ExternalProxyTestInput{
		ProxyURL: pool, AllowPrivate: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if probes.Load() != 3 || !result.OK || result.Total != 3 || result.Healthy != 1 || result.Failed != 2 ||
		result.DNSFailed != 1 || result.TimedOut != 1 {
		t.Fatalf("aggregated proxy test result = %+v (probes=%d)", result, probes.Load())
	}
}

func TestExternalProxyRejectsPrivateHostWithoutAllowPrivate(t *testing.T) {
	if _, err := newExternalProxyTransport(context.Background(), "http://127.0.0.1:18080", time.Second, false, false); err == nil {
		t.Fatal("private proxy host was accepted without allow_private")
	}
	s := &ExternalNodes{}
	if _, err := s.TestProxy(context.Background(), ExternalProxyTestInput{ProxyURL: "http://127.0.0.1:1"}); err == nil {
		t.Fatal("TestProxy accepted a private proxy host without allow_private")
	}
}

func TestExternalProxyTransportIsReused(t *testing.T) {
	a, err := getExternalProxyTransport(context.Background(), "http://127.0.0.1:18081", time.Second, true, true)
	if err != nil {
		t.Fatal(err)
	}
	b, err := getExternalProxyTransport(context.Background(), "http://127.0.0.1:18081", time.Second, true, true)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatal("proxy transport was rebuilt for the same proxy and policy")
	}
}

func TestProxyBridgeLimitEnvParsing(t *testing.T) {
	if got := proxyBridgeMaxProcessesFromEnv(""); got != defaultProxyBridgeMaxProcs {
		t.Fatalf("default max = %d", got)
	}
	if got := proxyBridgeMaxProcessesFromEnv("12"); got != 12 {
		t.Fatalf("max = %d", got)
	}
	if got := proxyBridgeMaxProcessesFromEnv("-1"); got != defaultProxyBridgeMaxProcs {
		t.Fatalf("invalid max = %d", got)
	}
	if got := proxyBridgeIdleTTLFromEnv(""); got != defaultProxyBridgeIdle {
		t.Fatalf("default idle = %s", got)
	}
	if got := proxyBridgeIdleTTLFromEnv("45s"); got != 45*time.Second {
		t.Fatalf("idle = %s", got)
	}
	if got := proxyBridgeIdleTTLFromEnv("120"); got != 120*time.Second {
		t.Fatalf("idle seconds = %s", got)
	}
}
