package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"goboard/internal/config"
	"goboard/internal/service"
)

func TestWriteUnmappedExternalReport(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "reports", "unmapped_external_nodes.json")
	want := []service.UnmappedExternalNode{{ID: 7, Name: "legacy", Reason: "unsupported", RawConfig: `{"protocol":"x"}`}}
	got, err := writeUnmappedExternalReport(path, &legacyPrepared{}, want)
	if err != nil {
		t.Fatal(err)
	}
	if got != path {
		t.Fatalf("path = %q, want %q", got, path)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o, want 600", info.Mode().Perm())
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		Count int                            `json:"count"`
		Nodes []service.UnmappedExternalNode `json:"nodes"`
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	if report.Count != 1 || len(report.Nodes) != 1 || report.Nodes[0].ID != 7 {
		t.Fatalf("report = %+v", report)
	}
}

func TestUnmappedReportPathAndPrefixFormatting(t *testing.T) {
	cfg := &config.Config{BackupDir: "/var/lib/goboard/backups"}
	got := unmappedReportPath(cfg, legacyImportOptions{})
	if got != filepath.Join(cfg.BackupDir, "import-reports", "unmapped_external_nodes.json") {
		t.Fatalf("default path = %q", got)
	}
	if got := unmappedReportPath(cfg, legacyImportOptions{unmappedOut: "/tmp/x.json"}); got != "/tmp/x.json" {
		t.Fatalf("override path = %q", got)
	}
	if got := yamlPrefixes([]string{"a:", "b:"}); !strings.Contains(got, `"a:"`) || !strings.Contains(got, `"b:"`) {
		t.Fatalf("yamlPrefixes = %q", got)
	}
}

func TestStringListFlag(t *testing.T) {
	var value stringListFlag
	if err := value.Set("a:,b"); err != nil {
		t.Fatal(err)
	}
	if err := value.Set("c"); err != nil {
		t.Fatal(err)
	}
	if value.String() != "a:,b,c" || len(value) != 3 {
		t.Fatalf("value = %#v (%s)", []string(value), value.String())
	}
}
