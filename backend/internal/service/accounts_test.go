package service

import (
	"context"
	"testing"
	"time"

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
	accounts.releaseUserDevicesAfterPasswordChange(context.Background(), 7)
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
