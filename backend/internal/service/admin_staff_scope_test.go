package service

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/httpx"
)

func TestStaffClientListAdminScopeDropsInviterFilter(t *testing.T) {
	st, mock := newTestStore(t)
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM user u WHERE u\.is_admin = FALSE AND u\.is_staff = FALSE`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(0)))
	mock.ExpectQuery(`(?s)SELECT u\.id, u\.pubid.*FROM user u LEFT JOIN plan p ON p\.id = u\.plan_id\s+WHERE u\.is_admin = FALSE AND u\.is_staff = FALSE ORDER BY u\.id DESC LIMIT \? OFFSET \?`).
		WithArgs(int32(20), int32(0)).WillReturnRows(sqlmock.NewRows([]string{"id"}))
	items, total, err := (&Accounts{store: st}).StaffClientList(context.Background(), 0, StaffClientFilter{}, httpx.Page{Limit: 20})
	if err != nil || total != 0 || len(items) != 0 {
		t.Fatalf("items=%d total=%d err=%v", len(items), total, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestStaffOrdersAdminScopeDropsInviterFilter(t *testing.T) {
	st, mock := newTestStore(t)
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM orders o JOIN user u ON u\.id = o\.user_id WHERE u\.is_admin = FALSE AND u\.is_staff = FALSE`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(0)))
	mock.ExpectQuery(`(?s)SELECT o\.id, o\.order_no, u\.pubid.*WHERE u\.is_admin = FALSE AND u\.is_staff = FALSE ORDER BY o\.id DESC LIMIT \? OFFSET \?`).
		WithArgs(int32(20), int32(0)).WillReturnRows(sqlmock.NewRows([]string{"id"}))
	items, total, err := (&Orders{store: st}).StaffOrders(context.Background(), 0, StaffOrderFilter{}, httpx.Page{Limit: 20})
	if err != nil || total != 0 || len(items) != 0 {
		t.Fatalf("items=%d total=%d err=%v", len(items), total, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestStaffTicketsAdminScopeDropsInviterFilter(t *testing.T) {
	st, mock := newTestStore(t)
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM ticket t JOIN user u ON u\.id = t\.user_id WHERE u\.is_admin = FALSE AND u\.is_staff = FALSE`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(0)))
	mock.ExpectQuery(`(?s)SELECT t\.id, u\.pubid, u\.email.*WHERE u\.is_admin = FALSE AND u\.is_staff = FALSE ORDER BY`).
		WithArgs(int32(20), int32(0)).WillReturnRows(sqlmock.NewRows([]string{"id"}))
	items, total, err := (&Tickets{store: st}).StaffTickets(context.Background(), 0, "", "", httpx.Page{Limit: 20})
	if err != nil || total != 0 || len(items) != 0 {
		t.Fatalf("items=%d total=%d err=%v", len(items), total, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestStaffUserQuotaAdminUnlimited(t *testing.T) {
	a, mock := newStaffAccountsTest(t)
	quota, err := a.StaffUserQuota(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if !quota.Unlimited || quota.DailyLimit != 0 || quota.RemainingToday != 0 {
		t.Fatalf("quota = %+v", quota)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestStaffOrderApprovalSourceAdmin(t *testing.T) {
	if got := staffOrderApprovalSource(0); got != ApprovalAdminCreate {
		t.Fatalf("admin source = %q", got)
	}
	if got := staffOrderApprovalSource(7); got != ApprovalStaffCreate {
		t.Fatalf("staff source = %q", got)
	}
}
