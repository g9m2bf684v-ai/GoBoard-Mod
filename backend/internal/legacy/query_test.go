package legacy

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func openSourceTestDB(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "source.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE t (id INTEGER PRIMARY KEY, email TEXT, token TEXT);
		INSERT INTO t (id, email, token) VALUES (1, 'A@example.com', 'a'), (2, 'a@example.com', 'b'), (3, 'b@example.com', 'c');`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSourceReadOnlyHelpers(t *testing.T) {
	ctx := context.Background()
	source, err := Open(ctx, openSourceTestDB(t))
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()

	n, err := source.Count(ctx, "t")
	if err != nil || n != 3 {
		t.Fatalf("Count = %d, %v", n, err)
	}
	cols, err := source.Columns(ctx, "t")
	if err != nil || len(cols) != 3 || cols[0] != "id" || cols[1] != "email" || cols[2] != "token" {
		t.Fatalf("Columns = %v, %v", cols, err)
	}
	dup, err := source.CountDuplicates(ctx, "t", "", "LOWER(email)")
	if err != nil || dup != 1 {
		t.Fatalf("CountDuplicates = %d, %v", dup, err)
	}
	if _, err := source.Count(ctx, "bad-name"); err == nil {
		t.Fatal("invalid identifier must be rejected")
	}
}

func TestEachUnorderedHandlesTablesWithoutID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE v2_settings (name TEXT, value TEXT);
		INSERT INTO v2_settings VALUES ('app_name', 'Xboard'), ('server_token', 'key');`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	source, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	got := map[string]string{}
	if err := source.EachUnordered(context.Background(), "v2_settings", []string{"name", "value"}, func(row Row) error {
		got[row.Text("name")] = row.Text("value")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got["app_name"] != "Xboard" || got["server_token"] != "key" {
		t.Fatalf("settings = %#v", got)
	}
}
