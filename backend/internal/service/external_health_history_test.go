package service

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestRecordDDNSIPHistorySkipsUnchangedAndWritesChange(t *testing.T) {
	st, mock := newTestStore(t)
	s := NewExternalNodes(st, &SettingsStore{})
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	s.recordDDNSIPHistory(context.Background(), 1, "A", "203.0.113.4", "203.0.113.4", 443, "manual", now)
	mock.ExpectExec(`INSERT INTO v2_external_ddns_ip_history`).
		WithArgs(int64(1), "A", "203.0.113.4", "203.0.113.5", int32(443), "auto_health", now).
		WillReturnResult(sqlmock.NewResult(1, 1))
	s.recordDDNSIPHistory(context.Background(), 1, "A", "203.0.113.4", "203.0.113.5", 443, "auto_health", now)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestDDNSIPHistoryReturnsNewestFirst(t *testing.T) {
	st, mock := newTestStore(t)
	s := NewExternalNodes(st, &SettingsStore{})
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	cols := []string{"id", "node_id", "record_type", "old_ip", "new_ip", "port", "trigger_source", "changed_at"}
	mock.ExpectQuery(`(?s)SELECT id, node_id, record_type, old_ip, new_ip, port, trigger_source, changed_at.*FROM v2_external_ddns_ip_history.*WHERE node_id = \?.*LIMIT \?`).
		WithArgs(int64(1), 50).
		WillReturnRows(sqlmock.NewRows(cols).
			AddRow(int64(2), int64(1), "AAAA", "2001:db8::1", "2001:db8::2", int32(443), "manual", now).
			AddRow(int64(1), int64(1), "A", "", "203.0.113.4", int32(443), "schedule", now.Add(-time.Hour)))
	items, err := s.DDNSIPHistory(context.Background(), 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].RecordType != "AAAA" || items[1].TriggerSource != "schedule" {
		t.Fatalf("history = %+v", items)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCleanupExternalDDNSHistory(t *testing.T) {
	st, mock := newTestStore(t)
	s := NewExternalNodes(st, &SettingsStore{})
	fixed := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return fixed }
	mock.ExpectExec(`DELETE FROM v2_external_ddns_check WHERE checked_at < \?`).
		WithArgs(fixed.Add(-externalDDNSCheckRetention)).
		WillReturnResult(sqlmock.NewResult(0, 3))
	mock.ExpectExec(`DELETE FROM v2_external_ddns_ip_history WHERE changed_at < \?`).
		WithArgs(fixed.Add(-externalDDNSHistoryRetention)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := s.CleanupExternalDDNSHistory(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
