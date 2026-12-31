package device

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/httpx"
)

func pageForStaffDeviceTest() httpx.Page { return httpx.Page{Limit: 20} }

func TestStaffDeviceListIsScopedToInviter(t *testing.T) {
	svc, mock := newTestDeviceService(t)
	mock.ExpectQuery(`(?s)SELECT COUNT\(\*\) FROM v2_user_devices d JOIN user u ON u\.id = d\.user_id WHERE u\.inviter_id = \? AND u\.is_admin = FALSE AND u\.is_staff = FALSE`).
		WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(0)))
	mock.ExpectQuery(`(?s)SELECT d\.id, d\.user_id.*FROM v2_user_devices d JOIN user u ON u\.id = d\.user_id.*WHERE u\.inviter_id = \? AND u\.is_admin = FALSE AND u\.is_staff = FALSE.*LIMIT \? OFFSET \?`).
		WithArgs(int64(7), sqlmock.AnyArg(), sqlmock.AnyArg()).WillReturnRows(sqlmock.NewRows([]string{"id"}))
	items, total, err := svc.ListAllForStaff(context.Background(), 7, StaffDeviceFilter{}, pageForStaffDeviceTest())
	if err != nil || total != 0 || len(items) != 0 {
		t.Fatalf("items=%d total=%d err=%v", len(items), total, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestStaffDeviceKickRejectsForeignAndAdminRows(t *testing.T) {
	for _, name := range []string{"foreign", "admin"} {
		t.Run(name, func(t *testing.T) {
			svc, mock := newTestDeviceService(t)
			mock.ExpectBegin()
			mock.ExpectQuery(`(?s)SELECT d\.user_id FROM v2_user_devices d JOIN user u ON u\.id = d\.user_id\s+WHERE d\.id = \? AND u\.inviter_id = \? AND u\.is_admin = FALSE AND u\.is_staff = FALSE\s+FOR UPDATE`).
				WithArgs(int64(42), int64(7)).WillReturnRows(sqlmock.NewRows([]string{"user_id"}))
			mock.ExpectRollback()
			if err := svc.KickForStaffDevice(context.Background(), 7, 42); err != httpx.ErrNotFound {
				t.Fatalf("error = %v, want not found", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestStaffDeviceListAdminScopeDropsInviterFilter(t *testing.T) {
	svc, mock := newTestDeviceService(t)
	mock.ExpectQuery(`(?s)SELECT COUNT\(\*\) FROM v2_user_devices d JOIN user u ON u\.id = d\.user_id WHERE u\.is_admin = FALSE AND u\.is_staff = FALSE`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(0)))
	mock.ExpectQuery(`(?s)SELECT d\.id, d\.user_id.*FROM v2_user_devices d JOIN user u ON u\.id = d\.user_id.*WHERE u\.is_admin = FALSE AND u\.is_staff = FALSE.*LIMIT \? OFFSET \?`).
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg()).WillReturnRows(sqlmock.NewRows([]string{"id"}))
	items, total, err := svc.ListAllForStaff(context.Background(), 0, StaffDeviceFilter{}, pageForStaffDeviceTest())
	if err != nil || total != 0 || len(items) != 0 {
		t.Fatalf("items=%d total=%d err=%v", len(items), total, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestStaffDeviceKickAdminScopeDropsInviterFilter(t *testing.T) {
	svc, mock := newTestDeviceService(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`(?s)SELECT d\.user_id FROM v2_user_devices d JOIN user u ON u\.id = d\.user_id\s+WHERE d\.id = \? AND u\.is_admin = FALSE AND u\.is_staff = FALSE\s+FOR UPDATE`).
		WithArgs(int64(42)).WillReturnRows(sqlmock.NewRows([]string{"user_id"}))
	mock.ExpectRollback()
	if err := svc.KickForStaffDevice(context.Background(), 0, 42); err != httpx.ErrNotFound {
		t.Fatalf("error = %v, want not found", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
