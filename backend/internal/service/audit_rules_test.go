package service

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/store/db"
)

func TestAuditRulesOnlyBlockAndInputDefaultsToBlock(t *testing.T) {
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
	for _, action := range []RouteAction{RouteLog, RouteBlock, RouteBan} {
		explicit := AuditRuleInput{Name: "x", Action: action, Matches: []string{"domain:x"}, AllServers: true}
		if got := explicit.routeInput(); got.Action != action {
			t.Fatalf("routeInput action = %q, want %q", got.Action, action)
		}
	}
	if _, err := r.CreateAuditRule(context.Background(), AuditRuleInput{Name: "x", Action: RouteDirect, Matches: []string{"domain:x"}, AllServers: true}); err == nil {
		t.Fatal("audit rule accepted a non-audit action")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAuditRulesForV2IncludeLogBlockAndBan(t *testing.T) {
	st, mock := newTestStore(t)
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(`(?s)SELECT audit_rule\.id, audit_rule\.name.*FROM audit_rule ORDER BY audit_rule\.sort, audit_rule\.id`).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "created_at", "action", "matches", "all_servers", "dns", "outbound_id", "sort", "server_ids",
		}).
			AddRow(int64(1), "block it", now, "block", []byte(`["domain:bad.example","ip:203.0.113.9"]`), true, "", nil, int32(1), []byte(`[]`)).
			AddRow(int64(2), "direct", now, "direct", []byte(`["geosite:cn"]`), true, "", nil, int32(2), []byte(`[]`)).
			AddRow(int64(3), "other node", now, "block", []byte(`["domain:x.example"]`), false, "", nil, int32(3), []byte(`[99]`)).
			AddRow(int64(4), "log it", now, "log", []byte(`["domain:log.example"]`), true, "", nil, int32(4), []byte(`[]`)).
			AddRow(int64(5), "ban it", now, "ban", []byte(`["ip:198.51.100.7"]`), true, "", nil, int32(5), []byte(`[]`)))
	n := &Nodes{store: st, routes: &Routes{store: st}}
	rules, err := n.AuditRulesForV2(context.Background(), &db.Server{ID: 7})
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 3 || rules[0].ID != 1 || rules[0].Action != "block" ||
		len(rules[0].Match) != 2 || rules[0].Match[0] != "domain:bad.example" ||
		rules[1].ID != 4 || rules[1].Action != "log" || rules[2].ID != 5 || rules[2].Action != "ban" {
		t.Fatalf("v2 audit rules = %+v", rules)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestMergeAuditEventsCounts(t *testing.T) {
	events := auditEvents{
		{UserID: 2, AuditID: 7, Count: 2, Action: RouteBlock},
		{UserID: 1, AuditID: 3, Action: RouteLog},
		{UserID: 1, AuditID: 3, Count: 4, Action: RouteBan},
		{UserID: 1, AuditID: 3, Count: 1, Action: RouteBlock},
		{UserID: 3, AuditID: 1, Count: 2_000_000, Action: RouteBlock},
	}
	got := mergeAuditEvents(events)
	if len(got) != 3 {
		t.Fatalf("merged = %+v", got)
	}
	if got[0].UserID != 1 || got[0].AuditID != 3 || got[0].Count != 6 || got[0].Action != RouteBan {
		t.Fatalf("first = %+v", got[0])
	}
	if got[2].Count != 1_000_000 {
		t.Fatalf("cap = %+v", got[2])
	}
}

func TestAuditEventsAcceptFallsBackToRuleAction(t *testing.T) {
	users := map[int64]bool{1: true}
	rules := []nodeRule{{ID: 3, Rule: "domain:x", Action: RouteLog}, {ID: 4, Action: RouteBlock}}
	events := auditEvents{
		{UserID: 1, AuditID: 3},
		{UserID: 1, AuditID: 4, Action: RouteLog},
		{UserID: 1, AuditID: 99},
	}
	got := events.accept(users, rules)
	if len(got) != 2 || got[0].Action != RouteLog || got[1].Action != RouteLog {
		t.Fatalf("accepted events = %+v", got)
	}
	if auditActionRank(RouteBan) <= auditActionRank(RouteBlock) ||
		auditActionRank(RouteBlock) <= auditActionRank(RouteLog) {
		t.Fatal("audit action rank order is wrong")
	}
}

func TestAddAuditEventsStoresReportedAction(t *testing.T) {
	st, mock := newTestStore(t)
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(`(?s)-- name: ServiceGroupIDs :many\s+SELECT DISTINCT m\.group_id.*`).
		WithArgs(int64(7), int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"group_id"}).AddRow(int64(5)))
	mock.ExpectQuery(`(?s)SELECT id, plan_id IN .* FROM user FORCE INDEX \(PRIMARY\) WHERE id IN \(\?\)`).
		WithArgs(int64(5), int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "allowed"}).AddRow(int64(1), true))
	mock.ExpectQuery(`(?s)SELECT audit_rule\.id, audit_rule\.name.*FROM audit_rule ORDER BY audit_rule\.sort, audit_rule\.id`).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "created_at", "action", "matches", "all_servers", "dns", "outbound_id", "sort", "server_ids",
		}).AddRow(int64(3), "log it", now, "log", []byte(`["domain:bad.example"]`), true, "", nil, int32(1), []byte(`[]`)))
	mock.ExpectBegin()
	mock.ExpectQuery(`(?s)-- name: ShareServer :one\s+SELECT id FROM server WHERE id = \? FOR SHARE`).
		WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(7)))
	mock.ExpectExec(`(?s)INSERT INTO audit_log \(user_id, server_id, rule_id, date, count, action, last_at\).*t\.action.*audit_log\.action = 'ban'.*`).
		WithArgs(int64(7), sqlmock.AnyArg(), sqlmock.AnyArg(), int64(1), int64(3), int64(2), "ban", int64(5)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	n := &Nodes{store: st, routes: &Routes{store: st}}
	err := n.AddAuditEvents(context.Background(), &db.Server{ID: 7}, []AuditEvent{
		{UserID: 1, AuditID: 3, Count: 2, Action: RouteBan},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAuditRulesAllIncludesEveryAuditAction(t *testing.T) {
	st, mock := newTestStore(t)
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(`(?s)SELECT audit_rule\.id, audit_rule\.name.*FROM audit_rule ORDER BY audit_rule\.sort, audit_rule\.id`).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "created_at", "action", "matches", "all_servers", "dns", "outbound_id", "sort", "server_ids",
		}).
			AddRow(int64(1), "log", now, "log", []byte(`["domain:log.example"]`), true, "", nil, int32(1), []byte(`[]`)).
			AddRow(int64(2), "block", now, "block", []byte(`["domain:block.example"]`), true, "", nil, int32(2), []byte(`[]`)).
			AddRow(int64(3), "ban", now, "ban", []byte(`["domain:ban.example"]`), true, "", nil, int32(3), []byte(`[]`)).
			AddRow(int64(4), "direct", now, "direct", []byte(`["geosite:cn"]`), true, "", nil, int32(4), []byte(`[]`)))
	r := &Routes{store: st}
	rules, err := r.AuditRulesAll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 3 || rules[0].Action != RouteLog || rules[1].Action != RouteBlock || rules[2].Action != RouteBan {
		t.Fatalf("all audit rules = %+v", rules)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
