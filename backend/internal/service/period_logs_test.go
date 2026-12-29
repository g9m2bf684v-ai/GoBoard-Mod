package service

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/billing"
	"goboard/internal/httpx"
)

func TestPeriodLogsFiltersAndScans(t *testing.T) {
	st, mock := newTestStore(t)
	mock.ExpectQuery(`(?s)SELECT COUNT\(\*\) FROM new_period_log l.*WHERE 1=1 AND l.type = \?`).
		WithArgs(1).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(1)))
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(`(?s)SELECT l\.id, l\.user_id.*FROM new_period_log l.*WHERE 1=1 AND l.type = \? ORDER BY l\.id DESC LIMIT \? OFFSET \?`).
		WithArgs(1, int64(20), int64(0)).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "user_id", "email", "type", "order_id", "order_no", "plan_id", "plan_name",
			"new_plan_id", "new_plan_name", "deduct_days", "old_expired_at", "new_expired_at",
			"u", "d", "transfer_enable", "created_at",
		}).AddRow(int64(5), int64(7), "u@example.com", int64(1), int64(9), "ORDER-9", int64(2), "Pro", int64(2), "Pro", int64(0), int64(100), int64(200), int64(10), int64(20), int64(1000), now))
	o := &Orders{store: st}
	items, total, err := o.PeriodLogs(context.Background(), PeriodLogFilter{Type: 1}, httpx.Page{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(items) != 1 || items[0].UserEmail != "u@example.com" || items[0].OrderNo != "ORDER-9" || items[0].NewExpiredAt != 200 {
		t.Fatalf("period logs = %+v total=%d", items, total)
	}
	if _, _, err := o.PeriodLogs(context.Background(), PeriodLogFilter{Type: 9}, httpx.Page{Limit: 20}); err == nil {
		t.Fatal("invalid type must fail")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPeriodLogTypeFor(t *testing.T) {
	if got := periodLogTypeFor(billing.OrderRenewal); got != 1 {
		t.Fatalf("renewal = %d", got)
	}
	if got := periodLogTypeFor(billing.OrderChange); got != 2 {
		t.Fatalf("change = %d", got)
	}
	if got := periodLogTypeFor(billing.OrderNew); got != 0 {
		t.Fatalf("new = %d", got)
	}
	if got := periodLogTypeFor(billing.OrderResetTraffic); got != 0 {
		t.Fatalf("reset = %d", got)
	}
}
