package service

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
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
