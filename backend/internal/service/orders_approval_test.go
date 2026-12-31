package service

import (
	"context"
	"database/sql"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/billing"
	"goboard/internal/store/db"
	storedb "goboard/internal/store/db"
)

func TestApproveAdminOrderMarksSourceAndCreatesManualPayment(t *testing.T) {
	st, mock := newTestStore(t)
	jobs := NewJobs(st)
	jobs.Handle(jobOpenOrder, func(context.Context, openOrderJob) error { return nil })
	o := &Orders{store: st, jobs: jobs}
	order := db.Order{ID: 77, Status: billing.OrderPending, TotalAmount: 1234}
	mock.ExpectExec(`(?s)INSERT INTO payment_transaction`).
		WithArgs(int64(77), nil, sqlmock.AnyArg(), "manual", int64(1234), int64(0), "order").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`(?s)UPDATE orders SET status = 'processing', paid_at = \?, payment_id = \?, handling_amount = \?, approval_source = \? WHERE id = \?`).
		WithArgs(sqlmock.AnyArg(), nil, int64(0), sql.NullString{String: "admin_create", Valid: true}, int64(77)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE orders SET commission_amount = 0, commission_paid = 0, commission_status = NULL WHERE id = \?`).
		WithArgs(int64(77)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`(?s)INSERT INTO job \(kind, dedupe_key, payload, priority, run_at\)`).
		WithArgs("order.open", sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	if err := o.approveAdminOrder(context.Background(), storedb.New(st.DB), &order); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestApproveAdminOrderIsIdempotentOnceProcessing(t *testing.T) {
	st, mock := newTestStore(t)
	o := &Orders{store: st}
	order := db.Order{ID: 77, Status: billing.OrderProcessing, TotalAmount: 1234}
	if err := o.approveAdminOrder(context.Background(), storedb.New(st.DB), &order); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestApproveStaffOrderMarksStaffCreateSource(t *testing.T) {
	st, mock := newTestStore(t)
	jobs := NewJobs(st)
	jobs.Handle(jobOpenOrder, func(context.Context, openOrderJob) error { return nil })
	o := &Orders{store: st, jobs: jobs}
	order := db.Order{ID: 88, Status: billing.OrderPending, TotalAmount: 4321}
	mock.ExpectExec(`(?s)INSERT INTO payment_transaction`).
		WithArgs(int64(88), nil, sqlmock.AnyArg(), "manual", int64(4321), int64(0), "order").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`(?s)UPDATE orders SET status = 'processing', paid_at = \?, payment_id = \?, handling_amount = \?, approval_source = \? WHERE id = \?`).
		WithArgs(sqlmock.AnyArg(), nil, int64(0), sql.NullString{String: string(ApprovalStaffCreate), Valid: true}, int64(88)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE orders SET commission_amount = 0, commission_paid = 0, commission_status = NULL WHERE id = \?`).
		WithArgs(int64(88)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`(?s)INSERT INTO job \(kind, dedupe_key, payload, priority, run_at\)`).
		WithArgs("order.open", sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	order.ID = 88
	if err := o.approveAssignedOrder(context.Background(), storedb.New(st.DB), &order, ApprovalStaffCreate); err != nil {
		t.Fatal(err)
	}
	if !ApprovalStaffCreate.valid() {
		t.Fatal("staff_create must be a valid approval source")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
