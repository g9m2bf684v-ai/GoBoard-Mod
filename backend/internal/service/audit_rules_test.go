package service

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/store/db"
)

func TestAuditRulesOnlyBlockAndInputForcesBlock(t *testing.T) {
	st, mock := newTestStore(t)
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(`(?s)SELECT audit_rule\.id, audit_rule\.name.*FROM audit_rule ORDER BY audit_rule\.sort, audit_rule\.id`).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "created_at", "action", "matches", "all_servers", "dns", "outbound_id", "sort", "server_ids",
		}).
			AddRow(int64(1), "block it", now, "block", []byte(`["domain:example.com"]`), true, "", nil, int32(1), []byte(`[]`)).
			AddRow(int64(2), "direct", now, "direct", []byte(`["geosite:cn"]`), true, "", nil, int32(2), []byte(`[]`)))
	r := &Routes{store: st}
	rules, err := r.AuditRules(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 1 || rules[0].ID != 1 || rules[0].Action != RouteBlock {
		t.Fatalf("audit rules = %+v", rules)
	}
	in := AuditRuleInput{Name: "x", Matches: []string{"domain:x"}, AllServers: true}
	if got := in.routeInput(); got.Action != RouteBlock || got.DNS != "" || got.OutboundID != nil {
		t.Fatalf("routeInput = %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAuditRulesForV2AreBlockRulesOnly(t *testing.T) {
	st, mock := newTestStore(t)
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(`(?s)SELECT audit_rule\.id, audit_rule\.name.*FROM audit_rule ORDER BY audit_rule\.sort, audit_rule\.id`).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "created_at", "action", "matches", "all_servers", "dns", "outbound_id", "sort", "server_ids",
		}).
			AddRow(int64(1), "block it", now, "block", []byte(`["domain:bad.example","ip:203.0.113.9"]`), true, "", nil, int32(1), []byte(`[]`)).
			AddRow(int64(2), "direct", now, "direct", []byte(`["geosite:cn"]`), true, "", nil, int32(2), []byte(`[]`)).
			AddRow(int64(3), "other node", now, "block", []byte(`["domain:x.example"]`), false, "", nil, int32(3), []byte(`[99]`)))
	n := &Nodes{store: st, routes: &Routes{store: st}}
	rules, err := n.AuditRulesForV2(context.Background(), &db.Server{ID: 7})
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 1 || rules[0].ID != 1 || rules[0].Action != "block" ||
		len(rules[0].Match) != 2 || rules[0].Match[0] != "domain:bad.example" {
		t.Fatalf("v2 audit rules = %+v", rules)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestMergeAuditEventsCounts(t *testing.T) {
	events := auditEvents{
		{UserID: 2, AuditID: 7, Count: 2},
		{UserID: 1, AuditID: 3},
		{UserID: 1, AuditID: 3, Count: 4},
		{UserID: 3, AuditID: 1, Count: 2_000_000},
	}
	got := mergeAuditEvents(events)
	if len(got) != 3 {
		t.Fatalf("merged = %+v", got)
	}
	if got[0].UserID != 1 || got[0].AuditID != 3 || got[0].Count != 5 {
		t.Fatalf("first = %+v", got[0])
	}
	if got[2].Count != 1_000_000 {
		t.Fatalf("cap = %+v", got[2])
	}
}
