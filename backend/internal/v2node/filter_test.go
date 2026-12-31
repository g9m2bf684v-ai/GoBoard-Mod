package v2node

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/online"
	"goboard/internal/service"
	"goboard/internal/store"
	storedb "goboard/internal/store/db"
)

func TestAliveFiltersByGroupAndCapsIPs(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	st := &store.Store{Queries: storedb.New(sqlDB), DB: sqlDB}
	tracker := online.NewTracker(func() online.Intervals {
		return online.Intervals{Pull: 60 * time.Second, Push: 60 * time.Second}
	})
	nodes := service.NewNodes(st, &service.SettingsStore{}, tracker, nil, nil)
	svc := New(st, &service.SettingsStore{}, nodes, tracker)
	server := &storedb.Server{ID: 7}
	mock.ExpectQuery(`SELECT DISTINCT m\.group_id`).
		WithArgs(int64(7), int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"group_id"}).AddRow(int64(3)))
	mock.ExpectQuery(`SELECT id, plan_id IN \(SELECT id FROM plan WHERE group_id IN \(\?\)\)`).
		WithArgs(int64(3), sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id", "allowed"}).
			AddRow(int64(1), true).
			AddRow(int64(2), false))
	ips := make([]string, 0, 300)
	for i := 0; i < 300; i++ {
		ips = append(ips, "10.0."+strconv.Itoa(i/250)+"."+strconv.Itoa(i%250+1))
	}
	if err := svc.Alive(context.Background(), server, map[int64][]string{
		1: ips,
		2: {"198.51.100.2"},
	}); err != nil {
		t.Fatal(err)
	}
	counts := tracker.DeviceCounts()
	if counts[1] != 256 {
		t.Fatalf("user 1 devices = %d, want 256", counts[1])
	}
	if _, ok := counts[2]; ok {
		t.Fatal("user outside the node's permission group was stored")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
