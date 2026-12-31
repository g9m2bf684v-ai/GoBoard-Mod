package service

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/store/db"
)

func commissionTestOrders(rate int32) *Orders {
	settings := &SettingsStore{}
	settings.current.Store(&Settings{Invite: InviteSettings{
		CommissionRate: rate, CommissionFirstOrderOnly: false,
	}})
	return &Orders{settings: settings}
}

func TestAddCommissionForCustomerPayment(t *testing.T) {
	st, mock := newTestStore(t)
	order := db.CreateOrderParams{
		TotalAmount: 1000, ApprovalSource: approvalSourceNull(string(ApprovalPayment)),
	}
	buyer := &db.User{InviterID: ptrInt64(7)}
	mock.ExpectQuery(`(?s)SELECT id, email, password_hash.*FROM user WHERE id = \?`).
		WithArgs(int64(7)).WillReturnRows(lockedCustomerRow(0, false))
	if err := commissionTestOrders(10).addCommission(context.Background(), st.Queries, buyer, &order); err != nil {
		t.Fatal(err)
	}
	if order.InviterID == nil || *order.InviterID != 42 {
		t.Fatalf("inviter = %v", order.InviterID)
	}
	if order.CommissionAmount != 100 || CommissionStatus(order.CommissionStatus.String) != CommissionPending {
		t.Fatalf("commission = %d %v", order.CommissionAmount, order.CommissionStatus)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAddCommissionForCustomerBalance(t *testing.T) {
	st, mock := newTestStore(t)
	order := db.CreateOrderParams{
		TotalAmount: 0, BalanceAmount: 1000, ApprovalSource: approvalSourceNull(string(ApprovalBalance)),
	}
	buyer := &db.User{InviterID: ptrInt64(7)}
	mock.ExpectQuery(`(?s)SELECT id, email, password_hash.*FROM user WHERE id = \?`).
		WithArgs(int64(7)).WillReturnRows(lockedCustomerRow(0, false))
	if err := commissionTestOrders(10).addCommission(context.Background(), st.Queries, buyer, &order); err != nil {
		t.Fatal(err)
	}
	if order.CommissionAmount != 100 {
		t.Fatalf("balance commission = %d", order.CommissionAmount)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAddCommissionSkipsManualAndFreeSources(t *testing.T) {
	for _, source := range []ApprovalSource{
		ApprovalAdminCreate, ApprovalAdminApprove, ApprovalStaffCreate, ApprovalFreeCoupon,
	} {
		t.Run(string(source), func(t *testing.T) {
			st, mock := newTestStore(t)
			order := db.CreateOrderParams{
				TotalAmount: 1000, BalanceAmount: 1000, ApprovalSource: approvalSourceNull(string(source)),
			}
			if err := commissionTestOrders(10).addCommission(context.Background(), st.Queries,
				&db.User{InviterID: ptrInt64(7)}, &order); err != nil {
				t.Fatal(err)
			}
			if order.InviterID != nil || order.CommissionAmount != 0 || order.CommissionStatus.Valid {
				t.Fatalf("commission = inviter:%v amount:%d status:%v", order.InviterID, order.CommissionAmount, order.CommissionStatus)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestProcessClearsCommissionForAdminApproval(t *testing.T) {
	st, mock := newTestStore(t)
	jobs := NewJobs(st)
	jobs.Handle(jobOpenOrder, func(context.Context, openOrderJob) error { return nil })
	o := &Orders{store: st, jobs: jobs}
	mock.ExpectExec(`(?s)UPDATE orders SET status = 'processing', paid_at = \?, payment_id = \?, handling_amount = \?, approval_source = \? WHERE id = \?`).
		WithArgs(sqlmock.AnyArg(), nil, int64(0), sql.NullString{String: string(ApprovalAdminApprove), Valid: true}, int64(5)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE orders SET commission_amount = 0, commission_paid = 0, commission_status = NULL WHERE id = \?`).
		WithArgs(int64(5)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`(?s)INSERT INTO job \(kind, dedupe_key, payload, priority, run_at\)`).
		WithArgs("order.open", sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	if err := o.process(context.Background(), st.Queries, 5, nil, 0, string(ApprovalAdminApprove)); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestProcessPaymentKeepsCommission(t *testing.T) {
	st, mock := newTestStore(t)
	jobs := NewJobs(st)
	jobs.Handle(jobOpenOrder, func(context.Context, openOrderJob) error { return nil })
	o := &Orders{store: st, jobs: jobs}
	mock.ExpectExec(`(?s)UPDATE orders SET status = 'processing', paid_at = \?, payment_id = \?, handling_amount = \?, approval_source = \? WHERE id = \?`).
		WithArgs(sqlmock.AnyArg(), nil, int64(0), sql.NullString{String: string(ApprovalPayment), Valid: true}, int64(6)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`(?s)INSERT INTO job \(kind, dedupe_key, payload, priority, run_at\)`).
		WithArgs("order.open", sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	if err := o.process(context.Background(), st.Queries, 6, nil, 0, string(ApprovalPayment)); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCommissionSourceAllowed(t *testing.T) {
	for _, source := range []ApprovalSource{"", ApprovalPayment, ApprovalBalance} {
		if !commissionSourceAllowed(source) {
			t.Fatalf("source %q should be eligible", source)
		}
	}
	for _, source := range []ApprovalSource{
		ApprovalAdminCreate, ApprovalAdminApprove, ApprovalStaffCreate, ApprovalFreeCoupon,
	} {
		if commissionSourceAllowed(source) {
			t.Fatalf("source %q must not be eligible", source)
		}
	}
}

func completedOrderRow(id int64) *sqlmock.Rows {
	now := time.Now().UTC().Truncate(time.Second)
	columns := make([]string, 31)
	for i := range columns {
		columns[i] = "c"
	}
	return sqlmock.NewRows(columns).AddRow(
		id, "ORD-1", nil, "buyer@example.com", int64(9), "Plan", nil, "new", "monthly", "completed",
		int64(1000), nil, int64(0), int64(0), int64(0), int64(0), int64(0), int64(1000), int64(0),
		int64(0), int64(0), nil, nil, "pending", int64(100), int64(0), now, now, now, now, nil,
	)
}

func TestPaySkipsCommissionForManualApprovalSource(t *testing.T) {
	st, mock := newTestStore(t)
	settings := &SettingsStore{}
	settings.current.Store(defaultSettings())
	c := &Commissions{store: st, settings: settings}
	mock.ExpectBegin()
	mock.ExpectQuery(`(?s)SELECT id, order_no, user_id.*FROM orders WHERE id = \?`).
		WithArgs(int64(5)).WillReturnRows(completedOrderRow(5))
	mock.ExpectQuery(`(?s)SELECT id, email, password_hash.*FROM user WHERE id IN \(NULL\) ORDER BY id FOR UPDATE`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectQuery(`(?s)SELECT id, order_no, user_id.*FROM orders WHERE id = \? FOR UPDATE`).
		WithArgs(int64(5)).WillReturnRows(completedOrderRow(5))
	mock.ExpectQuery(`SELECT approval_source FROM orders WHERE id = \?`).
		WithArgs(int64(5)).WillReturnRows(sqlmock.NewRows([]string{"approval_source"}).AddRow("admin_approve"))
	mock.ExpectExec(`UPDATE orders SET commission_amount = 0, commission_paid = 0, commission_status = NULL WHERE id = \?`).
		WithArgs(int64(5)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	if err := c.pay(context.Background(), 5, false); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
