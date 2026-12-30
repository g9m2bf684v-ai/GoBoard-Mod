package v2node

import (
	"context"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/node"
	"goboard/internal/store"
	"goboard/internal/store/db"
	storedb "goboard/internal/store/db"
)

func TestUsersReturnsEffectiveDeviceLimit(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	st := &store.Store{Queries: storedb.New(sqlDB), DB: sqlDB}
	svc := &Service{store: st, settings: fakeSettings{s: testSettings()}}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT DISTINCT m.group_id`)).
		WithArgs(int64(5), int64(5)).
		WillReturnRows(sqlmock.NewRows([]string{"group_id"}).AddRow(int64(3)))
	mock.ExpectQuery(`(?s)SELECT u\.id, u\.uuid, COALESCE\(u\.speed_limit, 0\), COALESCE\(u\.device_limit, p\.device_limit, 0\).*LEFT JOIN plan p ON p\.id = u\.plan_id`).
		WithArgs(int64(3)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "uuid", "speed_limit", "device_limit"}).
			AddRow(int64(1), "uuid-1", int64(0), int64(5)).
			AddRow(int64(2), "uuid-2", int64(0), int64(0)))
	users, err := svc.Users(context.Background(), &db.Server{ID: 5, Protocol: node.VMess})
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 2 || users[0].DeviceLimit != 5 || users[1].DeviceLimit != 0 {
		t.Fatalf("users = %+v", users)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestParseAliveIPsCapsPerUserList(t *testing.T) {
	raw := make([]string, 0, 300)
	for i := 0; i < 300; i++ {
		raw = append(raw, "10.0."+strconv.Itoa(i/250)+"."+strconv.Itoa(i%250+1))
	}
	ips := parseAliveIPs(raw)
	if len(ips) != maxAliveIPsPerUser {
		t.Fatalf("parsed %d IPs, want %d", len(ips), maxAliveIPsPerUser)
	}
}

func TestNormalizeMachineInputNormalizesWarnLevel(t *testing.T) {
	in, err := normalizeMachineInput(MachineInput{Name: "machine", LogLevel: "warn"})
	if err != nil {
		t.Fatal(err)
	}
	if in.LogLevel != "warning" {
		t.Fatalf("log level = %q, want warning", in.LogLevel)
	}
}

func TestUsersCacheReusesListWithinTTL(t *testing.T) {
	svc, mock := mockService(t)
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return now }
	groupQuery := regexp.QuoteMeta(`SELECT DISTINCT m.group_id`)
	userQuery := `(?s)SELECT u\.id, u\.uuid, COALESCE\(u\.speed_limit, 0\), COALESCE\(u\.device_limit, p\.device_limit, 0\).*LEFT JOIN plan p ON p\.id = u\.plan_id`
	rows := func() *sqlmock.Rows {
		return sqlmock.NewRows([]string{"id", "uuid", "speed_limit", "device_limit"}).
			AddRow(int64(1), "uuid-1", int64(0), int64(5))
	}
	mock.ExpectQuery(groupQuery).WithArgs(int64(5), int64(5)).
		WillReturnRows(sqlmock.NewRows([]string{"group_id"}).AddRow(int64(3)))
	mock.ExpectQuery(userQuery).WithArgs(int64(3)).WillReturnRows(rows())
	mock.ExpectQuery(groupQuery).WithArgs(int64(5), int64(5)).
		WillReturnRows(sqlmock.NewRows([]string{"group_id"}).AddRow(int64(3)))
	server := &db.Server{ID: 5, Protocol: node.VMess}
	for i := 0; i < 2; i++ {
		users, err := svc.Users(context.Background(), server)
		if err != nil {
			t.Fatal(err)
		}
		if len(users) != 1 || users[0].DeviceLimit != 5 {
			t.Fatalf("users = %+v", users)
		}
	}
	now = now.Add(v2nodeUsersCacheTTL + time.Second)
	mock.ExpectQuery(groupQuery).WithArgs(int64(5), int64(5)).
		WillReturnRows(sqlmock.NewRows([]string{"group_id"}).AddRow(int64(3)))
	mock.ExpectQuery(userQuery).WithArgs(int64(3)).WillReturnRows(rows())
	if _, err := svc.Users(context.Background(), server); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
