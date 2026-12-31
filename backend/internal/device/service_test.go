package device

import (
	"context"
	"database/sql"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/httpx"
	"goboard/internal/service"
	"goboard/internal/store"
	storedb "goboard/internal/store/db"
)

func newTestDeviceService(t *testing.T) (*Service, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	st := &store.Store{Queries: storedb.New(db), DB: db}
	now := time.Unix(5000, 0).UTC()
	svc := New(st)
	svc.now = func() time.Time { return now }
	return svc, mock
}

func TestCheckSubscriptionBlocksNewDeviceAtLimit(t *testing.T) {
	svc, mock := newTestDeviceService(t)
	now := svc.now()
	ident := Identity{ID: "device-12345678", Name: "MacBook", Platform: "macos"}
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id FROM user WHERE id = ? FOR UPDATE`)).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(7)))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COALESCE(u.device_limit, p.device_limit, 0) FROM user u LEFT JOIN plan p ON p.id = u.plan_id WHERE u.id = ?`)).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"limit"}).AddRow(int64(1)))
	mock.ExpectQuery(`(?s)SELECT id, user_id, name, platform, status, session_id, cooldown_until, logout_at, logout_type, login_at, last_active_at\s+FROM v2_user_devices WHERE user_id = \? AND device_id = \? FOR UPDATE`).
		WithArgs(int64(7), ident.ID).WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "name", "platform", "status", "session_id", "cooldown_until", "logout_at", "logout_type", "login_at", "last_active_at"}))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM v2_user_devices WHERE user_id = ? AND (status IN (0, 1) OR (cooldown_until IS NOT NULL AND cooldown_until > ?))`)).
		WithArgs(int64(7), now).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(1)))
	mock.ExpectCommit()

	decision, err := svc.CheckSubscription(context.Background(), 7, ident, "203.0.113.5", "ClashX/1.0")
	if err != nil {
		t.Fatal(err)
	}
	if !decision.Blocked || decision.Limit != 1 {
		t.Fatalf("decision = %+v", decision)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCheckSubscriptionAllowsRegisteredDeviceEvenAtLimit(t *testing.T) {
	svc, mock := newTestDeviceService(t)
	ident := Identity{ID: "device-12345678", Name: "MacBook", Platform: "macos"}
	now := svc.now()
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id FROM user WHERE id = ? FOR UPDATE`)).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(7)))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COALESCE(u.device_limit, p.device_limit, 0) FROM user u LEFT JOIN plan p ON p.id = u.plan_id WHERE u.id = ?`)).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"limit"}).AddRow(int64(1)))
	mock.ExpectQuery(`(?s)SELECT id, user_id, name, platform, status, session_id, cooldown_until, logout_at, logout_type, login_at, last_active_at\s+FROM v2_user_devices WHERE user_id = \? AND device_id = \? FOR UPDATE`).
		WithArgs(int64(7), ident.ID).WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "name", "platform", "status", "session_id", "cooldown_until", "logout_at", "logout_type", "login_at", "last_active_at"}).
		AddRow(int64(3), int64(7), "MacBook", "macos", int64(1), nil, nil, nil, nil, nil, nil))
	mock.ExpectExec(`UPDATE v2_user_devices SET last_active_at = \? WHERE id = \?`).WithArgs(now, int64(3)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	decision, err := svc.CheckSubscription(context.Background(), 7, ident, "203.0.113.5", "ClashX/1.0")
	if err != nil {
		t.Fatal(err)
	}
	if decision.Blocked {
		t.Fatalf("decision = %+v", decision)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestBindLoginSkipsBrowserWithoutDatabaseWork(t *testing.T) {
	svc, mock := newTestDeviceService(t)
	err := svc.BindLogin(context.Background(), 7, 99, service.Client{
		IP: "203.0.113.5", UserAgent: "Mozilla/5.0 Chrome/120.0 Safari/537.36", DeviceID: "md5deviceid", DeviceBrowser: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestKickClearsCooldownAndRevokesSession(t *testing.T) {
	svc, mock := newTestDeviceService(t)
	now := svc.now()
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT user_id, device_id, session_id FROM v2_user_devices WHERE id = \? AND user_id = \? FOR UPDATE`).
		WithArgs(int64(42), int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "device_id", "session_id"}).AddRow(int64(7), "device-1", int64(99)))
	mock.ExpectExec(`(?s)UPDATE v2_user_devices SET status = \?, session_id = NULL, logout_at = \?, logout_type = \?,.*cooldown_until = NULL.* WHERE id = \?`).
		WithArgs(StatusKicked, sqlmock.AnyArg(), logoutAdmin, sqlmock.AnyArg(), int64(42)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT session_id FROM v2_user_device_sessions WHERE device_row_id = \?`).WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"session_id"}))
	mock.ExpectExec(`DELETE FROM session WHERE id = \? AND user_id = \?`).WithArgs(int64(99), int64(7)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`DELETE FROM v2_user_device_sessions WHERE device_row_id = \?`).WithArgs(int64(42)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	if err := svc.Kick(context.Background(), 7, 42); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	_ = now
	_ = sql.NullInt64{}
}

func TestBindLoginRegistersNewDeviceUnderLock(t *testing.T) {
	svc, mock := newTestDeviceService(t)
	now := svc.now()
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id FROM user WHERE id = ? FOR UPDATE`)).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(7)))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COALESCE(u.device_limit, p.device_limit, 0) FROM user u LEFT JOIN plan p ON p.id = u.plan_id WHERE u.id = ?`)).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"limit"}).AddRow(int64(2)))
	mock.ExpectQuery(`(?s)SELECT id, user_id, name, platform, status, session_id, cooldown_until, logout_at, logout_type, login_at, last_active_at\s+FROM v2_user_devices WHERE user_id = \? AND device_id = \? FOR UPDATE`).
		WithArgs(int64(7), "device-login-1234").WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "name", "platform", "status", "session_id", "cooldown_until", "logout_at", "logout_type", "login_at", "last_active_at"}))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM v2_user_devices WHERE user_id = ? AND (status IN (0, 1) OR (cooldown_until IS NOT NULL AND cooldown_until > ?))`)).
		WithArgs(int64(7), now).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(0)))
	mock.ExpectExec(`(?s)INSERT INTO v2_user_devices.*`).
		WithArgs(int64(7), "device-login-1234", int64(55), "MacBook", "macos", "ClashX/1.0", "203.0.113.5", "login", now, now).
		WillReturnResult(sqlmock.NewResult(55, 1))
	mock.ExpectExec(`(?s)INSERT INTO v2_user_device_sessions.*ON DUPLICATE KEY UPDATE.*`).
		WithArgs(int64(55), int64(55), int64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	err := svc.BindLogin(context.Background(), 7, 55, service.Client{
		IP: "203.0.113.5", UserAgent: "ClashX/1.0", DeviceID: "device-login-1234",
		DeviceName: "MacBook", DevicePlatform: "macos",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestManagedByInviterScope(t *testing.T) {
	svc, mock := newTestDeviceService(t)
	mock.ExpectQuery(`SELECT inviter_id, is_admin, is_staff FROM user WHERE id = \?`).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"inviter_id", "is_admin", "is_staff"}).AddRow(int64(55), false, false))
	ok, err := svc.managedBy(context.Background(), 55, 7)
	if err != nil || !ok {
		t.Fatalf("managed = %v, %v", ok, err)
	}
	mock.ExpectQuery(`SELECT inviter_id, is_admin, is_staff FROM user WHERE id = \?`).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"inviter_id", "is_admin", "is_staff"}).AddRow(int64(56), false, false))
	ok, err = svc.managedBy(context.Background(), 55, 7)
	if err != nil || ok {
		t.Fatalf("foreign managed = %v, %v", ok, err)
	}
	mock.ExpectQuery(`SELECT inviter_id, is_admin, is_staff FROM user WHERE id = \?`).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"inviter_id", "is_admin", "is_staff"}).AddRow(int64(55), false, true))
	ok, err = svc.managedBy(context.Background(), 55, 7)
	if err != nil || ok {
		t.Fatalf("staff peer managed = %v, %v", ok, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSweepExpiredSessionsReleasesDevices(t *testing.T) {
	svc, mock := newTestDeviceService(t)
	now := svc.now()
	mock.ExpectBegin()
	mock.ExpectQuery(`(?s)SELECT d.id FROM v2_user_devices d.*FOR UPDATE`).WithArgs(now).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(9)))
	mock.ExpectExec(`(?s)UPDATE v2_user_devices SET status = \?, session_id = NULL,.*logout_type = \?,.*WHERE id = \?`).
		WithArgs(StatusLogout, sqlmock.AnyArg(), logoutIdle, sqlmock.AnyArg(), int64(9)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`DELETE FROM v2_user_device_sessions WHERE device_row_id = \?`).WithArgs(int64(9)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	if err := svc.SweepExpiredSessions(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCheckSubscriptionRevivesIdleDevice(t *testing.T) {
	svc, mock := newTestDeviceService(t)
	ident := Identity{ID: "device-12345678", Name: "MacBook", Platform: "macos"}
	now := svc.now()
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id FROM user WHERE id = ? FOR UPDATE`)).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(7)))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COALESCE(u.device_limit, p.device_limit, 0) FROM user u LEFT JOIN plan p ON p.id = u.plan_id WHERE u.id = ?`)).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"limit"}).AddRow(int64(1)))
	mock.ExpectQuery(`(?s)`+regexp.QuoteMeta(`SELECT id, user_id, name, platform, status, session_id, cooldown_until, logout_at, logout_type, login_at, last_active_at`)).
		WithArgs(int64(7), ident.ID).WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "name", "platform", "status", "session_id", "cooldown_until", "logout_at", "logout_type", "login_at", "last_active_at"}).
		AddRow(int64(4), int64(7), "MacBook", "macos", int64(StatusLogout), nil, nil, now, "idle", now, now))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM v2_user_devices WHERE user_id = ? AND (status IN (0, 1) OR (cooldown_until IS NOT NULL AND cooldown_until > ?))`)).
		WithArgs(int64(7), now).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(0)))
	mock.ExpectExec(`(?s)UPDATE v2_user_devices SET status = 1, session_id = NULLIF\(\?, 0\), name = \?, platform = \?`).
		WithArgs(int64(0), "MacBook", "macos", "ClashX/1.0", "203.0.113.5", now, now, now, int64(4)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	decision, err := svc.CheckSubscription(context.Background(), 7, ident, "203.0.113.5", "ClashX/1.0")
	if err != nil {
		t.Fatal(err)
	}
	if decision.Blocked {
		t.Fatalf("idle device should revive, got %+v", decision)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCheckSubscriptionDoesNotReviveManualLogout(t *testing.T) {
	svc, mock := newTestDeviceService(t)
	ident := Identity{ID: "device-12345678", Name: "MacBook", Platform: "macos"}
	now := svc.now()
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id FROM user WHERE id = ? FOR UPDATE`)).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(7)))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COALESCE(u.device_limit, p.device_limit, 0) FROM user u LEFT JOIN plan p ON p.id = u.plan_id WHERE u.id = ?`)).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"limit"}).AddRow(int64(1)))
	mock.ExpectQuery(`(?s)SELECT id, user_id, name, platform, status, session_id, cooldown_until, logout_at, logout_type, login_at, last_active_at\s+FROM v2_user_devices WHERE user_id = \? AND device_id = \? FOR UPDATE`).
		WithArgs(int64(7), ident.ID).WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "name", "platform", "status", "session_id", "cooldown_until", "logout_at", "logout_type", "login_at", "last_active_at"}).
		AddRow(int64(4), int64(7), "MacBook", "macos", int64(StatusLogout), nil, nil, now, "manual", now, now))
	mock.ExpectCommit()

	decision, err := svc.CheckSubscription(context.Background(), 7, ident, "203.0.113.5", "ClashX/1.0")
	if err != nil {
		t.Fatal(err)
	}
	if !decision.Blocked {
		t.Fatalf("manual logout must stay blocked, got %+v", decision)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSweepIdleSkipsUsersStillOnlineAtNodes(t *testing.T) {
	svc, mock := newTestDeviceService(t)
	now := svc.now()
	cutoff := now.Add(-deviceIdleTimeout)
	svc.online = func() map[int64]int { return map[int64]int{5: 2} }

	mock.ExpectQuery(`(?s)SELECT id, user_id FROM v2_user_devices\s+WHERE status IN \(0, 1\) AND session_id IS NULL`).
		WithArgs(cutoff).
		WillReturnRows(sqlmock.NewRows([]string{"id", "user_id"}).AddRow(int64(1), int64(5)).AddRow(int64(2), int64(6)))
	mock.ExpectExec(`(?s)UPDATE v2_user_devices SET status = \?, session_id = NULL,\s+logout_at = \?, logout_type = \?, cooldown_until = NULL, updated_at = \?`).
		WithArgs(StatusLogout, now, logoutIdle, now, int64(2), cutoff).
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := svc.SweepIdle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCheckSubscriptionRegistersExplicitDeviceEvenWithBrowserUA(t *testing.T) {
	svc, mock := newTestDeviceService(t)
	ident := Identity{ID: "electron-device-01", Name: "Desktop", Platform: "windows", Explicit: true, Browser: true}
	now := svc.now()
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id FROM user WHERE id = ? FOR UPDATE`)).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(7)))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COALESCE(u.device_limit, p.device_limit, 0) FROM user u LEFT JOIN plan p ON p.id = u.plan_id WHERE u.id = ?`)).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"limit"}).AddRow(int64(1)))
	mock.ExpectQuery(`(?s)SELECT id, user_id, name, platform, status, session_id, cooldown_until, logout_at, logout_type, login_at, last_active_at\s+FROM v2_user_devices WHERE user_id = \? AND device_id = \? FOR UPDATE`).
		WithArgs(int64(7), ident.ID).WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "name", "platform", "status", "session_id", "cooldown_until", "logout_at", "logout_type", "login_at", "last_active_at"}))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM v2_user_devices WHERE user_id = ? AND (status IN (0, 1) OR (cooldown_until IS NOT NULL AND cooldown_until > ?))`)).
		WithArgs(int64(7), now).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(0)))
	mock.ExpectExec(`(?s)INSERT INTO v2_user_devices.*`).
		WithArgs(int64(7), ident.ID, int64(0), "Desktop", "windows", "Mozilla/5.0 Electron/30", "203.0.113.5", "subscription", now, now).
		WillReturnResult(sqlmock.NewResult(60, 1))
	mock.ExpectCommit()

	decision, err := svc.CheckSubscription(context.Background(), 7, ident, "203.0.113.5", "Mozilla/5.0 Electron/30")
	if err != nil {
		t.Fatal(err)
	}
	if decision.Blocked {
		t.Fatalf("explicit device must be registered, got %+v", decision)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestDeviceIdleTTLEnvParsing(t *testing.T) {
	if got := deviceIdleTimeoutFromEnv(""); got != defaultDeviceIdleTimeout {
		t.Fatalf("default idle = %s", got)
	}
	if got := deviceIdleTimeoutFromEnv("2h"); got != 2*time.Hour {
		t.Fatalf("idle = %s", got)
	}
	if got := deviceIdleTimeoutFromEnv("3600"); got != time.Hour {
		t.Fatalf("idle seconds = %s", got)
	}
}

func TestEffectiveLimitUsesPlanFallback(t *testing.T) {
	svc, mock := newTestDeviceService(t)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COALESCE(u.device_limit, p.device_limit, 0) FROM user u LEFT JOIN plan p ON p.id = u.plan_id WHERE u.id = ?`)).
		WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"limit"}).AddRow(int64(5)))
	limit, err := svc.EffectiveLimit(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if limit != 5 {
		t.Fatalf("limit = %d", limit)
	}
}

func TestEffectiveLimitsBatch(t *testing.T) {
	svc, mock := newTestDeviceService(t)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT u.id, COALESCE(u.device_limit, p.device_limit, 0) FROM user u LEFT JOIN plan p ON p.id = u.plan_id WHERE u.id IN (?,?)`)).
		WithArgs(int64(7), int64(8)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "limit"}).AddRow(int64(7), int64(5)).AddRow(int64(8), int64(0)))
	limits, err := svc.EffectiveLimits(context.Background(), []int64{7, 8})
	if err != nil {
		t.Fatal(err)
	}
	if limits[7] != 5 || limits[8] != 0 {
		t.Fatalf("limits = %+v", limits)
	}
}

func TestStaffDeviceScopeRejectsForeignClientAndAdmin(t *testing.T) {
	svc, mock := newTestDeviceService(t)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT inviter_id, is_admin, is_staff FROM user WHERE id = ?`)).WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"inviter_id", "is_admin", "is_staff"}).AddRow(int64(8), false, false))
	if _, err := svc.ListForStaff(context.Background(), 7, 42, ""); err != httpx.ErrNotFound {
		t.Fatalf("foreign client devices error = %v", err)
	}
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT inviter_id, is_admin, is_staff FROM user WHERE id = ?`)).WithArgs(int64(43)).
		WillReturnRows(sqlmock.NewRows([]string{"inviter_id", "is_admin", "is_staff"}).AddRow(int64(7), true, false))
	if err := svc.KickForStaff(context.Background(), 7, 43, 1); err != httpx.ErrNotFound {
		t.Fatalf("admin kick error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSlotCountsUsesOneBatchQuery(t *testing.T) {
	svc, mock := newTestDeviceService(t)
	now := svc.now()
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT user_id, COUNT(*) FROM v2_user_devices WHERE user_id IN (?,?,?) AND (status IN (0, 1) OR (cooldown_until IS NOT NULL AND cooldown_until > ?)) GROUP BY user_id`)).
		WithArgs(int64(7), int64(8), int64(9), now).
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "count"}).
			AddRow(int64(7), int64(2)).AddRow(int64(9), int64(1)))
	counts, err := svc.SlotCounts(context.Background(), []int64{7, 8, 9})
	if err != nil {
		t.Fatal(err)
	}
	if counts[7] != 2 || counts[8] != 0 || counts[9] != 1 {
		t.Fatalf("counts = %+v", counts)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRepeatedSubscriptionKeepsOneSlot(t *testing.T) {
	svc, mock := newTestDeviceService(t)
	now := svc.now()
	ident := Identity{ID: "same-device-1234", Name: "Phone", Platform: "ios", Explicit: true}
	for i := 0; i < 2; i++ {
		mock.ExpectBegin()
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT id FROM user WHERE id = ? FOR UPDATE`)).WithArgs(int64(7)).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(7)))
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT COALESCE(u.device_limit, p.device_limit, 0) FROM user u LEFT JOIN plan p ON p.id = u.plan_id WHERE u.id = ?`)).WithArgs(int64(7)).
			WillReturnRows(sqlmock.NewRows([]string{"limit"}).AddRow(int64(1)))
		mock.ExpectQuery(`(?s)SELECT id, user_id, name, platform, status, session_id, cooldown_until, logout_at, logout_type, login_at, last_active_at\s+FROM v2_user_devices WHERE user_id = \? AND device_id = \? FOR UPDATE`).
			WithArgs(int64(7), ident.ID).WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "name", "platform", "status", "session_id", "cooldown_until", "logout_at", "logout_type", "login_at", "last_active_at"}).
			AddRow(int64(61), int64(7), "Phone", "ios", int64(StatusOnline), nil, nil, nil, nil, now, now))
		mock.ExpectExec(`UPDATE v2_user_devices SET last_active_at = \? WHERE id = \?`).WithArgs(now, int64(61)).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		decision, err := svc.CheckSubscription(context.Background(), 7, ident, "203.0.113.5", "NextIn/2.0")
		if err != nil {
			t.Fatal(err)
		}
		if decision.Blocked {
			t.Fatalf("known device blocked on request %d", i+1)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
