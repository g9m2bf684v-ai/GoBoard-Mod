package guard

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"goboard/internal/node"
	"goboard/internal/store/db"
)

func TestMergeExternalClashCapsNodes(t *testing.T) {
	svc := newForTest(nil)
	rule := ExternalClashRule{
		Enabled: true, Name: "source", URL: "https://example.com/sub.yaml",
		TargetType: "all", FetchUA: "test", CacheMinutes: 30,
	}
	nodes := make([]db.Server, maxExternalClashNodes+100)
	for i := range nodes {
		nodes[i] = db.Server{ID: int64(i + 1), Name: fmt.Sprintf("n%d", i), Protocol: node.VMess, Host: "x.example.com", Port: 443}
	}
	svc.cache[cacheKey(rule.URL, rule.FetchUA)] = cacheEntry{
		nodes: nodes, expiry: svc.now().Add(time.Hour), stored: svc.now(),
	}
	cfg := DefaultSettings()
	cfg.ExternalClashEnabled = true
	cfg.ExternalClashRules = []ExternalClashRule{rule}
	base := []db.Server{{ID: 1, Name: "internal", Protocol: node.VMess}}
	out := svc.MergeExternalClash(context.Background(), cfg, &db.User{}, base, "Clash")
	if len(out) != 1+maxExternalClashNodes {
		t.Fatalf("merged %d nodes, want %d", len(out), 1+maxExternalClashNodes)
	}
	if out[0].Name != "internal" {
		t.Fatalf("internal node was replaced: %+v", out[0])
	}
	if len(base) != 1 {
		t.Fatal("merge mutated the input slice")
	}
}

func TestNormalizeExternalClashRegexLength(t *testing.T) {
	settings := DefaultSettings()
	settings.ExternalClashRules = []ExternalClashRule{{
		Name: "source", URL: "https://example.com/sub.yaml", FilterRegex: strings.Repeat("a", 513),
	}}
	if err := settings.Normalize(); err == nil {
		t.Fatal("overlong filter regex accepted")
	}
	settings.ExternalClashRules[0].FilterRegex = strings.Repeat("a", 512)
	if err := settings.Normalize(); err != nil {
		t.Fatalf("512-character regex rejected: %v", err)
	}
}
