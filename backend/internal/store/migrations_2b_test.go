package store

import (
	"io/fs"
	"strings"
	"testing"
)

// The target's migration retry logic recognizes a partially applied migration only
// when the Up section is one statement. 2B DDL is therefore split into 00060-00065,
// each with one statement, so a crash between DDL and version recording is recoverable.
func TestPhase2BMigrationsAreSingleStatement(t *testing.T) {
	files, err := fs.Glob(migrations, "migrations/0006[0-6]_*.sql")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 7 {
		t.Fatalf("2B migrations = %d, want 7: %v", len(files), files)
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
