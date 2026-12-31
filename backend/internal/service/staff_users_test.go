package service

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/httpx"
)

func newStaffAccountsTest(t *testing.T) (*Accounts, sqlmock.Sqlmock) {
	t.Helper()
	st, mock := newTestStore(t)
	settings := &SettingsStore{}
	settings.current.Store(defaultSettings())
	a := &Accounts{store: st, settings: settings, hashSlots: make(chan struct{}, 1)}
	return a, mock
}

func expectShareSession(mock sqlmock.Sqlmock, staffID, sessionID int64) {
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id FROM session WHERE id = ? AND user_id = ? FOR SHARE`)).
		WithArgs(sessionID, staffID).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(sessionID))
}

func expectStaffQuotaLock(mock sqlmock.Sqlmock, staffID, sessionID, used int64) {
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id FROM user WHERE id = ? AND is_staff = TRUE FOR UPDATE`)).
		WithArgs(staffID).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(staffID))
	expectShareSession(mock, staffID, sessionID)
	mock.ExpectQuery(`(?s)SELECT COUNT\(\*\) FROM user\s+WHERE inviter_id = \? AND is_admin = FALSE AND is_staff = FALSE AND created_at >= \?`).
		WithArgs(staffID, sqlmock.AnyArg()).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(used))
}

func TestStaffUserQuotaCountsOnlyManagedCustomers(t *testing.T) {
	a, mock := newStaffAccountsTest(t)
	mock.ExpectQuery(`(?s)SELECT COUNT\(\*\) FROM user\s+WHERE inviter_id = \? AND is_admin = FALSE AND is_staff = FALSE AND created_at >= \?`).
		WithArgs(int64(7), sqlmock.AnyArg()).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(37)))
	quota, err := a.StaffUserQuota(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if quota.DailyLimit != 100 || quota.UsedToday != 37 || quota.RemainingToday != 63 {
		t.Fatalf("quota = %+v", quota)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestStaffCreateUserRejectsQuotaOverflow(t *testing.T) {
	a, mock := newStaffAccountsTest(t)
	operator := Actor{UserID: 7, SessionID: 100}
	mock.ExpectQuery(`SELECT email FROM user WHERE email IN \(\?\) ORDER BY email`).
		WithArgs("one@example.com").WillReturnRows(sqlmock.NewRows([]string{"email"}))
	expectStaffQuotaLock(mock, 7, 100, 100)
	mock.ExpectRollback()
	_, err := a.StaffCreateUser(context.Background(), operator, 7, StaffCreateUserInput{
		Email: "one@example.com", Password: "Password123!",
	})
	var apiErr *httpx.Error
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusTooManyRequests {
		t.Fatalf("error = %v, want 429", err)
	}
	if !strings.Contains(httpx.Text(err), "剩余 0 个") {
		t.Fatalf("quota message = %q", httpx.Text(err))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestStaffBatchRejectsQuotaOverflow(t *testing.T) {
	a, mock := newStaffAccountsTest(t)
	operator := Actor{UserID: 7, SessionID: 100}
	expectStaffQuotaLock(mock, 7, 100, 99)
	mock.ExpectRollback()
	_, err := a.StaffCreateUsers(context.Background(), operator, 7, StaffBatchCreateInput{
		EmailSuffix: "@example.com", Count: 2,
	})
	var apiErr *httpx.Error
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusTooManyRequests {
		t.Fatalf("error = %v, want 429", err)
	}
	if !strings.Contains(httpx.Text(err), "剩余 1 个") {
		t.Fatalf("quota message = %q", httpx.Text(err))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestStaffCreateUserForcesInviterAndNonAdmin(t *testing.T) {
	a, mock := newStaffAccountsTest(t)
	operator := Actor{UserID: 7, SessionID: 100}
	mock.ExpectQuery(`SELECT email FROM user WHERE email IN \(\?\) ORDER BY email`).
		WithArgs("new@example.com").WillReturnRows(sqlmock.NewRows([]string{"email"}))
	expectStaffQuotaLock(mock, 7, 100, 0)
	mock.ExpectExec(`(?s)INSERT INTO user \(email, password_hash, is_admin.*`).
		WithArgs("new@example.com", sqlmock.AnyArg(), false, sqlmock.AnyArg(), sqlmock.AnyArg(),
			nil, int64(0), nil, nil, nil, nil, true, true, int64(7), nil, "").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE user SET pubid = ? WHERE id = ? AND pubid IS NULL`)).
		WithArgs(sqlmock.AnyArg(), int64(1)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	user, err := a.StaffCreateUser(context.Background(), operator, 7, StaffCreateUserInput{
		Email: "new@example.com", Password: "Password123!",
		StaffIgnoredFields: StaffIgnoredFields{
			Balance: 99999, Discount: 90, CommissionRate: 90, IsAdmin: true, IsStaff: true,
			InviterID: 99, Remarks: "note", DeviceLimit: 999, TransferEnable: 1,
			ExpiredAt: "2020-01-01T00:00:00Z",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if user.Email != "new@example.com" || user.Password != "Password123!" {
		t.Fatalf("user = %+v", user)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

// The in-process striped lock serializes same-staff creation before hashing;
// the database also takes FOR UPDATE on the staff row (asserted above), so
// separate processes cannot race past the daily quota either.
func TestStaffCreationLocksSerializeSameStaff(t *testing.T) {
	a := &Accounts{}
	unlock := a.lockStaffCreation(7)
	entered := make(chan struct{})
	go func() {
		release := a.lockStaffCreation(7)
		close(entered)
		release()
	}()
	select {
	case <-entered:
		t.Fatal("second same-staff creation entered while the first held the lock")
	case <-time.After(30 * time.Millisecond):
	}
	unlock()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("second same-staff creation did not proceed after unlock")
	}
}
