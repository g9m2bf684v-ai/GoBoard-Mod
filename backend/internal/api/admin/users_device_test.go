package admin

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"

	"goboard/internal/device"
	"goboard/internal/httpx"
	"goboard/internal/online"
	"goboard/internal/service"
	"goboard/internal/store"
	storedb "goboard/internal/store/db"
)

func adminUsersWithPlanRow() *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "email", "password_hash", "token_version", "version", "is_admin", "banned",
		"uuid", "subscribe_token", "plan_id", "upload", "download", "traffic_limit", "speed_limit",
		"device_limit", "expired_at", "next_reset_at", "created_at", "updated_at", "balance",
		"commission_balance", "discount", "commission_mode", "commission_rate", "inviter_id",
		"telegram_id", "remarks", "remind_expire", "remind_traffic", "last_login_at", "last_reset_at",
		"reset_count", "expire_reminded_for", "traffic_reminded_reset", "gift_traffic", "gift_devices",
		"paid_until", "ticket_mailed_at", "last_online_at", "plan_name", "group_name",
	})
}

func TestAdminUserListDeviceCountsUseOneBatchQuery(t *testing.T) {
	gin.SetMode(gin.TestMode)
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	st := &store.Store{Queries: storedb.New(sqlDB), DB: sqlDB}
	tracker := online.NewTracker(func() online.Intervals {
		return online.Intervals{Pull: time.Minute, Push: time.Minute}
	})
	devices := device.New(st)
	h := &Handler{Users: service.NewUsers(st, tracker), Devices: devices, Tracker: tracker}
	now := time.Now().UTC().Truncate(time.Second)

	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM user WHERE \(TRUE\)`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(2)))
	mock.ExpectQuery(`SELECT user.id FROM user WHERE \(TRUE\) ORDER BY user.id DESC LIMIT \? OFFSET \?`).
		WithArgs(int32(20), int32(0)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(43)).AddRow(int64(42)))
	mock.ExpectQuery(`(?s)SELECT user.id, user.email.*FROM user.*WHERE user.id IN \(\?,\?\)`).
		WithArgs(int64(43), int64(42)).
		WillReturnRows(adminUsersWithPlanRow().AddRow(
			43, "two@example.com", "hash", int32(0), int32(1), false, false,
			"uuid2", "token2", nil, int64(0), int64(0), int64(0), nil,
			nil, nil, nil, now, now, int64(0),
			int64(0), nil, "system", nil, nil,
			nil, "", true, true, nil, nil,
			int32(0), nil, nil, int64(0), int32(0),
			nil, nil, nil, "", "",
		).AddRow(
			42, "user@example.com", "hash", int32(0), int32(1), false, false,
			"uuid", "token", nil, int64(0), int64(0), int64(0), nil,
			nil, nil, nil, now, now, int64(0),
			int64(0), nil, "system", nil, nil,
			nil, "", true, true, nil, nil,
			int32(0), nil, nil, int64(0), int32(0),
			nil, nil, nil, "", "",
		))
	mock.ExpectQuery(`SELECT u.id, COALESCE\(u.device_limit, p.device_limit, 0\) FROM user u LEFT JOIN plan p ON p.id = u.plan_id WHERE u.id IN \(\?,\?\)`).
		WithArgs(int64(43), int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "limit"}).AddRow(int64(43), int64(3)).AddRow(int64(42), int64(5)))
	mock.ExpectQuery(`(?s)SELECT user_id, COUNT\(\*\) FROM v2_user_devices WHERE user_id IN \(\?,\?\).*GROUP BY user_id`).
		WithArgs(int64(43), int64(42), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "count"}).AddRow(int64(43), int64(1)).AddRow(int64(42), int64(2)))

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/users", nil)
	out, err := h.listUsers(c)
	if err != nil {
		t.Fatal(err)
	}
	list, ok := out.(httpx.List[user])
	if !ok || len(list.Items) != 2 {
		t.Fatalf("list = %#v", out)
	}
	byID := map[int64]user{}
	for _, item := range list.Items {
		byID[item.ID] = item
	}
	if byID[42].DeviceCount != 2 || byID[42].EffectiveDeviceLimit == nil || *byID[42].EffectiveDeviceLimit != 5 {
		t.Fatalf("user 42 device fields = %+v", byID[42])
	}
	if byID[43].DeviceCount != 1 || byID[43].EffectiveDeviceLimit == nil || *byID[43].EffectiveDeviceLimit != 3 {
		t.Fatalf("user 43 device fields = %+v", byID[43])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
