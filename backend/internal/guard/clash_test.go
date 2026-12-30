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
  - name: tuic
    type: tuic
    server: tu.example.com
    port: 443
    uuid: 33333333-3333-3333-3333-333333333333
    password: tuicpass
    sni: tu.example.com
    congestion-controller: bbr
    udp-relay-mode: quic
    reduce-rtt: true
    disable-sni: true
  - name: naive
    type: naive
    server: n.example.com
    port: 443
    username: nuser
    password: npass
    sni: n.example.com
    quic: true
    quic-congestion-control: bbr
  - name: hy1
    type: hysteria
    server: h1.example.com
    port: 443
    auth-str: h1pass
    sni: h1.example.com
    obfs: xplus
    up: "10 Mbps"
    down: "20 Mbps"
  - name: ssr
    type: ssr
    server: s2.example.com
    port: 8388
    cipher: aes-128-gcm
    password: ssrpass
    protocol: origin
    obfs: plain
  - name: wg
    type: wireguard
    server: wg.example.com
    port: 51820
    private-key: MDEyMzQ1Njc4OTAxMjM0NTY3ODkwMTIzNDU2Nzg5MDE=
    public-key: MDEyMzQ1Njc4OTAxMjM0NTY3ODkwMTIzNDU2Nzg5MDE=
    ip: 10.0.0.2/32
    mtu: 1420
`)
	nodes, err := ParseClash(yaml)
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 12 {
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
	if nodes[3].Protocol != "shadowsocks" || nodes[3].Client.FixedPassword != "sspass" ||
		nodes[3].Config.StreamType != "" || nodes[3].Config.TLSType != "" {
		t.Fatalf("ss = %+v", nodes[3])
	}
	if nodes[5].Config.StreamType != "" || nodes[6].Config.StreamType != "" {
		t.Fatalf("non-stream protocols kept stream: anytls=%+v socks=%+v", nodes[5], nodes[6])
	}
	if nodes[4].Protocol != "hysteria" || nodes[4].Client.FixedPassword != "hypass" || nodes[4].Client.UpMbps != 100 {
		t.Fatalf("hy2 = %+v", nodes[4])
	}
	if nodes[7].Protocol != "tuic" || nodes[7].Client.FixedUUID != "33333333-3333-3333-3333-333333333333" ||
		nodes[7].Client.FixedPassword != "tuicpass" || nodes[7].Config.CongestionControl != "bbr" ||
		nodes[7].Config.UDPRelayMode != "quic" || !nodes[7].Config.ZeroRTTHandshake || !nodes[7].Config.DisableSNI {
		t.Fatalf("tuic = %+v", nodes[7])
	}
	if nodes[8].Protocol != "naive" || nodes[8].Client.FixedUsername != "nuser" ||
		nodes[8].Client.FixedPassword != "npass" || nodes[8].Config.Transport != "UDP" ||
		nodes[8].Config.CongestionControl != "bbr" {
		t.Fatalf("naive = %+v", nodes[8])
	}
	if nodes[9].Protocol != "hysteria1" || nodes[9].Client.FixedPassword != "h1pass" ||
		nodes[9].Config.Obfs != "xplus" || nodes[9].Config.ObfsPassword != "xplus" ||
		nodes[9].Config.UpMbps != 10 || nodes[9].Config.DownMbps != 20 {
		t.Fatalf("hy1 = %+v", nodes[9])
	}
	if nodes[10].Protocol != "ssr" || nodes[10].Client.FixedPassword != "ssrpass" ||
		nodes[10].Config.SSRProtocol != "origin" || nodes[10].Config.SSRObfs != "plain" {
		t.Fatalf("ssr = %+v", nodes[10])
	}
	if nodes[11].Protocol != "wireguard" || nodes[11].Config.WireGuardPeerPublicKey == "" ||
		nodes[11].Config.WireGuardMTU != 1420 || len(nodes[11].Config.WireGuardAddress) != 1 {
		t.Fatalf("wg = %+v", nodes[11])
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

func TestParseClashFlowStyleEmojiReality(t *testing.T) {
	const content = `proxies:
  - { name: '🇭🇰 HongKong 01', type: vless, server: xxx.sbs, port: 16601, uuid: 22718e80-9af1-4041-bba2-b441b5e6adba, udp: true, flow: xtls-rprx-vision, tls: true, skip-cert-verify: false, client-fingerprint: chrome, servername: cdn-dynmedia-1.microsoft.com, reality-opts: { public-key: CZ6z3kTBbzB2-u1DyAQNXqLgXxgJPflECa395fsnyzE, short-id: 0123abcd } }
`
	nodes, err := ParseClash([]byte(content))
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 {
		t.Fatalf("nodes = %d", len(nodes))
	}
	n := nodes[0]
	if n.Name != "🇭🇰 HongKong 01" || n.Protocol != node.VLess || n.Host != "xxx.sbs" || n.Port != 16601 {
		t.Fatalf("node identity = %+v", n)
	}
	if n.Client.FixedUUID != "22718e80-9af1-4041-bba2-b441b5e6adba" || n.Config.Flow != node.FlowVision ||
		n.Config.TLSType != node.TLSReality || n.Client.RealityPublicKey != "CZ6z3kTBbzB2-u1DyAQNXqLgXxgJPflECa395fsnyzE" ||
		n.Client.RealityShortID != "0123abcd" || n.Client.SNI != "cdn-dynmedia-1.microsoft.com" {
		t.Fatalf("node = %+v", n)
	}
	if len(n.Config.ServerNames) != 1 || n.Config.ServerNames[0] != "cdn-dynmedia-1.microsoft.com" {
		t.Fatalf("server names = %v", n.Config.ServerNames)
	}
}

func TestParseClashALPNString(t *testing.T) {
	nodes, err := ParseClash([]byte(`proxies:
  - { name: alpn, type: vless, server: a.example.com, port: 443, uuid: 11111111-1111-1111-1111-111111111111, tls: true, servername: a.example.com, alpn: "h2,http/1.1" }
`))
	if err != nil {
		t.Fatal(err)
	}
	if got := nodes[0].Client.ALPN; len(got) != 2 || got[0] != "h2" || got[1] != "http/1.1" {
		t.Fatalf("ALPN = %v", got)
	}
}

func TestParseClashRejectsAliasBomb(t *testing.T) {
	var b strings.Builder
	b.WriteString("proxies: []\n")
	b.WriteString("a0: &a0 [1,1,1,1,1,1,1,1,1,1]\n")
	for i := 1; i <= 8; i++ {
		fmt.Fprintf(&b, "a%d: &a%d [", i, i)
		for j := 0; j < 10; j++ {
			fmt.Fprintf(&b, "*a%d,", i-1)
		}
		b.WriteString("]\n")
	}
	start := time.Now()
	if _, err := ParseClash([]byte(b.String())); err == nil {
		t.Fatal("YAML alias bomb was accepted")
	} else if !strings.Contains(err.Error(), "展开别名后的内容过多") && !strings.Contains(err.Error(), "嵌套层级过多") {
		t.Fatalf("unexpected error: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("alias bomb check took %s", elapsed)
	}
}
