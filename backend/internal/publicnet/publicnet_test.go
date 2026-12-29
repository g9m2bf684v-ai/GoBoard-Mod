package publicnet

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestAllowedPolicy(t *testing.T) {
	allowed := []string{
		"93.184.216.34", "2606:2800:220:1:248:1893:25c8:1946",
	}
	for _, raw := range allowed {
		if !Allowed(netip.MustParseAddr(raw)) {
			t.Errorf("public address %s was blocked", raw)
		}
	}
	blocked := []string{
		"127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.1", "169.254.169.254",
		"0.0.0.0", "100.64.0.1", "224.0.0.1", "255.255.255.255",
		"::1", "fc00::1", "fe80::1", "ff02::1", "64:ff9b::7f00:1",
		"::ffff:127.0.0.1", "::ffff:10.0.0.1",
	}
	for _, raw := range blocked {
		if Allowed(netip.MustParseAddr(raw)) {
			t.Errorf("private/reserved address %s was allowed", raw)
		}
	}
}

func TestTransportRejectsLoopbackAfterResolution(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	client := &http.Client{Timeout: 2 * time.Second, Transport: NewTransport()}
	req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Do(req); err == nil {
		t.Fatal("publicnet transport connected to loopback")
	}
}
