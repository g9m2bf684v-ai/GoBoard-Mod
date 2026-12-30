package store

import (
	"io/fs"
	"strings"
	"testing"
)

// The external-node migrations are part of the same crash-safe migration path:
// each file must contain exactly one DDL statement.
func TestExternalNodeMigrationsAreSingleStatement(t *testing.T) {
	files, err := fs.Glob(migrations, "migrations/0007[2-5]_*.sql")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 4 {
		t.Fatalf("external-node migrations = %d, want 4: %v", len(files), files)
	}
	for _, name := range files {
		raw, err := migrations.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if n := upStatements(string(raw)); n != 1 {
			t.Fatalf("%s has %d statements in Up, want 1", name, n)
		}
	}
	if raw, err := migrations.ReadFile("migrations/00072_server_external.sql"); err != nil {
		t.Fatal(err)
	} else if strings.Contains(string(raw), "`show`") || strings.Contains(string(raw), " show ") {
		t.Fatal("v2_server_external must not use the reserved column name show")
	}
}
