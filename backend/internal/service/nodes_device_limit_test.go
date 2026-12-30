package service

import (
	"context"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/node"
	"goboard/internal/store"
	"goboard/internal/store/db"
	storedb "goboard/internal/store/db"
)

func TestLoadUsersUsesEffectiveDeviceLimit(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	settings := &SettingsStore{}
	settings.current.Store(&Settings{Server: ServerSettings{DisableNodeDeviceLimit: false}})
	nodes := &Nodes{store: &store.Store{Queries: storedb.New(sqlDB), DB: sqlDB}, settings: settings}

	mock.ExpectQuery(`(?s)SELECT u\.id, u\.uuid, COALESCE\(u\.speed_limit, 0\), COALESCE\(u\.device_limit, p\.device_limit, 0\).*LEFT JOIN plan p ON p\.id = u\.plan_id`).
		WithArgs(int64(3)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "uuid", "speed_limit", "device_limit"}).
			AddRow(int64(1), "uuid-1", int64(0), int64(5)).
			AddRow(int64(2), "uuid-2", int64(0), int64(0)))
	p, err := nodes.loadUsers(context.Background(), &db.Server{ID: 5, Protocol: node.VMess}, []int64{3})
	if err != nil {
		t.Fatal(err)
	}
	body := string(p.Body)
	if !strings.Contains(body, `{"id":1,"uuid":"uuid-1","speed_limit":0,"device_limit":5}`) ||
		!strings.Contains(body, `{"id":2,"uuid":"uuid-2","speed_limit":0,"device_limit":0}`) {
		t.Fatalf("payload = %s", body)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
