package guard

import (
	"context"
	"testing"
	"time"

	"goboard/internal/store/db"
)

func TestParseClashConvertsSupportedProxies(t *testing.T) {
	yaml := []byte(`proxies:
  - name: vmess-ws
    type: vmess
    server: v.example.com
    port: 443
    uuid: 11111111-1111-1111-1111-111111111111
    alterId: 0
    cipher: auto
    tls: true
    servername: v.example.com
    network: ws
    ws-opts:
      path: /ws
      headers:
        Host: cdn.example.com
  - name: vless-reality
    type: vless
    server: r.example.com
    port: 443
    uuid: 22222222-2222-2222-2222-222222222222
    tls: true
    servername: r.example.com
    flow: xtls-rprx-vision
    reality-opts:
      public-key: abcdefghijklmnopqrstuvwxyz0123456789
      short-id: 0123abcd
    client-fingerprint: chrome
  - name: trojan
    type: trojan
    server: t.example.com
    port: 443
    password: secret
    sni: t.example.com
    network: grpc
    grpc-opts:
      grpc-service-name: svc
  - name: ss
    type: ss
    server: s.example.com
    port: 8388
    cipher: aes-128-gcm
    password: sspass
  - name: hy2
    type: hysteria2
    server: h.example.com
    port: 443
    password: hypass
    sni: h.example.com
    obfs: salamander
    obfs-password: obfspass
    up: "100 Mbps"
    down: "200 Mbps"
  - name: any
    type: anytls
    server: a.example.com
    port: 443
    password: anypass
    sni: a.example.com
  - name: socks
    type: socks5
    server: p.example.com
    port: 1080
    username: u
    password: p
`)
	nodes, err := ParseClash(yaml)
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 7 {
		t.Fatalf("nodes = %d", len(nodes))
	}
	if nodes[0].Client.FixedUUID != "11111111-1111-1111-1111-111111111111" || nodes[0].Config.StreamType != "ws" || nodes[0].Client.Host != "cdn.example.com" {
		t.Fatalf("vmess = %+v", nodes[0])
	}
	if nodes[1].Client.RealityPublicKey != "abcdefghijklmnopqrstuvwxyz0123456789" || nodes[1].Config.Flow != "xtls-rprx-vision" {
		t.Fatalf("vless = %+v", nodes[1])
	}
	if nodes[2].Client.FixedPassword != "secret" || nodes[2].Config.ServiceName != "svc" {
		t.Fatalf("trojan = %+v", nodes[2])
	}
	if nodes[3].Protocol != "shadowsocks" || nodes[3].Client.FixedPassword != "sspass" {
		t.Fatalf("ss = %+v", nodes[3])
	}
	if nodes[4].Protocol != "hysteria" || nodes[4].Client.FixedPassword != "hypass" || nodes[4].Client.UpMbps != 100 {
		t.Fatalf("hy2 = %+v", nodes[4])
	}
}

func TestGuardMergeUsesFullCacheAndFiltersByUA(t *testing.T) {
	svc := newForTest(nil)
	now := time.Unix(1000, 0)
	svc.now = func() time.Time { return now }
	rule := ExternalClashRule{ID: 1, Enabled: true, URL: "https://clash.example/sub", Prefix: "Ext"}
	key := cacheKey(rule.URL, defaultFetchUA)
	svc.cache[key] = cacheEntry{
		nodes:  []db.Server{{Name: "node"}},
		expiry: now.Add(time.Hour), stored: now,
	}
	cfg := Settings{
		ExternalClashEnabled: true,
		ExternalClashRules:   []ExternalClashRule{rule},
		NodeWhitelistRules: []NodeWhitelistRule{
			{ID: 1, UA: "Stash", AllNodes: true},
		},
	}
	user := &db.User{ID: 7, Email: "u@example.com"}
	gotStash := svc.Merge(context.Background(), cfg, user, nil, "Stash/2.0")
	if len(gotStash) != 1 || gotStash[0].Name != "Ext node" {
		t.Fatalf("stash merge = %+v", gotStash)
	}
	gotClash := svc.Merge(context.Background(), cfg, user, nil, "ClashMeta/1.0")
	if len(gotClash) != 0 {
		t.Fatalf("clash merge = %+v", gotClash)
	}
	// The cached entry must still contain the full source node for the next UA.
	entry := svc.cache[key]
	if len(entry.nodes) != 1 || entry.nodes[0].Name != "node" {
		t.Fatalf("cache mutated = %+v", entry.nodes)
	}
}
