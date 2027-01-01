package service

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"goboard/internal/legacy"
)

func TestLegacyDeviceStatus(t *testing.T) {
	cases := map[int]int{1: 1, 2: 2, 3: 3, 4: 4, 0: 2, -1: 3, 5: 2}
	for in, want := range cases {
		if got := legacyDeviceStatus(in); got != want {
			t.Fatalf("legacyDeviceStatus(%d) = %d, want %d", in, got, want)
		}
	}
}

func TestLegacyDeviceTime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "devices.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE dev (id INTEGER, t_sec INTEGER, t_ms INTEGER, t_dt TEXT);
		INSERT INTO dev VALUES (1, 1700000000, 1700000000000, '2026-01-01 00:00:00');`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	source, err := legacy.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	var sec, ms, dt *time.Time
	if err := source.Each(context.Background(), "dev", nil, func(row legacy.Row) error {
		sec = legacyDeviceTime(row, "t_sec")
		ms = legacyDeviceTime(row, "t_ms")
		dt = legacyDeviceTime(row, "t_dt")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if sec == nil || sec.Unix() != 1700000000 {
		t.Fatalf("sec = %v", sec)
	}
	if ms == nil || ms.Unix() != 1700000000 {
		t.Fatalf("ms = %v", ms)
	}
	// DATETIME của old panel được hiểu theo UTC+8.
	if dt == nil || !dt.Equal(time.Date(2025, 12, 31, 16, 0, 0, 0, time.UTC)) {
		t.Fatalf("dt = %v", dt)
	}
}
