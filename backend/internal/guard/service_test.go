package guard

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestFetchRejectsPrivateHost(t *testing.T) {
	svc := New(nil)
	if _, _, err := svc.TestClash(context.Background(), ExternalClashRule{URL: "http://127.0.0.1:8080/sub"}); err == nil {
		t.Fatal("private address must be blocked")
	}
}

func TestFetchAndParseClashUsesInjectedClientForTest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`proxies:
  - name: test-node
    type: ss
    server: s.example.com
    port: 8388
    cipher: aes-128-gcm
    password: test-pass
`))
	}))
	defer srv.Close()
	svc := newForTest(nil)
	svc.resolve = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
	}
	// Test-only transport: the production path validates resolved addresses and uses
	// safeHTTPClient's dialer; here the fake URL is routed to the local test server.
	svc.client = &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", srv.Listener.Addr().String())
	}}}
	rule := ExternalClashRule{URL: "http://93.184.216.34:8080/sub"}
	nodes, err := svc.fetchClash(context.Background(), rule)
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 || nodes[0].Name != "test-node" || nodes[0].Client.FixedPassword != "test-pass" {
		t.Fatalf("nodes = %+v", nodes)
	}
	// Cached entry must still hold the unfiltered node.
	key := cacheKey(rule.URL, defaultFetchUA)
	if e, ok := svc.cache[key]; !ok || len(e.nodes) != 1 {
		t.Fatalf("cache = %+v", svc.cache)
	}
}

func TestFetchRejectsExternalClashOverFiveMegabytes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(make([]byte, maxFetchBytes+1))
	}))
	defer srv.Close()
	svc := newForTest(nil)
	svc.client = &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", srv.Listener.Addr().String())
	}}}
	if _, err := svc.fetchAndParse(context.Background(), "http://93.184.216.34:8080/sub", defaultFetchUA); err == nil {
		t.Fatal("oversized external Clash body was accepted")
	}
}

func TestFetchRechecksPrivateRedirectTarget(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.URL.Path == "/sub" {
			http.Redirect(w, r, "http://private.example/sub-final", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	svc := newService(nil, func(_ context.Context, host string) ([]netip.Addr, error) {
		if host == "private.example" {
			return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
		}
		return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
	})
	redirectCheck := svc.client.CheckRedirect
	svc.client = &http.Client{
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", srv.Listener.Addr().String())
		}},
		CheckRedirect: redirectCheck,
	}
	if _, err := svc.fetchAndParse(context.Background(), "http://redirect.example:8080/sub", defaultFetchUA); err == nil {
		t.Fatal("redirect to a private address was followed")
	}
	if hits != 1 {
		t.Fatalf("redirect target received %d requests, want 1", hits)
	}
}

func guardTestClient(srv *httptest.Server) *http.Client {
	return &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", srv.Listener.Addr().String())
	}}}
}

func TestFetchClashCoalescesConcurrentFetches(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		time.Sleep(100 * time.Millisecond)
		_, _ = w.Write([]byte("proxies:\n  - name: n1\n    type: ss\n    server: s.example.com\n    port: 8388\n    cipher: aes-128-gcm\n    password: p\n"))
	}))
	defer srv.Close()
	svc := newForTest(nil)
	svc.client = guardTestClient(srv)
	rule := ExternalClashRule{URL: "http://93.184.216.34:8080/sub"}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.fetchClash(context.Background(), rule)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("upstream hits = %d, want 1", got)
	}
}

func TestFetchClashFailureBackoff(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		http.Error(w, "down", http.StatusBadGateway)
	}))
	defer srv.Close()
	svc := newForTest(nil)
	svc.client = guardTestClient(srv)
	rule := ExternalClashRule{URL: "http://93.184.216.34:8080/sub"}
	if _, err := svc.fetchClash(context.Background(), rule); err == nil {
		t.Fatal("first fetch should fail")
	}
	if _, err := svc.fetchClash(context.Background(), rule); err == nil {
		t.Fatal("backoff fetch should fail without upstream")
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("upstream hits = %d, want 1", got)
	}
}

func TestFetchClashServesStaleCacheDuringBackoff(t *testing.T) {
	var fail atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if fail.Load() {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte("proxies:\n  - name: n1\n    type: ss\n    server: s.example.com\n    port: 8388\n    cipher: aes-128-gcm\n    password: p\n"))
	}))
	defer srv.Close()
	svc := newForTest(nil)
	svc.client = guardTestClient(srv)
	rule := ExternalClashRule{URL: "http://93.184.216.34:8080/sub"}
	if nodes, err := svc.fetchClash(context.Background(), rule); err != nil || len(nodes) != 1 {
		t.Fatalf("initial fetch = %d, %v", len(nodes), err)
	}
	key := cacheKey(rule.URL, defaultFetchUA)
	svc.mu.Lock()
	entry := svc.cache[key]
	entry.expiry = time.Now().Add(-time.Minute)
	svc.cache[key] = entry
	svc.mu.Unlock()
	fail.Store(true)
	if nodes, err := svc.fetchClash(context.Background(), rule); err != nil || len(nodes) != 1 {
		t.Fatalf("stale fallback = %d, %v", len(nodes), err)
	}
	if nodes, err := svc.fetchClash(context.Background(), rule); err != nil || len(nodes) != 1 {
		t.Fatalf("backoff stale fallback = %d, %v", len(nodes), err)
	}
	if !svc.fetchBackoffActive(key, time.Now()) {
		t.Fatal("failure backoff was not recorded")
	}
}

func TestFetchFailureBackoffGrowsToTwoMinutes(t *testing.T) {
	svc := newForTest(nil)
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	want := []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 2 * time.Minute}
	for i, expected := range want {
		svc.recordFetchFailure("rule", now)
		if got := svc.failures["rule"].until.Sub(now); got != expected {
			t.Fatalf("attempt %d backoff = %s, want %s", i+1, got, expected)
		}
	}
}
