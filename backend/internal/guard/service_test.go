package guard

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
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
