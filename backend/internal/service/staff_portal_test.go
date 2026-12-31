package service

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/httpx"
)

func TestStaffClientDetailRejectsOtherStaffAndAdmin(t *testing.T) {
	for _, tc := range []struct {
		name string
	}{
		{name: "other staff"},
		{name: "admin"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, mock := newTestStore(t)
			a := &Accounts{store: st}
			mock.ExpectQuery(`SELECT id FROM user WHERE pubid = \?`).WithArgs(int64(9001)).
				WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(42)))
			mock.ExpectQuery(`(?s)SELECT u\.id, u\.pubid, u\.email.*WHERE u\.id = \? AND u\.inviter_id = \? AND u\.is_admin = FALSE AND u\.is_staff = FALSE`).
				WithArgs(int64(42), int64(7)).WillReturnRows(sqlmock.NewRows([]string{"id"}))
			if _, err := a.StaffClientDetail(context.Background(), 7, 9001); err != httpx.ErrNotFound {
				t.Fatalf("error = %v, want not found", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func expectDeniedStaffWrite(mock sqlmock.Sqlmock, staffID, sessionID, targetID, inviterID int64, isAdmin, isStaff bool) {
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT id FROM session WHERE id = \? AND user_id = \? FOR SHARE`).
		WithArgs(sessionID, staffID).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(sessionID))
	mock.ExpectQuery(`SELECT inviter_id, is_admin, is_staff FROM user WHERE id = \? FOR UPDATE`).
		WithArgs(targetID).WillReturnRows(sqlmock.NewRows([]string{"inviter_id", "is_admin", "is_staff"}).
		AddRow(inviterID, isAdmin, isStaff))
	mock.ExpectRollback()
}

func TestStaffClientWritesRejectForeignClient(t *testing.T) {
	operator := Actor{UserID: 7, SessionID: 100}
	for _, tc := range []struct {
		name string
		run  func(*Accounts) error
	}{
		{name: "notes", run: func(a *Accounts) error {
			return a.StaffClientSetNotes(context.Background(), operator, 7, 42, "x")
		}},
		{name: "ban", run: func(a *Accounts) error {
			return a.StaffClientSetBanned(context.Background(), operator, 7, 42, true)
		}},
		{name: "reset password", run: func(a *Accounts) error {
			_, err := a.StaffClientResetPassword(context.Background(), operator, 7, 42)
			return err
		}},
		{name: "reset subscription", run: func(a *Accounts) error {
			_, err := a.StaffClientResetSubscription(context.Background(), operator, 7, 42)
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, mock := newTestStore(t)
			a := &Accounts{store: st, hashSlots: make(chan struct{}, 1)}
			expectDeniedStaffWrite(mock, 7, 100, 42, 8, false, false)
			if err := tc.run(a); err != httpx.ErrNotFound {
				t.Fatalf("error = %v, want not found", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestStaffOrderAndTicketQueriesAreScoped(t *testing.T) {
	st, mock := newTestStore(t)
	page := httpx.Page{Limit: 20, Offset: 0}
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM orders o JOIN user u ON u\.id = o\.user_id WHERE u\.inviter_id = \? AND u\.is_admin = FALSE AND u\.is_staff = FALSE AND u\.id = \?`).
		WithArgs(int64(7), int64(42)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(0)))
	mock.ExpectQuery(`(?s)SELECT o\.id, o\.order_no, u\.pubid.*WHERE u\.inviter_id = \? AND u\.is_admin = FALSE AND u\.is_staff = FALSE AND u\.id = \?`).
		WithArgs(int64(7), int64(42), int32(20), int32(0)).WillReturnRows(sqlmock.NewRows([]string{"id"}))
	if items, total, err := (&Orders{store: st}).StaffOrders(context.Background(), 7, StaffOrderFilter{ClientID: 42}, page); err != nil || total != 0 || len(items) != 0 {
		t.Fatalf("staff orders = %d/%d, %v", len(items), total, err)
	}
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM ticket t JOIN user u ON u\.id = t\.user_id WHERE u\.inviter_id = \? AND u\.is_admin = FALSE AND u\.is_staff = FALSE AND t\.status = 'open' AND t\.reply_status = 'waiting'`).
		WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(0)))
	mock.ExpectQuery(`(?s)SELECT t\.id, u\.pubid, u\.email.*WHERE u\.inviter_id = \? AND u\.is_admin = FALSE AND u\.is_staff = FALSE AND t\.status = 'open' AND t\.reply_status = 'waiting'`).
		WithArgs(int64(7), int32(20), int32(0)).WillReturnRows(sqlmock.NewRows([]string{"id"}))
	if items, total, err := (&Tickets{store: st}).StaffTickets(context.Background(), 7, "waiting", "", page); err != nil || total != 0 || len(items) != 0 {
		t.Fatalf("staff tickets = %d/%d, %v", len(items), total, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestStaffTicketDetailAndReplyRejectForeignTicket(t *testing.T) {
	st, mock := newTestStore(t)
	tickets := &Tickets{store: st}
	mock.ExpectQuery(`(?s)SELECT t\.id, u\.pubid, u\.email.*WHERE t\.id = \? AND u\.inviter_id = \? AND u\.is_admin = FALSE AND u\.is_staff = FALSE`).
		WithArgs(int64(5), int64(7)).WillReturnRows(sqlmock.NewRows([]string{"id"}))
	if _, _, err := tickets.StaffTicketDetail(context.Background(), 7, 5, 0); err != httpx.ErrNotFound {
		t.Fatalf("detail error = %v", err)
	}
	mock.ExpectQuery(`SELECT t\.id FROM ticket t JOIN user u ON u\.id = t\.user_id WHERE t\.id = \? AND u\.inviter_id = \? AND u\.is_admin = FALSE AND u\.is_staff = FALSE`).
		WithArgs(int64(5), int64(7)).WillReturnRows(sqlmock.NewRows([]string{"id"}))
	if err := tickets.StaffReplyTicket(context.Background(), 7, 5, RequestID("req-1"), "hello"); err != httpx.ErrNotFound {
		t.Fatalf("reply error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestStaffCommissionQueryExcludesNonClients(t *testing.T) {
	st, mock := newTestStore(t)
	page := httpx.Page{Limit: 20, Offset: 0}
	mock.ExpectQuery(`SELECT COUNT\(\*\)\s+FROM commission_log cl JOIN orders o ON o\.id = cl\.order_id JOIN user u ON u\.id = o\.user_id\s+WHERE cl\.user_id = \? AND u\.inviter_id = \? AND u\.is_admin = FALSE AND u\.is_staff = FALSE`).
		WithArgs(int64(7), int64(7)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(0)))
	mock.ExpectQuery(`(?s)SELECT cl\.id, cl\.level, cl\.amount, cl\.created_at, o\.id, o\.order_no, o\.total_amount, u\.email.*WHERE cl\.user_id = \? AND u\.inviter_id = \? AND u\.is_admin = FALSE AND u\.is_staff = FALSE`).
		WithArgs(int64(7), int64(7), int32(20), int32(0)).WillReturnRows(sqlmock.NewRows([]string{"id"}))
	if items, total, err := (&Commissions{store: st}).StaffLogs(context.Background(), 7, page); err != nil || total != 0 || len(items) != 0 {
		t.Fatalf("staff commissions = %d/%d, %v", len(items), total, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestStaffResetSubscriptionReleasesDevices(t *testing.T) {
	st, mock := newTestStore(t)
	devices := &recordingDeviceRegistrar{}
	a := &Accounts{store: st, Devices: devices}
	operator := Actor{UserID: 7, SessionID: 100}
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT id FROM session WHERE id = \? AND user_id = \? FOR SHARE`).
		WithArgs(int64(100), int64(7)).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(100)))
	mock.ExpectQuery(`SELECT inviter_id, is_admin, is_staff FROM user WHERE id = \? FOR UPDATE`).
		WithArgs(int64(42)).WillReturnRows(sqlmock.NewRows([]string{"inviter_id", "is_admin", "is_staff"}).AddRow(int64(7), false, false))
	mock.ExpectExec(`UPDATE user SET uuid = \?, subscribe_token = \? WHERE id = \?`).
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), int64(42)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE user SET version = version \+ \(telegram_id IS NOT NULL\), telegram_id = NULL WHERE id = \?`).
		WithArgs(int64(42)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`DELETE FROM telegram_bind_code WHERE user_id = \?`).
		WithArgs(int64(42)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	if _, err := a.StaffClientResetSubscription(context.Background(), operator, 7, 42); err != nil {
		t.Fatal(err)
	}
	if len(devices.released) != 1 || devices.released[0] != 42 {
		t.Fatalf("released = %v", devices.released)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestStaffResetPasswordReleasesDevices(t *testing.T) {
	st, mock := newTestStore(t)
	devices := &recordingDeviceRegistrar{}
	a := &Accounts{store: st, Devices: devices, hashSlots: make(chan struct{}, 1)}
	operator := Actor{UserID: 7, SessionID: 100}
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT id FROM session WHERE id = \? AND user_id = \? FOR SHARE`).
		WithArgs(int64(100), int64(7)).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(100)))
	mock.ExpectQuery(`SELECT inviter_id, is_admin, is_staff FROM user WHERE id = \? FOR UPDATE`).
		WithArgs(int64(42)).WillReturnRows(sqlmock.NewRows([]string{"inviter_id", "is_admin", "is_staff"}).AddRow(int64(7), false, false))
	mock.ExpectExec(`UPDATE user SET password_hash = \?, token_version = token_version \+ 1 WHERE id = \?`).
		WithArgs(sqlmock.AnyArg(), int64(42)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE user SET version = version \+ \(telegram_id IS NOT NULL\), telegram_id = NULL WHERE id = \?`).
		WithArgs(int64(42)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`DELETE FROM telegram_bind_code WHERE user_id = \?`).
		WithArgs(int64(42)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`DELETE FROM session WHERE user_id = \?`).
		WithArgs(int64(42)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`DELETE FROM login_token WHERE user_id = \?`).
		WithArgs(int64(42)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`DELETE FROM telegram_bind_code WHERE user_id = \?`).
		WithArgs(int64(42)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`DELETE FROM email_code WHERE email = \(SELECT user.email FROM user WHERE user.id = \?\)`).
		WithArgs(int64(42)).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	if _, err := a.StaffClientResetPassword(context.Background(), operator, 7, 42); err != nil {
		t.Fatal(err)
	}
	if len(devices.released) != 1 || devices.released[0] != 42 {
		t.Fatalf("released = %v", devices.released)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
