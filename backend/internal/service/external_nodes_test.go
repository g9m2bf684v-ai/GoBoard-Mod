package service

import (
	"context"
	"database/sql/driver"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/node"
	"goboard/internal/store/db"
)

func TestExternalNodeConfigNormalization(t *testing.T) {
	wgKey := base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901"))
	cases := []struct {
		name     string
		protocol node.Protocol
		config   node.Config
		client   node.Client
		check    func(node.Config, node.Client) bool
	}{
		{
			name: "tuic", protocol: node.TUIC, config: node.Config{Port: 443},
			client: node.Client{SNI: "tuic.example.com", FixedUUID: "uuid", FixedPassword: "pass"},
			check: func(c node.Config, client node.Client) bool {
				return c.TLSType == node.TLS && client.FixedUUID == "uuid" && client.FixedPassword == "pass"
			},
		},
		{
			name: "naive", protocol: node.Naive, config: node.Config{Port: 443},
			client: node.Client{SNI: "naive.example.com", FixedUsername: "user", FixedPassword: "pass"},
			check: func(c node.Config, client node.Client) bool {
				return c.TLSType == node.TLS && c.Transport == node.TransportTCP && client.FixedUsername == "user"
			},
		},
		{
			name: "hysteria1", protocol: node.Hysteria1, config: node.Config{Port: 443, Obfs: node.ObfsPlain},
			client: node.Client{SNI: "hy1.example.com", FixedPassword: "pass"},
			check: func(c node.Config, client node.Client) bool {
				return c.TLSType == node.TLS && client.FixedPassword == "pass"
			},
		},
		{
			name: "ssr", protocol: node.SSR,
			config: node.Config{Port: 8388, Cipher: "aes-128-gcm", SSRProtocol: "origin", SSRObfs: "plain"},
			client: node.Client{FixedPassword: "pass"},
			check: func(c node.Config, client node.Client) bool {
				return c.TLSType == node.TLSNone && client.FixedPassword == "pass"
			},
		},
		{
			name: "wireguard", protocol: node.WireGuard,
			config: node.Config{Port: 51820, WireGuardPeerPublicKey: wgKey, WireGuardAddress: []string{"10.0.0.2/32"}},
			check: func(c node.Config, _ node.Client) bool {
				return c.TLSType == node.TLSNone && c.WireGuardPrivateKey != "" && c.WireGuardMTU == 1420
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := normalizeExternalConfig(tc.protocol, "node.example.com", 443, tc.config, tc.client)
			if err != nil {
				t.Fatal(err)
			}
			if !tc.check(cfg.Config, cfg.Client.node()) {
				t.Fatalf("normalized = %+v client=%+v", cfg.Config, cfg.Client)
			}
			// Storage must not drop the fixed fields that node.Client json:"-" normally hides.
			raw, err := json.Marshal(cfg)
			if err != nil {
				t.Fatal(err)
			}
			var decoded externalNodeConfig
			if err := json.Unmarshal(raw, &decoded); err != nil {
				t.Fatal(err)
			}
			if decoded.Client.FixedUUID != cfg.Client.FixedUUID || decoded.Client.FixedPassword != cfg.Client.FixedPassword ||
				decoded.Client.FixedUsername != cfg.Client.FixedUsername {
				t.Fatalf("fixed credentials were lost: %s", raw)
			}
		})
	}
}

func TestExternalNodeInputRejectsSSRFAndInvalidDDNS(t *testing.T) {
	base := ExternalNodeInput{
		Name: "external", Protocol: node.Naive, Host: "node.example.com", Port: 443,
		Client: externalClient{Client: node.Client{SNI: "node.example.com"}, FixedUsername: "u", FixedPassword: "p"},
	}
	s := &ExternalNodes{}
	bad := base
	bad.DDNSEnabled = true
	bad.DDNSDomain, bad.DDNSSourceDomain = "node.example.com", "myip.example.com"
	bad.DDNSUpdateURL = "http://example.com/update"
	if _, err := s.normalizeInput(context.Background(), 0, &bad); err == nil {
		t.Fatal("plain HTTP DDNS URL must require allow_private")
	}
	bad.AllowPrivate = true
	bad.DDNSUpdateURL = "http://example.com/update"
	if _, err := s.normalizeInput(context.Background(), 0, &bad); err != nil {
		t.Fatalf("allow_private should permit the same URL: %v", err)
	}
	missingSource := base
	missingSource.DDNSEnabled = true
	missingSource.DDNSDomain = "node.example.com"
	if _, err := s.normalizeInput(context.Background(), 0, &missingSource); err == nil {
		t.Fatal("DDNS without source domain must fail")
	}
	noEndpoint := base
	noEndpoint.DDNSEnabled = true
	noEndpoint.DDNSDomain, noEndpoint.DDNSSourceDomain = "node.example.com", "myip.example.com"
	if _, err := s.normalizeInput(context.Background(), 0, &noEndpoint); err == nil {
		t.Fatal("DDNS without token+zone or update URL must fail")
	}
	shortHealth := base
	shortHealth.HealthInterval = 10
	if _, err := s.normalizeInput(context.Background(), 0, &shortHealth); err == nil {
		t.Fatal("health interval below 15s must fail")
	}
}

// useDirectURLProbe keeps older health-probe tests focused on the HTTP status
// handling. The real production path goes through a proxy core.
func useDirectURLProbe(t *testing.T) {
	t.Helper()
	old := externalURLProbe
	externalURLProbe = func(ctx context.Context, n *ExternalNode, _, target string, _ time.Duration) error {
		return probeExternalURLDirect(ctx, target, n.AllowPrivate)
	}
	t.Cleanup(func() { externalURLProbe = old })
}

func TestExternalNodeHealthProbeTCPAndHTTP(t *testing.T) {
	useDirectURLProbe(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	s := &ExternalNodes{}
	n := &ExternalNode{Protocol: node.Naive, Host: "127.0.0.1", Port: int32(listener.Addr().(*net.TCPAddr).Port), AllowPrivate: true, HealthMode: "tcp"}
	if err := s.probeExternalNode(context.Background(), n, time.Second); err != nil {
		t.Fatalf("tcp probe: %v", err)
	}
	_ = listener.Close()
	if err := s.probeExternalNode(context.Background(), n, 200*time.Millisecond); err == nil {
		t.Fatal("closed tcp listener must fail")
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	n.HealthMode, n.HealthURL = "http", server.URL+"/health"
	if err := s.probeExternalNode(context.Background(), n, time.Second); err != nil {
		t.Fatalf("http probe: %v", err)
	}
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	if err := s.probeExternalNode(context.Background(), n, time.Second); err == nil {
		t.Fatal("HTTP 500 must fail")
	}
}

func TestExternalGenericDDNSUpdate(t *testing.T) {
	var query string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.RawQuery
		_, _ = io.WriteString(w, "ok")
	}))
	defer server.Close()
	s := &ExternalNodes{}
	n := &ExternalNode{
		Protocol: node.Naive, AllowPrivate: true,
		DDNSDomain: "node.example.com", DDNSUpdateURL: server.URL + "/update?ip={ip}&domain={domain}&type={type}",
	}
	if err := s.updateGenericDDNS(context.Background(), n, "A", "203.0.113.9"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"ip=203.0.113.9", "domain=node.example.com", "type=A"} {
		if !strings.Contains(query, want) {
			t.Fatalf("DDNS query %q missing %q", query, want)
		}
	}
	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer failing.Close()
	n.DDNSUpdateURL = failing.URL
	if err := s.updateGenericDDNS(context.Background(), n, "A", "203.0.113.9"); err == nil {
		t.Fatal("HTTP 502 must fail")
	}
}

func TestExternalNodeServersForUser(t *testing.T) {
	st, mock := newTestStore(t)
	mock.ExpectQuery(`(?s)SELECT .* FROM v2_server_external ORDER BY sort, id`).
		WillReturnRows(sqlmock.NewRows(externalNodeTestColumns).
			AddRow(externalNodeTestRow(t, 1, "group-node", []int64{3}, nil, true, false, "group.example.com")...).
			AddRow(externalNodeTestRow(t, 2, "hidden-node", []int64{3}, nil, false, false, "hidden.example.com")...).
			AddRow(externalNodeTestRow(t, 3, "plan-node", nil, []int64{5}, true, false, "plan.example.com")...))
	mock.ExpectQuery(`SELECT group_id FROM plan WHERE id = \?`).
		WithArgs(int64(5)).
		WillReturnRows(sqlmock.NewRows([]string{"group_id"}).AddRow(int64(3)))
	s := NewExternalNodes(st, &SettingsStore{})
	planID := int64(5)
	nodes, err := s.ServersForUser(context.Background(), &db.User{ID: 1, PlanID: &planID})
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 2 || nodes[0].Name != "group-node" || nodes[1].Name != "plan-node" {
		t.Fatalf("external nodes = %+v", nodes)
	}
	if nodes[0].Host != "group.example.com" || nodes[0].ID != -1 {
		t.Fatalf("group node = %+v", nodes[0])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

var externalNodeTestColumns = []string{
	"id", "name", "group_ids", "plan_ids", "config", "visible", "node_group_id", "sort", "allow_private",
	"ddns_enabled", "ddns_domain", "ddns_source_domain", "ddns_update_url",
	"doh_conf_url", "proxy_dns_url", "proxy_url", "cf_api_token", "cf_zone_id",
	"ddns_record_type", "ddns_interval", "ddns_last_ip", "ddns_last_ipv6", "ddns_last_sync_at",
	"ddns_last_error", "health_enabled", "health_mode", "health_url", "health_interval", "health_timeout_ms",
	"health_state", "health_alert", "health_fail_count", "health_last_check_at", "health_last_latency_ms",
	"health_last_error", "health_next_retry_at", "created_at", "updated_at",
}

func externalNodeTestRow(t *testing.T, id int64, name string, groups, plans []int64, show, ddns bool, host string) []driver.Value {
	t.Helper()
	groupsJSON, _ := json.Marshal(groups)
	plansJSON, _ := json.Marshal(plans)
	cfg := externalNodeConfig{
		Protocol: node.Naive, Host: host, Port: 443,
		Config: node.Config{Port: 443, TLSType: node.TLS, Transport: node.TransportTCP},
		Client: externalClient{Client: node.Client{SNI: host}, FixedUsername: "u", FixedPassword: "p"},
	}
	configJSON, _ := json.Marshal(cfg)
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	return []driver.Value{
		id, name, groupsJSON, plansJSON, configJSON, show, nil, int64(0), false,
		ddns, "node.example.com", "myip.example.com", "https://dyn.example.com/update", "", "", "", "secret", "zone",
		"v4", int64(360), "", "", nil, "", true, "tcp", "", int64(60), int64(3000),
		"", false, int64(0), nil, int64(0), "", nil, now, now,
	}
}

func TestExternalNodeSaveCreateAndSimpleCRUD(t *testing.T) {
	st, mock := newTestStore(t)
	input := ExternalNodeInput{
		Name: "ext", Protocol: node.Naive, Host: "n.example.com", Port: 443, Show: true, HealthEnabled: true,
		Client: externalClient{Client: node.Client{SNI: "n.example.com"}, FixedUsername: "u", FixedPassword: "p"},
	}
	mock.ExpectQuery(`SELECT cf_api_token FROM v2_server_external WHERE id = \?`).
		WithArgs(int64(0)).
		WillReturnRows(sqlmock.NewRows([]string{"cf_api_token"}))
	mock.ExpectExec(`(?s)INSERT INTO v2_server_external`).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery(`(?s)SELECT .* FROM v2_server_external WHERE id = \?`).
		WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows(externalNodeTestColumns).
			AddRow(externalNodeTestRow(t, 1, "ext", nil, nil, true, false, "n.example.com")...))
	s := NewExternalNodes(st, &SettingsStore{})
	s.snapshotValid = true
	s.snapshot = []ExternalNode{{Name: "cached"}}
	created, err := s.Save(context.Background(), 0, input)
	if err != nil {
		t.Fatal(err)
	}
	if created.ID != 1 || created.Name != "ext" || created.Client.FixedUsername != "u" {
		t.Fatalf("created = %+v", created)
	}
	if s.snapshotValid {
		t.Fatal("Save did not invalidate the subscription snapshot")
	}
	s.snapshotValid = true
	mock.ExpectExec("UPDATE v2_server_external SET visible = \\? WHERE id = \\?").
		WithArgs(true, int64(1)).WillReturnResult(sqlmock.NewResult(0, 1))
	if err := s.SetShow(context.Background(), 1, true); err != nil {
		t.Fatal(err)
	}
	if s.snapshotValid {
		t.Fatal("SetShow did not invalidate the snapshot")
	}
	s.snapshotValid = true
	mock.ExpectExec(`DELETE FROM v2_server_external WHERE id = \?`).
		WithArgs(int64(1)).WillReturnResult(sqlmock.NewResult(0, 1))
	if err := s.Delete(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if s.snapshotValid {
		t.Fatal("Delete did not invalidate the snapshot")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSogaHysteriaVersionMapping(t *testing.T) {
	settings := &SettingsStore{}
	settings.current.Store(defaultSettings())
	n := &Nodes{settings: settings}
	server := &db.Server{Protocol: node.Hysteria1, Config: node.Config{Version: 1, Obfs: "xplus", ObfsPassword: "secret"}}
	payload, err := n.Config(server)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Config struct {
			Version    int    `json:"version"`
			Obfs       string `json:"obfs"`
			ObfsSecret string `json:"obfs_password"`
		} `json:"config"`
	}
	if err := json.Unmarshal(payload.Body, &out); err != nil {
		t.Fatal(err)
	}
	if out.Config.Version != 1 || out.Config.Obfs != "secret" || out.Config.ObfsSecret != "" {
		t.Fatalf("hysteria1 soga config = %+v", out.Config)
	}
	server = &db.Server{Protocol: node.Hysteria, Config: node.Config{Obfs: node.ObfsPlain}}
	payload, err = n.Config(server)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(payload.Body, &out); err != nil {
		t.Fatal(err)
	}
	if out.Config.Version != 2 {
		t.Fatalf("hysteria2 version = %d", out.Config.Version)
	}
}

func TestExternalNodeSaveUpdatePreservesMaskedToken(t *testing.T) {
	st, mock := newTestStore(t)
	input := ExternalNodeInput{
		Name: "ext2", Protocol: node.Naive, Host: "n2.example.com", Port: 443, Show: true, HealthEnabled: true,
		Client:     externalClient{Client: node.Client{SNI: "n2.example.com"}, FixedUsername: "u", FixedPassword: "p"},
		CFAPIToken: externalCFTokenMask,
	}
	mock.ExpectQuery(`SELECT cf_api_token FROM v2_server_external WHERE id = \?`).
		WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"cf_api_token"}).AddRow("secret"))
	mock.ExpectExec(`(?s)UPDATE v2_server_external SET`).
		WithArgs(externalNodeWriteArgs(25)...).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`(?s)SELECT .* FROM v2_server_external WHERE id = \?`).
		WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows(externalNodeTestColumns).
			AddRow(externalNodeTestRow(t, 7, "ext2", nil, nil, true, false, "n2.example.com")...))
	s := NewExternalNodes(st, &SettingsStore{})
	updated, err := s.Save(context.Background(), 7, input)
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != 7 || updated.Name != "ext2" || !updated.CFAPITokenSet || updated.CFAPIToken != externalCFTokenMask {
		t.Fatalf("updated = %+v", updated)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestExternalHTTPProtectionsBlockLoopbackWithoutTrust(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	s := &ExternalNodes{}
	n := &ExternalNode{Protocol: node.Naive, HealthMode: "http", HealthURL: server.URL, AllowPrivate: false}
	if err := s.probeExternalNode(context.Background(), n, time.Second); err == nil {
		t.Fatal("health probe reached loopback without allow_private")
	}
	n.DDNSUpdateURL = server.URL
	if err := s.updateGenericDDNS(context.Background(), n, "A", "203.0.113.9"); err == nil {
		t.Fatal("DDNS update reached loopback without allow_private")
	}
}

func TestExternalNodeNameLimitMatchesColumn(t *testing.T) {
	if _, err := normalizeExternalName(strings.Repeat("🇭🇰", 40)); err != nil {
		t.Fatalf("70-rune external name rejected: %v", err)
	}
	if _, err := normalizeExternalName(strings.Repeat("x", 255)); err != nil {
		t.Fatalf("255-rune external name rejected: %v", err)
	}
	if _, err := normalizeExternalName(strings.Repeat("x", 256)); err == nil {
		t.Fatal("256-rune external name accepted")
	}
}

func TestExternalNodeInputNormalizesProxyAndHealthFields(t *testing.T) {
	input := ExternalNodeInput{
		Name: "external", Protocol: node.Naive, Host: "node.example.com", Port: 443,
		Client:      externalClient{Client: node.Client{SNI: "node.example.com"}, FixedUsername: "u", FixedPassword: "p"},
		DohConfURL:  "https://example.com/dns.conf",
		ProxyDNSURL: "https://dns.example.com/dns-query",
		ProxyURL:    "socks5://proxy.example.com:1080",
		HealthMode:  "http",
	}
	if _, err := (&ExternalNodes{}).normalizeInput(context.Background(), 0, &input); err != nil {
		t.Fatal(err)
	}
	if input.HealthMode != "url" || input.DohConfURL != "https://example.com/dns.conf" ||
		input.ProxyDNSURL != "https://dns.example.com/dns-query" || input.ProxyURL != "socks5://proxy.example.com:1080" {
		t.Fatalf("normalized input = %+v", input)
	}
	bad := input
	bad.ProxyURL = "ftp://proxy.example.com:21"
	if _, err := (&ExternalNodes{}).normalizeInput(context.Background(), 0, &bad); err == nil {
		t.Fatal("unsupported proxy scheme must fail")
	}
	bad = input
	bad.DohConfURL = "http://example.com/dns.conf"
	if _, err := (&ExternalNodes{}).normalizeInput(context.Background(), 0, &bad); err == nil {
		t.Fatal("plain HTTP .conf URL must require allow_private")
	}
	pool := input
	pool.ProxyURL = "# comment\n socks5://proxy.example.com:1080 \n\nsocks5://proxy.example.com:1080\nhttps://sub.example.com/sub?token=abc"
	if _, err := (&ExternalNodes{}).normalizeInput(context.Background(), 0, &pool); err != nil {
		t.Fatal(err)
	}
	wantPool := "socks5://proxy.example.com:1080\nhttps://sub.example.com/sub?token=abc"
	if pool.ProxyURL != wantPool {
		t.Fatalf("multi-line pool = %q, want %q", pool.ProxyURL, wantPool)
	}
}

func TestExternalBatchUpdateSQL(t *testing.T) {
	st, mock := newTestStore(t)
	s := NewExternalNodes(st, &SettingsStore{})
	ctx := context.Background()
	s.snapshotValid = true
	mock.ExpectExec(`UPDATE v2_server_external SET visible = \? WHERE id IN \(\?,\?\)`).
		WithArgs(true, int64(1), int64(2)).WillReturnResult(sqlmock.NewResult(0, 2))
	if n, err := s.BatchSetShow(ctx, []int64{1, 2}, true); err != nil || n != 2 {
		t.Fatalf("BatchSetShow = %d, %v", n, err)
	}
	if s.snapshotValid {
		t.Fatal("BatchSetShow did not invalidate the snapshot")
	}
	mock.ExpectExec(`UPDATE v2_server_external SET proxy_url = \? WHERE id IN \(\?,\?\)`).
		WithArgs("socks5://proxy.example.com:1080", int64(1), int64(2)).
		WillReturnResult(sqlmock.NewResult(0, 2))
	if n, err := s.BatchSetProxyURL(ctx, []int64{1, 2}, "socks5://proxy.example.com:1080"); err != nil || n != 2 {
		t.Fatalf("BatchSetProxyURL = %d, %v", n, err)
	}
	mock.ExpectExec(`DELETE FROM v2_server_external WHERE id IN \(\?,\?\)`).
		WithArgs(int64(1), int64(2)).WillReturnResult(sqlmock.NewResult(0, 2))
	if n, err := s.BatchDelete(ctx, []int64{1, 2}); err != nil || n != 2 {
		t.Fatalf("BatchDelete = %d, %v", n, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestExternalURLProbeMissingCoreIsConfigError(t *testing.T) {
	oldProbe := externalURLProbe
	oldCandidates := nodeProxyCoreCandidates
	externalURLProbe = probeExternalURLThroughNode
	nodeProxyCoreCandidates = func() []nodeProxyCore { return nil }
	t.Cleanup(func() {
		externalURLProbe = oldProbe
		nodeProxyCoreCandidates = oldCandidates
	})
	n := &ExternalNode{
		Protocol: node.VLess, Host: "node.example.com", Port: 443, HealthMode: "url",
		HealthURL: "http://cp.cloudflare.com/generate_204", HealthTimeoutMS: 3000,
	}
	err := (&ExternalNodes{}).probeExternalNode(context.Background(), n, time.Second)
	if !isExternalProbeConfigError(err) || !strings.Contains(err.Error(), "缺少代理核心") {
		t.Fatalf("missing core error = %v", err)
	}
}

func TestExternalHealthConfigErrorDoesNotCountOrSync(t *testing.T) {
	st, mock := newTestStore(t)
	settings := &SettingsStore{}
	settings.current.Store(&Settings{External: ExternalSettings{TimeoutMillis: 3000}})
	s := NewExternalNodes(st, settings)
	fixed := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return fixed }
	old := externalURLProbe
	externalURLProbe = func(context.Context, *ExternalNode, string, string, time.Duration) error {
		return newExternalProbeConfigError(errors.New("缺少代理核心：未找到 mihomo 或 sing-box"))
	}
	t.Cleanup(func() { externalURLProbe = old })
	mock.ExpectExec(`UPDATE v2_server_external SET\s+health_state = \?, health_alert = \?, health_fail_count = \?, health_last_check_at = \?,\s+health_last_latency_ms = \?, health_last_error = \?, health_next_retry_at = \? WHERE id = \?`).
		WithArgs("config_error", false, int32(0), sqlmock.AnyArg(), int32(0), "缺少代理核心：未找到 mihomo 或 sing-box", nil, int64(1)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`(?s)INSERT INTO v2_external_ddns_check.*`).
		WithArgs(int64(1), sqlmock.AnyArg(), false, "config_error", int32(0), "缺少代理核心：未找到 mihomo 或 sing-box").
		WillReturnResult(sqlmock.NewResult(0, 1))
	n := &ExternalNode{
		ID: 1, DDNSEnabled: true, Protocol: node.VLess, Host: "node.example.com", Port: 443,
		HealthEnabled: true, HealthMode: "url", HealthURL: "http://cp.cloudflare.com/generate_204",
		HealthTimeoutMS: 3000,
	}
	if err := s.checkHealthLocked(context.Background(), n); err == nil {
		t.Fatal("config error must be returned")
	}
	if n.HealthState != "config_error" || n.HealthAlert || n.HealthFailCount != 0 || n.HealthLastLatencyMS != 0 {
		t.Fatalf("health state = %+v", n)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestExternalNodeDDNSAcceptsEmptyZoneWithToken(t *testing.T) {
	input := ExternalNodeInput{
		Name: "external", Protocol: node.Naive, Host: "node.example.com", Port: 443,
		Client:      externalClient{Client: node.Client{SNI: "node.example.com"}, FixedUsername: "u", FixedPassword: "p"},
		DDNSEnabled: true, DDNSDomain: "node.example.com", DDNSSourceDomain: "myip.example.com",
		CFAPIToken: "cf-secret", HealthEnabled: true,
	}
	if _, err := (&ExternalNodes{}).normalizeInput(context.Background(), 0, &input); err != nil {
		t.Fatalf("create with token and empty zone: %v", err)
	}
	if input.CFZoneID != "" {
		t.Fatalf("zone was unexpectedly required/filled: %q", input.CFZoneID)
	}
	edit := input
	edit.CFAPIToken = ""
	if _, err := (&ExternalNodes{}).normalizeInput(context.Background(), 7, &edit); err != nil {
		t.Fatalf("edit keeping token with empty zone: %v", err)
	}
}

type captureSQLArg struct {
	value driver.Value
}

func (c *captureSQLArg) Match(value driver.Value) bool {
	c.value = value
	return true
}

func TestExternalNodeSavePreservesCloudflareTokenWhenBlank(t *testing.T) {
	st, mock := newTestStore(t)
	mock.ExpectQuery(`SELECT cf_api_token FROM v2_server_external WHERE id = \?`).
		WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"cf_api_token"}).AddRow("existing-token"))
	args := make([]driver.Value, 25)
	for i := range args {
		args[i] = sqlmock.AnyArg()
	}
	tokenArg := &captureSQLArg{}
	args[15] = tokenArg
	mock.ExpectExec(`(?s)UPDATE v2_server_external SET`).
		WithArgs(args...).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`(?s)SELECT .* FROM v2_server_external WHERE id = \?`).
		WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows(externalNodeTestColumns).
			AddRow(externalNodeTestRow(t, 1, "ext", nil, nil, true, false, "n.example.com")...))
	input := ExternalNodeInput{
		Name: "ext", Protocol: node.Naive, Host: "n.example.com", Port: 443, Show: true, HealthEnabled: true,
		Client:     externalClient{Client: node.Client{SNI: "n.example.com"}, FixedUsername: "u", FixedPassword: "p"},
		CFAPIToken: "",
	}
	if _, err := NewExternalNodes(st, &SettingsStore{}).Save(context.Background(), 1, input); err != nil {
		t.Fatal(err)
	}
	if tokenArg.value != "existing-token" {
		t.Fatalf("saved token = %v, want existing-token", tokenArg.value)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestExternalNodeSaveAutoDiscoversZoneWithEmptyZoneID(t *testing.T) {
	st, mock := newTestStore(t)
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Header.Get("Authorization") != "Bearer new-token" {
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
	mock.ExpectQuery(`SELECT cf_api_token FROM v2_server_external WHERE id = \?`).
		WithArgs(int64(0)).
		WillReturnRows(sqlmock.NewRows([]string{"cf_api_token"}))
	insertArgs := make([]driver.Value, 24)
	for i := range insertArgs {
		insertArgs[i] = sqlmock.AnyArg()
	}
	zoneArg := &captureSQLArg{}
	insertArgs[16] = zoneArg
	mock.ExpectExec(`(?s)INSERT INTO v2_server_external`).
		WithArgs(insertArgs...).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery(`(?s)SELECT .* FROM v2_server_external WHERE id = \?`).
		WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows(externalNodeTestColumns).
			AddRow(externalNodeTestRow(t, 1, "external", nil, nil, true, true, "node.example.com")...))
	input := ExternalNodeInput{
		Name: "external", Protocol: node.Naive, Host: "node.example.com", Port: 443, Show: true,
		Client:      externalClient{Client: node.Client{SNI: "node.example.com"}, FixedUsername: "u", FixedPassword: "p"},
		DDNSEnabled: true, DDNSDomain: "node.example.com", DDNSSourceDomain: "myip.example.com",
		CFAPIToken: "new-token", HealthEnabled: true,
	}
	if _, err := NewExternalNodes(st, &SettingsStore{}).Save(context.Background(), 0, input); err != nil {
		t.Fatal(err)
	}
	if zoneArg.value != "zone-123" {
		t.Fatalf("inserted zone = %v, want zone-123", zoneArg.value)
	}
	if requests != 2 {
		t.Fatalf("zone lookup requests = %d, want 2", requests)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestExternalHealthURLAllowsCloudflareHTTP(t *testing.T) {
	input := ExternalNodeInput{
		Name: "external", Protocol: node.Naive, Host: "node.example.com", Port: 443,
		Client:        externalClient{Client: node.Client{SNI: "node.example.com"}, FixedUsername: "u", FixedPassword: "p"},
		HealthEnabled: true, HealthMode: "url", HealthURL: "http://cp.cloudflare.com/generate_204",
	}
	if _, err := (&ExternalNodes{}).normalizeInput(context.Background(), 0, &input); err != nil {
		t.Fatalf("HTTP generate_204 health URL: %v", err)
	}
}

func TestExternalNodeSnapshotCacheAndInvalidation(t *testing.T) {
	st, mock := newTestStore(t)
	empty := func() *sqlmock.Rows { return sqlmock.NewRows(externalNodeTestColumns) }
	mock.ExpectQuery(`(?s)SELECT .* FROM v2_server_external ORDER BY sort, id`).WillReturnRows(empty())
	s := NewExternalNodes(st, &SettingsStore{})
	for i := 0; i < 2; i++ {
		nodes, err := s.ServersForUser(context.Background(), &db.User{ID: 1})
		if err != nil {
			t.Fatal(err)
		}
		if len(nodes) != 0 {
			t.Fatalf("nodes = %+v", nodes)
		}
	}
	s.invalidateSnapshot()
	mock.ExpectQuery(`(?s)SELECT .* FROM v2_server_external ORDER BY sort, id`).WillReturnRows(empty())
	if _, err := s.ServersForUser(context.Background(), &db.User{ID: 1}); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestExternalNodeSaveClearsCloudflareToken(t *testing.T) {
	st, mock := newTestStore(t)
	mock.ExpectQuery(`SELECT cf_api_token FROM v2_server_external WHERE id = \?`).
		WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"cf_api_token"}).AddRow("existing-token"))
	args := make([]driver.Value, 25)
	for i := range args {
		args[i] = sqlmock.AnyArg()
	}
	tokenArg := &captureSQLArg{}
	args[15] = tokenArg
	mock.ExpectExec(`(?s)UPDATE v2_server_external SET`).
		WithArgs(args...).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`(?s)SELECT .* FROM v2_server_external WHERE id = \?`).
		WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows(externalNodeTestColumns).
			AddRow(externalNodeTestRow(t, 1, "ext", nil, nil, true, false, "n.example.com")...))
	input := ExternalNodeInput{
		Name: "ext", Protocol: node.Naive, Host: "n.example.com", Port: 443, Show: true, HealthEnabled: true,
		Client:     externalClient{Client: node.Client{SNI: "n.example.com"}, FixedUsername: "u", FixedPassword: "p"},
		CFAPIToken: "", CFAPITokenClear: true,
	}
	if _, err := NewExternalNodes(st, &SettingsStore{}).Save(context.Background(), 1, input); err != nil {
		t.Fatal(err)
	}
	if tokenArg.value != "" {
		t.Fatalf("saved token = %v, want empty", tokenArg.value)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestExternalHealthDueHonors15SecondFloor(t *testing.T) {
	last := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	n := &ExternalNode{HealthEnabled: true, HealthInterval: 30, HealthLastCheckAt: &last}
	if externalHealthDue(n, last.Add(29*time.Second), 30) {
		t.Fatal("health check under the configured interval was due")
	}
	if !externalHealthDue(n, last.Add(30*time.Second), 30) {
		t.Fatal("health check at the configured interval was not due")
	}
	fallback := &ExternalNode{HealthEnabled: true, HealthInterval: 0, HealthLastCheckAt: &last}
	if externalHealthDue(fallback, last.Add(14*time.Second), 15) {
		t.Fatal("health check under the 15-second floor was due")
	}
	if !externalHealthDue(fallback, last.Add(15*time.Second), 15) {
		t.Fatal("health check at the 15-second floor was not due")
	}
}

func TestExternalNodeSnapshotExpiresAfterTTL(t *testing.T) {
	st, mock := newTestStore(t)
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	s := NewExternalNodes(st, &SettingsStore{})
	s.now = func() time.Time { return now }
	empty := func() *sqlmock.Rows { return sqlmock.NewRows(externalNodeTestColumns) }
	mock.ExpectQuery(`(?s)SELECT .* FROM v2_server_external ORDER BY sort, id`).WillReturnRows(empty())
	if _, err := s.ServersForUser(context.Background(), &db.User{ID: 1}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(externalSnapshotTTL + time.Second)
	mock.ExpectQuery(`(?s)SELECT .* FROM v2_server_external ORDER BY sort, id`).WillReturnRows(empty())
	if _, err := s.ServersForUser(context.Background(), &db.User{ID: 1}); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
