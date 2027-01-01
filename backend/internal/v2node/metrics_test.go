package v2node

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/online"
	"goboard/internal/service"
	"goboard/internal/store"
)

func TestReportMetricsUpdatesTrackerStatus(t *testing.T) {
	tracker := online.NewTracker(func() online.Intervals {
		return online.Intervals{Pull: time.Minute, Push: time.Minute}
	})
	svc := &Service{tracker: tracker}
	if err := svc.ReportMetrics(context.Background(), 7, &Metrics{
		CPU: 150, MemUsed: 100, MemTotal: 200, DiskUsed: 10, DiskTotal: 20, Uptime: 30,
	}); err != nil {
		t.Fatal(err)
	}
	info := tracker.Server(7)
	if info.Status == nil {
		t.Fatal("metrics were not recorded in the tracker")
	}
	if info.Status.CPU != 100 || info.Status.MemUsed != 100 || info.Status.MemTotal != 200 ||
		info.Status.DiskUsed != 10 || info.Status.DiskTotal != 20 || info.Status.Uptime != 30 {
		t.Fatalf("status = %+v", info.Status)
	}
	if err := svc.ReportMetrics(context.Background(), 7, &Metrics{CPU: -5}); err != nil {
		t.Fatal(err)
	}
	if got := tracker.Server(7).Status.CPU; got != 0 {
		t.Fatalf("negative CPU = %v", got)
	}
	// Nil metrics and an empty ID are no-ops.
	if err := svc.ReportMetrics(context.Background(), 0, &Metrics{CPU: 10}); err != nil {
		t.Fatal(err)
	}
	if err := svc.ReportMetrics(context.Background(), 7, nil); err != nil {
		t.Fatal(err)
	}
}

func TestReportMetricsRecordsLoads(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	tracker := online.NewTracker(func() online.Intervals {
		return online.Intervals{Pull: time.Minute, Push: time.Minute}
	})
	loads := service.NewLoads(&store.Store{DB: sqlDB})
	svc := &Service{tracker: tracker, loads: loads}
	if err := svc.ReportMetrics(context.Background(), 7, &Metrics{
		CPU: 12.5, MemUsed: 100, MemTotal: 200, DiskUsed: 10, DiskTotal: 20, Uptime: 30,
	}); err != nil {
		t.Fatal(err)
	}
	mock.ExpectExec(`INSERT INTO server_load`).
		WithArgs(sqlmock.AnyArg(), int64(7), 12.5, 50.0, nil, 50.0).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := loads.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
