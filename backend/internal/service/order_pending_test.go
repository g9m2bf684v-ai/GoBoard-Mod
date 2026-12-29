package service

import (
	"context"
	"database/sql"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/billing"
	"goboard/internal/store"
	storedb "goboard/internal/store/db"
)

func newTestStore(t *testing.T) (*store.Store, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return &store.Store{Queries: storedb.New(db), DB: db}, mock
}

func TestCancelPendingReleasesBalanceAndCoupon(t *testing.T) {
	st, mock := newTestStore(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`(?s)SELECT id, order_no, status, coupon_id, balance_amount\s+FROM orders WHERE user_id = \? AND status IN \('pending', 'processing'\) FOR UPDATE`).
		WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "order_no", "status", "coupon_id", "balance_amount"}).
			AddRow(int64(11), "OLD-PENDING", "pending", int64(3), int64(500)))
	mock.ExpectExec(regexp.QuoteMeta(`-- name: CancelOrder :exec
UPDATE orders SET status = 'cancelled', commission_status = IF(commission_status IS NULL, NULL, 'invalid') WHERE id = ?`)).
		WithArgs(int64(11)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`(?s)-- name: ChangeBalance :execrows.*UPDATE user.*SET balance = balance \+ \?.*`).
		WithArgs(int64(500), int64(0), int64(7), int64(500), int64(0)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`(?s)-- name: LogBalance :exec.*INSERT INTO balance_log.*`).
		WithArgs("balance", string(BalanceRefund), int64(500), "balance", "OLD-PENDING", sqlmock.AnyArg(), sqlmock.AnyArg(), int64(7)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(`-- name: ReturnCoupon :exec
UPDATE coupon SET used_count = used_count - 1 WHERE id = ? AND used_count > 0`)).
		WithArgs(int64(3)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	user := &storedb.User{ID: 7, Balance: 100}
	o := &Orders{store: st}
	err := st.TxReadCommitted(context.Background(), func(_ *sql.Tx, q *storedb.Queries) error {
		return o.cancelPending(context.Background(), q, user)
	})
	if err != nil {
		t.Fatal(err)
	}
	if user.Balance != 600 {
		t.Fatalf("balance = %d", user.Balance)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCancelPendingRejectsProcessing(t *testing.T) {
	st, mock := newTestStore(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`(?s)SELECT id, order_no, status, coupon_id, balance_amount\s+FROM orders WHERE user_id = \? AND status IN \('pending', 'processing'\) FOR UPDATE`).
		WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "order_no", "status", "coupon_id", "balance_amount"}).
			AddRow(int64(12), "OLD-PROCESSING", string(billing.OrderProcessing), nil, int64(0)))
	mock.ExpectRollback()
	user := &storedb.User{ID: 7}
	o := &Orders{store: st}
	err := st.TxReadCommitted(context.Background(), func(_ *sql.Tx, q *storedb.Queries) error {
		return o.cancelPending(context.Background(), q, user)
	})
	if err == nil {
		t.Fatal("expected conflict")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSaveStoresOriginAndInvokesNotifyInTransaction(t *testing.T) {
	st, mock := newTestStore(t)
	orderID := int64(77)
	mock.ExpectExec(`(?s)INSERT INTO orders .*`).WillReturnResult(sqlmock.NewResult(orderID, 1))
	longUA := strings.Repeat("u", 300)
	mock.ExpectExec(`UPDATE orders SET source = \?, raw_ua = \? WHERE id = \?`).
		WithArgs("web:example.com", strings.Repeat("u", 255), orderID).
		WillReturnResult(sqlmock.NewResult(0, 1))

	notified := make(chan CreatedOrder, 1)
	o := &Orders{store: st}
	o.OnCreated(func(_ context.Context, _ *storedb.Queries, created CreatedOrder) error {
		notified <- created
		return nil
	})
	user := &LockedUser{User: storedb.User{ID: 7, Email: "u@example.com"}}
	plan := &storedb.Plan{ID: 9, Name: "Pro"}
	quote := &Quote{
		Amounts: billing.Amounts{Price: 12345, Total: 12345},
		Type:    billing.OrderNew, period: billing.Monthly,
		user: user, plan: plan, source: "web:example.com", rawUA: longUA,
	}
	if _, err := o.save(context.Background(), storedb.New(st.DB), quote, "key"); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-notified:
		if got.RawUA != strings.Repeat("u", 255) || got.Source != "web:example.com" || got.PlanName != "Pro" {
			t.Fatalf("created = %+v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("notification callback not called")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
