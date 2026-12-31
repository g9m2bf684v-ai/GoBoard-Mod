package service

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/store/db"
)

func ptrInt64(v int64) *int64 { return &v }

func TestStaffOrderOwnershipRejectsOtherStaffAndAdmin(t *testing.T) {
	client := &db.User{InviterID: ptrInt64(7)}
	if !staffOwnsUser(client, 7, false) {
		t.Fatal("own non-staff customer was rejected")
	}
	foreign := &db.User{InviterID: ptrInt64(8)}
	if staffOwnsUser(foreign, 7, false) {
		t.Fatal("other staff's customer must be rejected")
	}
	admin := &db.User{InviterID: ptrInt64(7), IsAdmin: true}
	if staffOwnsUser(admin, 7, false) {
		t.Fatal("admin customer must be rejected")
	}
	staff := &db.User{InviterID: ptrInt64(7)}
	if staffOwnsUser(staff, 7, true) {
		t.Fatal("staff customer must be rejected")
	}
}

func TestStaffCreateOrderRejectsForeignAndAdminCustomers(t *testing.T) {
	for _, tc := range []struct {
		name    string
		inviter int64
		isAdmin bool
	}{
		{name: "other staff", inviter: 8},
		{name: "admin", inviter: 7, isAdmin: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, mock := newTestStore(t)
			settings := &SettingsStore{}
			settings.current.Store(defaultSettings())
			o := &Orders{store: st, settings: settings}
			mock.ExpectBegin()
			mock.ExpectQuery(`SELECT plan_id FROM user WHERE id = \?`).
				WithArgs(int64(42)).WillReturnRows(sqlmock.NewRows([]string{"plan_id"}).AddRow(nil))
			mock.ExpectQuery(`(?s)SELECT id, name, group_id.*FROM plan WHERE id = \? FOR UPDATE`).
				WithArgs(int64(9)).WillReturnRows(sqlmock.NewRows([]string{"id"}))
			mock.ExpectQuery(`(?s)SELECT id, email, password_hash.*FROM user WHERE id = \? FOR UPDATE`).
				WithArgs(int64(42)).WillReturnRows(lockedCustomerRow(tc.inviter, tc.isAdmin))
			mock.ExpectQuery(`SELECT is_staff FROM user WHERE id = \?`).
				WithArgs(int64(42)).WillReturnRows(sqlmock.NewRows([]string{"is_staff"}).AddRow(false))
			mock.ExpectRollback()

			_, err := o.StaffCreateOrder(context.Background(), Actor{UserID: 7, SessionID: 100}, 7, 42, StaffOrderInput{
				UserID: 1000001, PlanID: 9, Period: billing.Monthly,
			})
			if err != httpx.ErrNotFound {
				t.Fatalf("error = %v, want not found", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func lockedCustomerRow(inviter int64, isAdmin bool) *sqlmock.Rows {
	now := time.Now().UTC().Truncate(time.Second)
	return sqlmock.NewRows([]string{
		"id", "email", "password_hash", "token_version", "version", "is_admin", "banned",
		"uuid", "subscribe_token", "plan_id", "upload", "download", "traffic_limit", "speed_limit",
		"device_limit", "expired_at", "next_reset_at", "created_at", "updated_at", "balance",
		"commission_balance", "discount", "commission_mode", "commission_rate", "inviter_id",
		"telegram_id", "remarks", "remind_expire", "remind_traffic", "last_login_at", "last_reset_at",
		"reset_count", "expire_reminded_for", "traffic_reminded_reset", "gift_traffic", "gift_devices",
		"paid_until", "ticket_mailed_at", "last_online_at",
	}).AddRow(
		int64(42), "client@example.com", "hash", int32(0), int32(1), isAdmin, false,
		"uuid", "token", nil, int64(0), int64(0), int64(0), nil,
		nil, nil, nil, now, now, int64(0),
		int64(0), nil, "system", nil, inviter,
		nil, "", true, true, nil, nil,
		int32(0), nil, nil, int64(0), int32(0),
		nil, nil, nil,
	)
}

func TestActivationWeeklyAddsSevenDays(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	settings := &Settings{}
	_, expired, clears := settings.activation(&db.User{}, billing.OrderNew, 9, billing.Weekly, now)
	if expired == nil || !expired.Equal(now.Add(7*24*time.Hour)) {
		t.Fatalf("expired = %v, want 7 days", expired)
	}
	if !clears {
		t.Fatal("new weekly order should clear traffic")
	}
}

func TestAdminBatchCapAllowsMoreThanStaffQuota(t *testing.T) {
	if AdminBatchCreateUserLimit < 1000 {
		t.Fatalf("admin batch limit = %d", AdminBatchCreateUserLimit)
	}
	if _, err := (&Accounts{}).AdminBatchCreateUsers(context.Background(), Actor{}, AdminBatchCreateInput{
		EmailSuffix: "@example.com", Count: 1001,
	}); err == nil {
		t.Fatal("count above the safety cap should be rejected")
	}
}
