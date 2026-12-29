package guard

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"goboard/internal/node"
	"goboard/internal/publicnet"
	"goboard/internal/store/db"
)

func TestNormalizeDoHURL(t *testing.T) {
	if got, err := normalizeDoHURL(" https://dns.example.com/resolve "); err != nil || got != "https://dns.example.com/resolve" {
		t.Fatalf("valid DoH = %q, %v", got, err)
	}
	for _, raw := range []string{"http://dns.example.com/resolve", "https://user:pass@dns.example.com/resolve", "https://dns.example.com/resolve#frag", "https://dns.example.com/a b"} {
		if _, err := normalizeDoHURL(raw); err == nil {
			t.Errorf("invalid DoH %q accepted", raw)
		}
	}
}

func TestDoHJSONCacheAndApply(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("Accept") != "application/dns-json" {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if r.URL.Query().Get("name") != "node.example.com" || r.URL.Query().Get("type") != "A" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Status": 0,
			"Answer": []map[string]any{{"type": 1, "data": "203.0.113.9"}},
		})
	}))
	defer server.Close()
	svc := newForTest(nil)
	svc.client = server.Client()
	svc.warmDoH(server.URL, "node.example.com")
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, ok := svc.dohCached(server.URL, "node.example.com"); ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("DoH cache was not warmed")
		}
		time.Sleep(10 * time.Millisecond)
	}
	rewritten := db.Server{
		Host: "node.example.com", Protocol: node.VMess,
		Config: node.Config{StreamType: node.StreamWS, TLSType: node.TLS},
		Client: node.Client{SNI: "node.example.com"},
	}
	svc.applyDoH(&rewritten, server.URL)
	if rewritten.Host != "203.0.113.9" || rewritten.Client.SNI != "node.example.com" || rewritten.Client.Host != "node.example.com" {
		t.Fatalf("DoH rewrite = %+v", rewritten)
	}
	if ip, ok := svc.dohCached(server.URL, "node.example.com"); !ok || ip != "203.0.113.9" {
		t.Fatalf("cached IP = %q, %v", ip, ok)
	}
}

func TestDoHWireFallback(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/dns-message" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var query dnsmessage.Message
		if err := query.Unpack(body); err != nil || len(query.Questions) != 1 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var response dnsmessage.Message
		response.Header.ID = query.Header.ID
		response.Header.Response = true
		response.Header.RecursionDesired = true
		response.Header.RecursionAvailable = true
		response.Questions = query.Questions
		response.Answers = []dnsmessage.Resource{{
			Header: dnsmessage.ResourceHeader{
				Name: query.Questions[0].Name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET, TTL: 60,
			},
			Body: &dnsmessage.AResource{A: [4]byte{203, 0, 113, 10}},
		}}
		packed, err := response.Pack()
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/dns-message")
		_, _ = w.Write(packed)
	}))
	defer server.Close()
	svc := newForTest(nil)
	svc.client = server.Client()
	ip, ok := svc.lookupDoH(context.Background(), server.URL, "node.example.com")
	if !ok || ip != "203.0.113.10" {
		t.Fatalf("wire DoH = %q, %v", ip, ok)
	}
}

func TestSourceUAKeywordsFailClosed(t *testing.T) {
	keywords, restricted := sourceUAKeywords(ExternalClashRule{UARuleIDs: []int64{99}}, nil)
	if !restricted || len(keywords) != 0 {
		t.Fatalf("missing referenced UA rule must fail closed: %v, %v", keywords, restricted)
	}
	keywords, restricted = sourceUAKeywords(ExternalClashRule{UAWhitelist: []string{"Clash"}}, nil)
	if !restricted || len(keywords) != 1 || keywords[0] != "Clash" {
		t.Fatalf("direct UA keywords = %v, %v", keywords, restricted)
	}
	if _, restricted := sourceUAKeywords(ExternalClashRule{}, nil); restricted {
		t.Fatal("empty UA config must not restrict the source")
	}
}

func TestNormalizeExternalClashDoHAndDomainRewrite(t *testing.T) {
	settings := DefaultSettings()
	settings.ExternalClashRules = []ExternalClashRule{{Name: "source", URL: "https://sub.example.com", ProxyDNSServer: "http://dns.example.com"}}
	if err := settings.Normalize(); err == nil || !strings.Contains(err.Error(), "DoH") {
		t.Fatalf("invalid DoH error = %v", err)
	}
	settings.ExternalClashRules[0].ProxyDNSServer = "https://dns.example.com/resolve"
	settings.DomainRewriteRules = []DomainRewriteRule{{UA: "Clash", Domain: "node.example.com", IP: "bad target"}}
	if err := settings.Normalize(); err == nil {
		t.Fatal("invalid domain rewrite target accepted")
	}
	settings.DomainRewriteRules = []DomainRewriteRule{{UA: "Clash", Domain: "node.example.com", IP: "203.0.113.9"}}
	if err := settings.Normalize(); err != nil {
		t.Fatal(err)
	}
}

func TestDoHPrivateEndpointIsBlocked(t *testing.T) {
	svc := newForTest(nil)
	svc.client = &http.Client{Timeout: 2 * time.Second, Transport: publicnet.NewTransport()}
	if _, ok := svc.lookupDoH(context.Background(), "https://127.0.0.1/dns-query", "node.example.com"); ok {
		t.Fatal("DoH resolver accepted a loopback endpoint")
	}
}
