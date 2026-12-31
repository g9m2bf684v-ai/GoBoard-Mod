package service

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/ratelimit"
)

type recordingDeviceRegistrar struct {
	released []int64
}

func (r *recordingDeviceRegistrar) BindLogin(context.Context, int64, int64, Client) error {
	return nil
}
func (r *recordingDeviceRegistrar) ReleaseSession(context.Context, int64) error { return nil }
func (r *recordingDeviceRegistrar) ReleaseOtherSessions(context.Context, int64, int64) error {
	return nil
}
func (r *recordingDeviceRegistrar) ReleaseUser(_ context.Context, userID int64) error {
	r.released = append(r.released, userID)
	return nil
}

func TestPasswordChangeReleasesUserDevices(t *testing.T) {
	devices := &recordingDeviceRegistrar{}
	accounts := &Accounts{Devices: devices}
	accounts.releaseUserDevices(context.Background(), 7)
	if len(devices.released) != 1 || devices.released[0] != 7 {
		t.Fatalf("released = %v", devices.released)
	}
}

func TestLoginSlotIsHardLimited(t *testing.T) {
	visitors := ratelimit.NewVisitors(5, 50, time.Minute)
	accounts := &Accounts{loginsByUser: ratelimit.New(1, time.Minute)}
	for i := 0; i < 2; i++ {
		if !visitors.Take("203.0.113.9") {
			t.Fatalf("visitor slot %d unexpectedly limited", i)
		}
		err := accounts.reserveLoginSlot(7, "203.0.113.9", visitors)
		if i == 0 && err != nil {
			t.Fatalf("first login limited: %v", err)
		}
		if i == 1 && err == nil {
			t.Fatal("second login was not hard-limited")
		}
	}
}

func TestResetSubscriptionReleasesDevices(t *testing.T) {
	st, mock := newTestStore(t)
	devices := &recordingDeviceRegistrar{}
	a := &Accounts{store: st, Devices: devices}
	operator := Actor{UserID: 42, SessionID: 100}
	mock.ExpectBegin()
	mock.ExpectQuery(`(?s)SELECT id, email, password_hash.*FROM user WHERE id = \? FOR UPDATE`).
		WithArgs(int64(42)).WillReturnRows(lockedCustomerRow(0, false))
	mock.ExpectQuery(`SELECT id FROM session WHERE id = \? AND user_id = \? FOR SHARE`).
		WithArgs(int64(100), int64(42)).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(100)))
	mock.ExpectExec(`UPDATE user SET uuid = \?, subscribe_token = \? WHERE id = \?`).
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), int64(42)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	if _, err := a.ResetSubscription(context.Background(), operator, 42, false); err != nil {
		t.Fatal(err)
	}
	if len(devices.released) != 1 || devices.released[0] != 42 {
		t.Fatalf("released = %v", devices.released)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
