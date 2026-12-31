package service

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/store/db"
)

func TestSplitV2NodeMatches(t *testing.T) {
	domains, ips, ports := splitV2NodeMatches([]string{
		"example.com", "domain:foo.example", "full:exact.example", "regexp:^ads", "geosite:cn",
		"ip:192.0.2.0/24", "geoip:private", "port:80,443",
	})
	if len(domains) != 5 || domains[0] != "domain:example.com" {
		t.Fatalf("domains = %#v", domains)
	}
	if len(ips) != 2 || ips[1] != "geoip:private" {
		t.Fatalf("ips = %#v", ips)
	}
	if len(ports) != 1 || ports[0] != "80,443" {
		t.Fatalf("ports = %#v", ports)
	}
}

func TestV2NodeOutboundJSONRejectsUnsupportedTypes(t *testing.T) {
	if _, ok := v2nodeOutboundJSON(&Outbound{ID: 1, Type: OutboundHysteria2}); ok {
		t.Fatal("hysteria2 outbound must be skipped")
	}
	out := &Outbound{
		ID: 9, Type: OutboundVLess,
		Settings: OutboundSettings{
			Server: "proxy.example.com", Port: 443, UUID: "11111111-1111-1111-1111-111111111111",
			Flow: "xtls-rprx-vision", TLS: true, SNI: "proxy.example.com", Network: "ws", WSPath: "/ws",
		},
	}
	raw, ok := v2nodeOutboundJSON(out)
	if !ok {
		t.Fatal("vless outbound was skipped")
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["protocol"] != "vless" || decoded["tag"] != "outbound-9" {
		t.Fatalf("payload = %s", raw)
	}
	if !strings.Contains(raw, `"id":"11111111-1111-1111-1111-111111111111"`) || !strings.Contains(raw, `"path":"/ws"`) {
		t.Fatalf("payload missing credentials/transport: %s", raw)
	}
}

func TestV2NodeRoutesMapsRulesAndOutbounds(t *testing.T) {
	st, mock := newTestStore(t)
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	routeCols := []string{"id", "name", "created_at", "action", "matches", "all_servers", "dns", "outbound_id", "sort", "server_ids"}
	mock.ExpectQuery(regexp.QuoteMeta(`-- name: ListRouteRules :many`)).
		WillReturnRows(sqlmock.NewRows(routeCols).
			AddRow(int64(1), "block", now, "block", []byte(`["domain:bad.example","ip:192.0.2.0/24","port:25"]`), true, "", nil, int32(0), []byte(`[]`)).
			AddRow(int64(2), "dns", now, "dns", []byte(`["domain:example.com"]`), true, "1.1.1.1,8.8.8.8", nil, int32(1), []byte(`[]`)).
			AddRow(int64(3), "proxy", now, "proxy", []byte(`["domain:example.org"]`), true, "", int64(5), int32(2), []byte(`[]`)))
	outCols := []string{"id", "name", "type", "settings", "created_at", "rule_count"}
	mock.ExpectQuery(regexp.QuoteMeta(`-- name: ListOutbounds :many`)).
		WillReturnRows(sqlmock.NewRows(outCols).
			AddRow(int64(5), "vless-out", "vless", []byte(`{"server":"proxy.example.com","port":443,"uuid":"11111111-1111-1111-1111-111111111111"}`), now, int64(1)))
	routes, err := (&Routes{store: st}).v2nodeRoutes(context.Background(), &db.Server{ID: 1})
	if err != nil {
		t.Fatal(err)
	}
	actions := map[string]int{}
	for _, item := range routes {
		action := item.(v2nodeRoute).Action
		actions[action]++
	}
	if actions["block"] != 1 || actions["block_ip"] != 1 || actions["block_port"] != 1 ||
		actions["dns"] != 2 || actions["route"] != 1 || len(routes) != 6 {
		t.Fatalf("routes = %#v actions=%v", routes, actions)
	}
	for _, item := range routes {
		if item.(v2nodeRoute).Action == "route" {
			value := item.(v2nodeRoute).ActionValue
			if value == nil || !strings.Contains(*value, "proxy.example.com") {
				t.Fatalf("proxy action value = %v", value)
			}
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
