package store

import (
	"io/fs"
	"strings"
	"testing"
)

// Phase-3 migrations must stay single-statement so GoBoard's alreadyApplied retry
// can recover a crash between DDL execution and version recording.
func TestPhase3MigrationsAreSingleStatement(t *testing.T) {
	files, err := fs.Glob(migrations, "migrations/0006[7-9]_*.sql")
	if err != nil {
		t.Fatal(err)
	}
	more, err := fs.Glob(migrations, "migrations/0007[0-1]_*.sql")
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, more...)
	later, err := fs.Glob(migrations, "migrations/00079_*.sql")
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, later...)
	latest, err := fs.Glob(migrations, "migrations/00080_*.sql")
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, latest...)
	ddns, err := fs.Glob(migrations, "migrations/0008[1-2]_*.sql")
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, ddns...)
	if len(files) != 9 {
		t.Fatalf("phase-3 migrations = %d, want 9: %v", len(files), files)
	}
	for _, name := range files {
		raw, err := migrations.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		up, _, _ := strings.Cut(string(raw), "-- +goose Down")
		n := 0
		for line := range strings.Lines(up) {
			if strings.HasSuffix(strings.TrimSpace(line), ";") {
				n++
			}
		}
		if n != 1 {
			t.Fatalf("%s has %d statements in Up, want 1", name, n)
		}
	}
}
