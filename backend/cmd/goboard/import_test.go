package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"goboard/internal/config"
	"goboard/internal/service"
)

func TestSameMySQLDatabaseGuard(t *testing.T) {
	target, err := config.ParseDSN("target:pass@tcp(127.0.0.1:3306)/goboard")
	if err != nil {
		t.Fatal(err)
	}
	if !sameMySQLDatabase("source:pass@tcp(127.0.0.1:3306)/goboard", target) {
		t.Fatal("same host/db must be detected")
	}
	if sameMySQLDatabase("source:pass@tcp(127.0.0.1:3306)/v3board", target) {
		t.Fatal("different database must not be treated as target")
	}
	path := filepath.Join(t.TempDir(), "source.sqlite")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if sameMySQLDatabase(path, target) {
		t.Fatal("SQLite source must not be compared with MySQL target")
	}
}

func TestSourceLabelHidesPassword(t *testing.T) {
	label := sourceLabel("source:super-secret@tcp(127.0.0.1:3306)/v3board")
	if strings.Contains(label, "super-secret") || strings.Contains(label, "source") {
		t.Fatalf("source label leaked credentials/user: %q", label)
	}
	if !strings.Contains(label, "v3board") {
		t.Fatalf("source label should contain DB name: %q", label)
	}
}

func TestImportedDevicesCount(t *testing.T) {
	report := &service.ImportReport{Counts: []service.ImportCount{{Name: "设备", Imported: 2}, {Name: "用户", Imported: 3}}}
	if got := importedDevices(report); got != 2 {
		t.Fatalf("importedDevices = %d, want 2", got)
	}
	if got := importedDevices(&service.ImportReport{}); got != 0 {
		t.Fatalf("importedDevices(empty) = %d, want 0", got)
	}
}
