package service

import (
	"context"
	"database/sql/driver"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func healthItemRow(t *testing.T, id int64, name, state string, fail int64, next any) []driver.Value {
	t.Helper()
	row := externalNodeTestRow(t, id, name, nil, nil, true, true, name+".example.com")
	row[20] = "203.0.113.4"
	row[21] = "2001:db8::4"
	row[18] = "both"
	row[24] = true
	row[25] = "url"
	row[29] = state
	row[30] = state == "alert"
	row[31] = fail
	row[35] = next
	return row
}

func TestHealthItemsFiltersAndReturnsRetryState(t *testing.T) {
	st, mock := newTestStore(t)
	s := NewExternalNodes(st, &SettingsStore{})
	next := time.Date(2026, 12, 31, 12, 1, 0, 0, time.UTC)
	list := func() *sqlmock.Rows {
		return sqlmock.NewRows(externalNodeTestColumns).
			AddRow(healthItemRow(t, 1, "online", "online", 0, nil)...).
			AddRow(healthItemRow(t, 2, "retrying", "retrying", 2, next)...)
	}
	mock.ExpectQuery(`(?s)SELECT .* FROM v2_server_external ORDER BY sort, id`).WillReturnRows(list())
	items, err := s.HealthItems(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("items = %d", len(items))
	}
	if items[0].Status != "online" || items[1].Status != "retrying" || items[1].ConsecutiveFailures != 2 {
		t.Fatalf("items = %+v", items)
	}
	if items[1].NextRetryAt == nil || !items[1].NextRetryAt.Equal(next) {
		t.Fatalf("next retry = %v", items[1].NextRetryAt)
	}
	if items[1].IPPort != "203.0.113.4:443, [2001:db8::4]:443" {
		t.Fatalf("ip_port = %q", items[1].IPPort)
	}
	if items[1].ProbeType != "url" || items[1].IPMode != "both" {
		t.Fatalf("probe/ip mode = %+v", items[1])
	}
	mock.ExpectQuery(`(?s)SELECT .* FROM v2_server_external ORDER BY sort, id`).WillReturnRows(list())
	online, err := s.HealthItems(context.Background(), "online")
	if err != nil {
		t.Fatal(err)
	}
	if len(online) != 1 || online[0].NodeID != 1 {
		t.Fatalf("online filter = %+v", online)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
