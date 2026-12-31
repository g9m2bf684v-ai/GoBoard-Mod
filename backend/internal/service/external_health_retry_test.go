package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/node"
)

func healthTestService(t *testing.T) (*ExternalNodes, sqlmock.Sqlmock) {
	t.Helper()
	st, mock := newTestStore(t)
	settings := &SettingsStore{}
	settings.current.Store(&Settings{External: ExternalSettings{
		Enabled: true, ScanIntervalSeconds: 15, HealthIntervalSeconds: 15, TimeoutMillis: 3000, MaxConcurrency: 4,
	}})
	s := NewExternalNodes(st, settings)
	fixed := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return fixed }
	return s, mock
}

func TestExternalHealthDualStackPartialSuccess(t *testing.T) {
	s, mock := healthTestService(t)
	old := externalURLProbe
	externalURLProbe = func(_ context.Context, _ *ExternalNode, host, _ string, _ time.Duration) error {
		switch host {
		case "203.0.113.4":
			return errors.New("IPv4 unreachable")
		case "2001:db8::4":
			return nil
		default:
			return errors.New("unexpected host " + host)
		}
	}
	t.Cleanup(func() { externalURLProbe = old })

	mock.ExpectExec(`UPDATE v2_server_external SET\s+health_state = \?, health_alert = \?, health_fail_count = \?, health_last_check_at = \?,\s+health_last_latency_ms = \?, health_last_error = \?, health_next_retry_at = \? WHERE id = \?`).
		WithArgs("online", false, int32(0), sqlmock.AnyArg(), sqlmock.AnyArg(), "", nil, int64(1)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`(?s)INSERT INTO v2_external_ddns_check.*`).
		WithArgs(int64(1), sqlmock.AnyArg(), true, "online", sqlmock.AnyArg(), "").
		WillReturnResult(sqlmock.NewResult(0, 1))
	n := &ExternalNode{
		ID: 1, DDNSEnabled: true, DDNSRecordType: "both",
		DDNSLastIP: "203.0.113.4", DDNSLastIPv6: "2001:db8::4",
		Protocol: node.VLess, Port: 443, HealthEnabled: true, HealthMode: "url", HealthTimeoutMS: 3000,
	}
	if err := s.checkHealthLocked(context.Background(), n); err != nil {
		t.Fatalf("dual-stack probe = %v", err)
	}
	if n.HealthState != "online" || n.HealthAlert || n.HealthFailCount != 0 || n.HealthNextRetryAt != nil {
		t.Fatalf("health state = %+v", n)
	}
	if n.HealthLastLatencyMS < 1 {
		t.Fatalf("latency = %d", n.HealthLastLatencyMS)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestExternalHealthFirstFailureRetriesWithoutDDNSSync(t *testing.T) {
	s, mock := healthTestService(t)
	old := externalURLProbe
	externalURLProbe = func(context.Context, *ExternalNode, string, string, time.Duration) error {
		return errors.New("probe down")
	}
	t.Cleanup(func() { externalURLProbe = old })

	mock.ExpectExec(`UPDATE v2_server_external SET\s+health_state = \?, health_alert = \?, health_fail_count = \?, health_last_check_at = \?,\s+health_last_latency_ms = \?, health_last_error = \?, health_next_retry_at = \? WHERE id = \?`).
		WithArgs("retrying", false, int32(1), sqlmock.AnyArg(), sqlmock.AnyArg(), "probe down", sqlmock.AnyArg(), int64(1)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`(?s)INSERT INTO v2_external_ddns_check.*`).
		WithArgs(int64(1), sqlmock.AnyArg(), false, "retrying", sqlmock.AnyArg(), "probe down").
		WillReturnResult(sqlmock.NewResult(0, 1))
	n := &ExternalNode{
		ID: 1, DDNSEnabled: true, DDNSRecordType: "v4", DDNSLastIP: "203.0.113.4",
		DDNSDomain: "node.example.com", DDNSSourceDomain: "source.example.com",
		Protocol: node.VLess, Port: 443, HealthEnabled: true, HealthMode: "url", HealthTimeoutMS: 3000,
	}
	if err := s.checkHealthLocked(context.Background(), n); err == nil {
		t.Fatal("failed probe must be returned")
	}
	if n.HealthState != "retrying" || n.HealthAlert || n.HealthFailCount != 1 || n.HealthNextRetryAt == nil {
		t.Fatalf("health state = %+v", n)
	}
	if got, want := *n.HealthNextRetryAt, s.now().Add(15*time.Second); !got.Equal(want) {
		t.Fatalf("next retry = %v, want %v", got, want)
	}
	if n.DDNSLastSyncAt != nil {
		t.Fatal("first failure must not trigger a DDNS sync")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestExternalHealthSecondFailureTriggersDDNSSync(t *testing.T) {
	s, mock := healthTestService(t)
	old := externalURLProbe
	externalURLProbe = func(context.Context, *ExternalNode, string, string, time.Duration) error {
		return errors.New("probe down")
	}
	t.Cleanup(func() { externalURLProbe = old })

	mock.ExpectExec(`UPDATE v2_server_external SET\s+health_state = \?, health_alert = \?, health_fail_count = \?, health_last_check_at = \?,\s+health_last_latency_ms = \?, health_last_error = \?, health_next_retry_at = \? WHERE id = \?`).
		WithArgs("retrying", false, int32(2), sqlmock.AnyArg(), sqlmock.AnyArg(), "probe down", sqlmock.AnyArg(), int64(1)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`(?s)INSERT INTO v2_external_ddns_check.*`).
		WithArgs(int64(1), sqlmock.AnyArg(), false, "retrying", sqlmock.AnyArg(), "probe down").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE v2_server_external SET\s+cf_zone_id = \?, ddns_last_ip = \?, ddns_last_ipv6 = \?, ddns_last_sync_at = \?, ddns_last_error = \? WHERE id = \?`).
		WithArgs("", "203.0.113.4", "", sqlmock.AnyArg(), "DDNS 域名或来源域名未填写", int64(1)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	n := &ExternalNode{
		ID: 1, DDNSEnabled: true, DDNSRecordType: "v4", DDNSLastIP: "203.0.113.4",
		Protocol: node.VLess, Port: 443, HealthEnabled: true, HealthMode: "url", HealthTimeoutMS: 3000,
		HealthFailCount: 1,
	}
	if err := s.checkHealthLocked(context.Background(), n); err == nil {
		t.Fatal("failed probe must be returned")
	}
	if n.HealthFailCount != 2 || n.DDNSLastSyncAt == nil {
		t.Fatalf("health state = %+v, sync = %v", n, n.DDNSLastSyncAt)
	}
	if !strings.Contains(n.DDNSLastError, "DDNS 域名") {
		t.Fatalf("DDNS last error = %q", n.DDNSLastError)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestExternalHealthStatusMapping(t *testing.T) {
	cases := []struct {
		node *ExternalNode
		want string
	}{
		{&ExternalNode{HealthEnabled: true, HealthState: "online"}, "online"},
		{&ExternalNode{HealthEnabled: true, HealthState: "retrying"}, "retrying"},
		{&ExternalNode{HealthEnabled: true, HealthState: "alert", HealthAlert: true}, "offline"},
		{&ExternalNode{HealthEnabled: true, HealthState: "config_error"}, "error"},
		{&ExternalNode{HealthEnabled: false, DDNSEnabled: true}, "error"},
	}
	for _, tc := range cases {
		if got := externalHealthStatus(tc.node); got != tc.want {
			t.Fatalf("status = %q, want %q for %+v", got, tc.want, tc.node)
		}
	}
	both := externalHealthAddresses(&ExternalNode{
		Host: "node.example.com", Port: 443, DDNSRecordType: "both",
		DDNSLastIP: "203.0.113.4", DDNSLastIPv6: "2001:db8::4",
	})
	if len(both) != 2 || both[0] != "203.0.113.4:443" || both[1] != "[2001:db8::4]:443" {
		t.Fatalf("addresses = %#v", both)
	}
}
