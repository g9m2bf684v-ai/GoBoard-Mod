package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const testVlessLink = "vless://11111111-1111-4111-8111-111111111111@a.example.com:443?security=tls&sni=a.example.com"
const testTrojanLink = "trojan://secret-password@b.example.com:443?sni=b.example.com"

func TestParseProxyPoolDeduplicatesCommentsAndClassifiesSubscriptions(t *testing.T) {
	raw := strings.Join([]string{
		"# comment",
		"",
		"socks5://user:pass@proxy.example.com:1080",
		"  " + testVlessLink + "  ",
		testVlessLink,
		"https://sub.example.com/sub?token=secret",
		"ftp://unsupported.example.com:21",
	}, "\r\n")
	pool, err := ParseProxyPool(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(pool.Items) != 3 || len(pool.Direct) != 2 || len(pool.Subscriptions) != 1 {
		t.Fatalf("pool = %+v", pool)
	}
	if pool.Direct[0] != "socks5://user:pass@proxy.example.com:1080" || pool.Direct[1] != testVlessLink {
		t.Fatalf("direct = %+v", pool.Direct)
	}
	if pool.Subscriptions[0] != "https://sub.example.com/sub?token=secret" {
		t.Fatalf("subscriptions = %+v", pool.Subscriptions)
	}
	if _, err := ParseProxyPool("ftp://only-garbage.example.com:21\n# comments only"); err == nil {
		t.Fatal("all-invalid pool must fail")
	}
}

func TestNormalizeProxyPoolTextPreservesLegacySingleLink(t *testing.T) {
	for _, raw := range []string{
		"socks5://user:pass@proxy.example.com:1080",
		"https://proxy.example.com",
		testVlessLink,
	} {
		got, err := normalizeProxyPoolText(raw)
		if err != nil || got != raw {
			t.Fatalf("normalize(%q) = %q, %v", raw, got, err)
		}
	}
	got, err := normalizeProxyPoolText("  # comment\n" + testVlessLink + "\n" + testVlessLink + "\n")
	if err != nil {
		t.Fatal(err)
	}
	if got != testVlessLink {
		t.Fatalf("normalized pool = %q", got)
	}
	empty, err := normalizeProxyPoolText("# comment only\n\n")
	if err != nil || empty != "" {
		t.Fatalf("comment-only pool = %q, %v", empty, err)
	}
}

func TestParseProxySubscriptionBase64AndClash(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString([]byte(testVlessLink + "\n" + testTrojanLink + "\n"))
	nodes, err := parseProxySubscription([]byte(encoded))
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 2 || !strings.Contains(nodes[0].Label, "***@a.example.com:443") ||
		strings.Contains(nodes[0].Label, "11111111") || strings.Contains(nodes[1].Label, "secret-password") {
		t.Fatalf("base64 nodes = %+v", nodes)
	}
	plain, err := parseProxySubscription([]byte(testVlessLink + "\n" + testTrojanLink + "\n"))
	if err != nil || len(plain) != 2 {
		t.Fatalf("plain nodes = %+v, %v", plain, err)
	}
	clash := []byte(`proxies:
  - name: hk
    type: trojan
    server: hk.example.com
    port: 443
    password: clash-secret
    sni: hk.example.com
  - name: us
    type: vless
    server: us.example.com
    port: 443
    uuid: 22222222-2222-4222-8222-222222222222
    tls: true
    servername: us.example.com
  - name: local-socks
    type: socks5
    server: 127.0.0.1
    port: 1080
    username: socks-user
    password: socks-secret
`)
	clashNodes, err := parseProxySubscription(clash)
	if err != nil {
		t.Fatal(err)
	}
	if len(clashNodes) != 3 {
		t.Fatalf("clash nodes = %+v", clashNodes)
	}
	for _, node := range clashNodes {
		if strings.Contains(node.Label, "clash-secret") || strings.Contains(node.Label, "22222222") ||
			strings.Contains(node.Label, "socks-secret") || strings.Contains(node.Label, "socks-user") {
			t.Fatalf("clash label leaked credentials: %q", node.Label)
		}
	}
	if clashNodes[2].URI != "socks5://socks-user:socks-secret@127.0.0.1:1080" || clashNodes[2].Input != nil {
		t.Fatalf("clash socks5 node = %+v", clashNodes[2])
	}
}

func TestProxySubscriptionCacheAndStaleIfError(t *testing.T) {
	var fetches atomic.Int32
	var fail atomic.Bool
	body := base64.StdEncoding.EncodeToString([]byte(testVlessLink + "\n" + testTrojanLink + "\n"))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fetches.Add(1)
		if fail.Load() {
			http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	s := &ExternalNodes{now: func() time.Time { return now }}
	subURL := server.URL + "/sub?token=secret"
	ctx := context.Background()
	first, err := s.resolveProxySubscription(ctx, subURL, true, false)
	if err != nil || len(first) != 2 {
		t.Fatalf("first fetch = %d, %v", len(first), err)
	}
	second, err := s.resolveProxySubscription(ctx, subURL, true, false)
	if err != nil || len(second) != 2 || fetches.Load() != 1 {
		t.Fatalf("cache fetch count = %d, err=%v", fetches.Load(), err)
	}
	now = now.Add(proxySubscriptionTTL + time.Minute)
	fail.Store(true)
	stale, err := s.resolveProxySubscription(ctx, subURL, true, false)
	if err != nil || len(stale) != 2 || fetches.Load() != 2 {
		t.Fatalf("stale cache = %d, fetches=%d, err=%v", len(stale), fetches.Load(), err)
	}
	now = now.Add(proxySubscriptionStaleFor + time.Minute)
	if _, err := s.resolveProxySubscription(ctx, subURL, true, false); err == nil {
		t.Fatal("expired stale cache must fail")
	}
	fail.Store(false)
	s.invalidateProxySubscriptions(subURL)
	if _, err := s.resolveProxySubscription(ctx, subURL, true, false); err != nil {
		t.Fatal(err)
	}
	if fetches.Load() != 4 {
		t.Fatalf("invalidation did not force a fetch: %d", fetches.Load())
	}
}

func TestProxyPoolRoundRobinAndFailover(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	s := &ExternalNodes{now: func() time.Time { return now }}
	pool := strings.Join([]string{
		"socks5://127.0.0.1:1080",
		"socks5://127.0.0.1:1081",
		"socks5://127.0.0.1:1082",
	}, "\n")
	n := &ExternalNode{ID: 1, ProxyURL: pool, AllowPrivate: true}
	ctx := context.Background()
	var chosen []string
	run := func(failFirst bool) error {
		failed := false
		return s.withProxyPool(ctx, n, func(_ context.Context, endpoint externalProxyEndpoint) error {
			chosen = append(chosen, endpoint.Candidate.URI)
			if failFirst && !failed && strings.HasSuffix(endpoint.Candidate.URI, ":1080") {
				failed = true
				return errors.New("HTTP 403")
			}
			return nil
		})
	}
	for i := 0; i < 3; i++ {
		if err := run(false); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		"socks5://127.0.0.1:1080", "socks5://127.0.0.1:1081", "socks5://127.0.0.1:1082",
	}
	if len(chosen) != len(want) {
		t.Fatalf("chosen = %v", chosen)
	}
	for i := range want {
		if chosen[i] != want[i] {
			t.Fatalf("round robin = %v, want %v", chosen, want)
		}
	}
	if status := s.proxyStatus(1); status.ActiveIndex != 2 || status.Total != 3 || status.Healthy != 3 ||
		status.ActiveLabel != "socks5://127.0.0.1:1082" {
		t.Fatalf("pool metadata after round robin = %+v", status)
	}
	// The pointer wrapped after the third update, so the next cycle retries
	// :1080 first, fails over to :1081 and puts :1080 on cooldown.
	chosen = nil
	if err := run(true); err != nil {
		t.Fatal(err)
	}
	if len(chosen) != 2 || chosen[0] != "socks5://127.0.0.1:1080" || chosen[1] != "socks5://127.0.0.1:1081" {
		t.Fatalf("failover chosen = %v", chosen)
	}
	state := s.poolState(1)
	key0 := externalHashKey("uri", "socks5://127.0.0.1:1080")
	if until, ok := state.cooldowns[key0]; !ok || !until.After(now) {
		t.Fatalf("failed node was not cooled down: %+v", state.cooldowns)
	}
	if status := s.proxyStatus(1); status.ActiveIndex != 1 || status.Total != 3 || status.Healthy != 2 {
		t.Fatalf("pool metadata after failover = %+v", status)
	}
	// The next cycle must not retry the cooled :1080 immediately.
	chosen = nil
	if err := run(false); err != nil {
		t.Fatal(err)
	}
	if len(chosen) != 1 || chosen[0] != "socks5://127.0.0.1:1082" {
		t.Fatalf("post-failover cycle chose %v", chosen)
	}
}

func TestProxyPoolCooldownAndExhaustedPool(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	candidates := []proxyPoolCandidate{
		{Key: "a", Label: "a", URI: "socks5://a"},
		{Key: "b", Label: "b", URI: "socks5://b"},
		{Key: "c", Label: "c", URI: "socks5://c"},
	}
	state := &poolState{}
	state.markFailure("a", now)
	if until := state.cooldowns["a"]; until.Sub(now) != proxyCooldownFirst {
		t.Fatalf("first cooldown = %v", until.Sub(now))
	}
	state.markFailure("a", now)
	if until := state.cooldowns["a"]; until.Sub(now) != proxyCooldownSecond {
		t.Fatalf("second cooldown = %v", until.Sub(now))
	}
	state.markFailure("a", now)
	if until := state.cooldowns["a"]; until.Sub(now) != proxyCooldownMax {
		t.Fatalf("third cooldown = %v", until.Sub(now))
	}
	// b expires soonest among all-cooling candidates.
	state.cooldowns["a"] = now.Add(time.Hour)
	state.cooldowns["b"] = now.Add(10 * time.Minute)
	state.cooldowns["c"] = now.Add(20 * time.Minute)
	idx, ok := state.choose(candidates, now)
	if !ok || idx != 1 {
		t.Fatalf("earliest cooldown choice = %d, %v", idx, ok)
	}
	// A successful node clears its cooldown and failure count.
	state.markSuccess("b")
	if _, ok := state.cooldowns["b"]; ok {
		t.Fatal("success did not clear cooldown")
	}
	// Once b is excluded, the next earliest is c.
	idx, ok = state.chooseExcluding(candidates, now, map[string]bool{"b": true})
	if !ok || idx != 2 {
		t.Fatalf("excluding choice = %d, %v", idx, ok)
	}
}

func TestMaskProxyURI(t *testing.T) {
	cases := []struct {
		raw   string
		want  string
		leaks []string
	}{
		{
			raw: "trojan://secret-password@hk01.example.com:443?sni=hk01.example.com", want: "trojan://***@hk01.example.com:443",
			leaks: []string{"secret-password", "sni="},
		},
		{
			raw: testVlessLink, want: "vless://***@a.example.com:443",
			leaks: []string{"11111111", "security="},
		},
		{
			raw: "https://subscription.example.com/sub?token=secret-token", want: "https://subscription.example.com/***",
			leaks: []string{"secret-token"},
		},
		{
			raw: "socks5://user:pass@proxy.example.com:1080", want: "socks5://***@proxy.example.com:1080",
			leaks: []string{"user", "pass"},
		},
	}
	for _, c := range cases {
		got := maskProxyURI(c.raw)
		if got != c.want {
			t.Errorf("maskProxyURI(%q) = %q, want %q", c.raw, got, c.want)
		}
		for _, leak := range c.leaks {
			if strings.Contains(got, leak) {
				t.Errorf("maskProxyURI(%q) leaked %q in %q", c.raw, leak, got)
			}
		}
	}
	input := &ExternalNodeInput{Protocol: "trojan", Host: "b.example.com", Port: 443}
	if label := maskProxyInput(input); strings.Contains(label, "secret") {
		t.Fatalf("input label leaked: %q", label)
	}
}

func TestProxySubscriptionBodyLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("a", proxySubscriptionMaxBody+1)))
	}))
	defer server.Close()
	s := &ExternalNodes{}
	_, err := s.fetchProxySubscription(context.Background(), server.URL+"/sub", true)
	if err == nil || !strings.Contains(err.Error(), "4 MiB") {
		t.Fatalf("oversized subscription err = %v", err)
	}
}

func TestProxySubscriptionAllowsClashUserAgent(t *testing.T) {
	seenUA := make(chan string, len(subUserAgents))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenUA <- r.UserAgent()
		// Emulate a provider that blocks Go's default client identity and only
		// serves Clash clients.
		if r.UserAgent() != subUserAgents[0] {
			http.Error(w, "blocked", http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(testVlessLink + "\n" + testTrojanLink + "\n"))
	}))
	defer server.Close()
	s := &ExternalNodes{}
	nodes, err := s.fetchProxySubscription(context.Background(), server.URL+"/sub?token=clash-secret", true)
	if err != nil || len(nodes) != 2 {
		t.Fatalf("clash subscription fetch = %d nodes, err=%v", len(nodes), err)
	}
	if ua := <-seenUA; ua != subUserAgents[0] {
		t.Fatalf("first request User-Agent = %q", ua)
	}
}

func TestProxySubscriptionRotatesUserAgents(t *testing.T) {
	seenUA := make(chan string, len(subUserAgents)+1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenUA <- r.UserAgent()
		_, _ = w.Write([]byte(testVlessLink + "\n" + testTrojanLink + "\n"))
	}))
	defer server.Close()
	s := &ExternalNodes{}
	for i := 0; i < len(subUserAgents)+1; i++ {
		if nodes, err := s.fetchProxySubscription(context.Background(), server.URL+"/sub", true); err != nil || len(nodes) != 2 {
			t.Fatalf("fetch %d = %d nodes, err=%v", i, len(nodes), err)
		}
	}
	for i := 0; i < len(subUserAgents)+1; i++ {
		want := subUserAgents[i%len(subUserAgents)]
		if got := <-seenUA; got != want {
			t.Fatalf("request %d User-Agent = %q, want %q", i, got, want)
		}
	}
}

func TestProxySubscriptionFallsBackToNextUserAgent(t *testing.T) {
	var requests atomic.Int32
	seenUA := make(chan string, len(subUserAgents))
	body := base64.StdEncoding.EncodeToString([]byte(testVlessLink + "\n" + testTrojanLink + "\n"))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		seenUA <- r.UserAgent()
		if r.UserAgent() == subUserAgents[0] {
			http.Error(w, "blocked", http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	s := &ExternalNodes{}
	nodes, err := s.fetchProxySubscription(context.Background(), server.URL+"/sub", true)
	if err != nil || len(nodes) != 2 {
		t.Fatalf("fallback subscription fetch = %d nodes, err=%v", len(nodes), err)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("fallback requested %d times, want 2", got)
	}
	if first := <-seenUA; first != subUserAgents[0] {
		t.Fatalf("first request User-Agent = %q", first)
	}
	if second := <-seenUA; second != subUserAgents[1] {
		t.Fatalf("fallback User-Agent = %q, want %q", second, subUserAgents[1])
	}
}

func TestProxySubscriptionFallsBackOnUnparseableBody(t *testing.T) {
	var requests atomic.Int32
	seenUA := make(chan string, len(subUserAgents))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		seenUA <- r.UserAgent()
		if r.UserAgent() == subUserAgents[0] {
			_, _ = w.Write([]byte("<html>not a subscription</html>"))
			return
		}
		_, _ = w.Write([]byte(testVlessLink + "\n" + testTrojanLink + "\n"))
	}))
	defer server.Close()
	s := &ExternalNodes{}
	nodes, err := s.fetchProxySubscription(context.Background(), server.URL+"/sub", true)
	if err != nil || len(nodes) != 2 {
		t.Fatalf("parse fallback = %d nodes, err=%v", len(nodes), err)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("parse fallback requested %d times, want 2", got)
	}
	if first := <-seenUA; first != subUserAgents[0] {
		t.Fatalf("first request User-Agent = %q", first)
	}
	if second := <-seenUA; second != subUserAgents[1] {
		t.Fatalf("parse fallback User-Agent = %q, want %q", second, subUserAgents[1])
	}
}

func TestProxySubscriptionForbiddenReportsStatusAndMasksToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "forbidden", http.StatusForbidden)
	}))
	defer server.Close()
	s := &ExternalNodes{}
	subURL := server.URL + "/sub?token=super-secret-token"
	_, fetchErr := s.fetchProxySubscription(context.Background(), subURL, true)
	if fetchErr == nil || !strings.Contains(fetchErr.Error(), "HTTP 403") {
		t.Fatalf("forbidden fetch err = %v", fetchErr)
	}
	if strings.Contains(fetchErr.Error(), "super-secret-token") || strings.Contains(fetchErr.Error(), "token=") {
		t.Fatalf("forbidden fetch err leaked token: %v", fetchErr)
	}

	s.invalidateProxySubscriptions(subURL)
	result, err := s.TestProxy(context.Background(), ExternalProxyTestInput{
		ProxyURL: subURL, AllowPrivate: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.OK || !strings.Contains(result.Error, "HTTP 403") {
		t.Fatalf("test proxy result = %+v", result)
	}
	if strings.Contains(result.Error, "super-secret-token") || strings.Contains(result.Error, "token=") {
		t.Fatalf("test proxy error leaked token: %q", result.Error)
	}
	if !strings.Contains(result.Error, "/***") {
		t.Fatalf("test proxy error did not mask the subscription URL: %q", result.Error)
	}
}

func TestProxySubscriptionErrorReasonMasksSecrets(t *testing.T) {
	raw := errors.New(`Get "https://sub.example.com/sub?token=abc123": dial tcp: lookup sub.example.com: no such host; password=hunter2 uuid=11111111-1111-4111-8111-111111111111`)
	reason := proxySubscriptionErrorReason(raw)
	if !strings.Contains(reason, "no such host") {
		t.Fatalf("reason = %q", reason)
	}
	for _, leak := range []string{"abc123", "hunter2", "11111111-1111-4111-8111-111111111111", "token=", "password="} {
		if strings.Contains(reason, leak) {
			t.Fatalf("reason leaked %q: %q", leak, reason)
		}
	}
}

func TestProxyPoolResultSerialization(t *testing.T) {
	result := ExternalProxyTestResult{
		OK: true, Total: 3, Healthy: 2, Failed: 1, DNSFailed: 0, TimedOut: 0,
		ActiveLabel: "trojan://***@hk01.example.com:443",
		Details:     []ExternalProxyTestDetail{{Label: "trojan://***@hk01.example.com:443", Source: "https://sub.example.com/***", OK: true}},
	}
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"total":3`, `"healthy":2`, `"failed":1`, `"dns_failed":0`, `"timed_out":0`,
		`"active_label"`, `"details"`,
	} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("result JSON missing %q: %s", want, raw)
		}
	}
}

type testHTTPProxy struct {
	listener net.Listener
}

func newTestHTTPProxy(t *testing.T, status int) *testHTTPProxy {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	proxy := &testHTTPProxy{listener: listener}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
				buf := make([]byte, 4096)
				_, _ = conn.Read(buf)
				reason := "Connection Established"
				if status != http.StatusOK {
					reason = "Forbidden"
				}
				_, _ = fmt.Fprintf(conn, "HTTP/1.1 %d %s\r\n\r\n", status, reason)
			}(conn)
		}
	}()
	t.Cleanup(func() { _ = listener.Close() })
	return proxy
}

func (p *testHTTPProxy) url(userinfo string) string {
	host := p.listener.Addr().String()
	if userinfo == "" {
		return "http://" + host
	}
	return "http://" + userinfo + "@" + host
}

func TestTestProxyPoolSummaryAndSecretMasking(t *testing.T) {
	alive := newTestHTTPProxy(t, http.StatusOK)
	blocked := newTestHTTPProxy(t, http.StatusForbidden)
	pool := alive.url("user:first-secret") + "\n" + blocked.url("user:second-secret")
	s := &ExternalNodes{now: time.Now}
	result, err := s.TestProxy(context.Background(), ExternalProxyTestInput{ProxyURL: pool, AllowPrivate: true})
	if err != nil {
		t.Fatal(err)
	}
	if !result.OK || result.Total != 2 || result.Healthy != 1 || result.Failed != 1 {
		t.Fatalf("result summary = %+v", result)
	}
	if len(result.Details) != 2 || !result.Details[0].OK || result.Details[1].OK {
		t.Fatalf("details = %+v", result.Details)
	}
	if result.ActiveLabel == "" || strings.Contains(result.ActiveLabel, "first-secret") {
		t.Fatalf("active label = %q", result.ActiveLabel)
	}
	if result.Details[1].Error == "" || strings.Contains(result.Details[1].Error, "second-secret") {
		t.Fatalf("failed detail = %+v", result.Details[1])
	}
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"first-secret", "second-secret"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("TestProxy response leaked %q: %s", secret, raw)
		}
	}
}

func TestTestProxyPoolAllFailed(t *testing.T) {
	blocked := newTestHTTPProxy(t, http.StatusForbidden)
	s := &ExternalNodes{now: time.Now}
	result, err := s.TestProxy(context.Background(), ExternalProxyTestInput{
		ProxyURL: blocked.url("user:hidden-password") + "\n" + blocked.url(""), AllowPrivate: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.OK || result.Total != 2 || result.Healthy != 0 || result.Failed != 2 {
		t.Fatalf("result = %+v", result)
	}
	if result.Error == "" || strings.Contains(result.Error, "hidden-password") {
		t.Fatalf("error = %q", result.Error)
	}
}

func TestParseProxyPoolLegacySingleLink(t *testing.T) {
	link := "socks5://user:pass@proxy.example.com:1080"
	pool, err := ParseProxyPool(link)
	if err != nil {
		t.Fatal(err)
	}
	if len(pool.Direct) != 1 || pool.Direct[0] != link || len(pool.Subscriptions) != 0 {
		t.Fatalf("pool = %+v", pool)
	}
}

func TestMaskProxyURIVmess(t *testing.T) {
	payload, err := json.Marshal(map[string]any{
		"v": "2", "ps": "vm", "add": "vm.example.com", "port": "443",
		"id": "33333333-3333-4333-8333-333333333333", "aid": "0", "scy": "auto",
		"net": "tcp", "type": "none", "host": "", "path": "", "tls": "tls", "sni": "vm.example.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	link := "vmess://" + base64.StdEncoding.EncodeToString(payload)
	got := maskProxyURI(link)
	if got != "vmess://***@vm.example.com:443" {
		t.Fatalf("vmess mask = %q", got)
	}
	if strings.Contains(got, "33333333") {
		t.Fatalf("vmess UUID leaked: %q", got)
	}
}

func TestTestProxyClearsSubscriptionCache(t *testing.T) {
	alive := newTestHTTPProxy(t, http.StatusOK)
	var fetches atomic.Int32
	sub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fetches.Add(1)
		body := base64.StdEncoding.EncodeToString([]byte(alive.url("") + "\n"))
		_, _ = w.Write([]byte(body))
	}))
	defer sub.Close()
	s := &ExternalNodes{now: time.Now}
	input := ExternalProxyTestInput{ProxyURL: sub.URL + "/sub?token=secret", AllowPrivate: true}
	for i := 0; i < 2; i++ {
		result, err := s.TestProxy(context.Background(), input)
		if err != nil {
			t.Fatal(err)
		}
		if !result.OK || result.Total != 1 || result.Healthy != 1 {
			t.Fatalf("result %d = %+v", i, result)
		}
		if len(result.Details) != 1 || strings.Contains(result.Details[0].Source, "secret") ||
			!strings.Contains(result.Details[0].Source, "***") {
			t.Fatalf("detail %d source was not masked: %+v", i, result.Details)
		}
	}
	if fetches.Load() != 2 {
		t.Fatalf("TestProxy did not clear the subscription cache: fetches=%d", fetches.Load())
	}
}

func TestNormalizeProxyAddressAcceptsLegacyAndPool(t *testing.T) {
	pool := "# pool\nsocks5://proxy.example.com:1080\n\n" + testVlessLink + "\n"
	got, err := normalizeProxyAddress(pool)
	if err != nil {
		t.Fatal(err)
	}
	want := "socks5://proxy.example.com:1080\n" + testVlessLink
	if got != want {
		t.Fatalf("normalizeProxyAddress(pool) = %q, want %q", got, want)
	}
}

func TestProxyPoolMissingCoreStillAllowsDirectProxy(t *testing.T) {
	oldCandidates := nodeProxyCoreCandidates
	nodeProxyCoreCandidates = func() []nodeProxyCore { return nil }
	t.Cleanup(func() { nodeProxyCoreCandidates = oldCandidates })
	s := &ExternalNodes{now: time.Now}
	n := &ExternalNode{ID: 2, ProxyURL: testVlessLink + "\nsocks5://127.0.0.1:1", AllowPrivate: true}
	used := []string{}
	err := s.withProxyPool(context.Background(), n, func(_ context.Context, endpoint externalProxyEndpoint) error {
		used = append(used, endpoint.URL)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(used) != 1 || used[0] != "socks5://127.0.0.1:1" {
		t.Fatalf("fallback used = %v", used)
	}
}
