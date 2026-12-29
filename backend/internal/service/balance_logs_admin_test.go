package service

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/httpx"
)

func TestAllBalanceLogsScansAndSummarizes(t *testing.T) {
	st, mock := newTestStore(t)
	mock.ExpectQuery(`(?s)SELECT COUNT\(\*\), COALESCE\(SUM\(CASE WHEN l\.amount > 0.*FROM balance_log l.*WHERE 1=1 AND l\.account = \? AND l\.kind = \? AND \(u\.email LIKE \? OR l\.ref LIKE \? OR l\.note LIKE \?\)`).
		WithArgs("balance", "order", "%needle%", "%needle%", "%needle%").
		WillReturnRows(sqlmock.NewRows([]string{"count", "income", "expense"}).AddRow(int64(1), int64(0), int64(-500)))
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(`(?s)SELECT l\.id, l\.user_id.*FROM balance_log l.*ORDER BY l\.id DESC LIMIT \? OFFSET \?`).
		WithArgs("balance", "order", "%needle%", "%needle%", "%needle%", int64(20), int64(0)).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "user_id", "email", "account", "kind", "amount", "balance_after", "ref", "note", "created_at", "operator_email",
		}).AddRow(int64(1), int64(7), "u@example.com", "balance", "order", int64(-500), int64(1500), "ORDER-1", "needle note", now, "admin@example.com"))
	a := &Accounts{store: st}
	items, total, summary, err := a.AllBalanceLogs(context.Background(),
		BalanceLogFilter{Account: "balance", Kind: "order", Keyword: "needle"}, httpx.Page{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(items) != 1 || items[0].OperatorEmail != "admin@example.com" || summary.Expense != -500 {
		t.Fatalf("balance logs = %+v total=%d summary=%+v", items, total, summary)
	}
	if _, _, _, err := a.AllBalanceLogs(context.Background(), BalanceLogFilter{Account: "nope"}, httpx.Page{Limit: 20}); err == nil {
		t.Fatal("invalid account must fail")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
