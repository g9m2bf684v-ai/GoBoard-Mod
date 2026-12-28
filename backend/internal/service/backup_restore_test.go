package service

import (
	"bytes"
	"compress/gzip"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-sql-driver/mysql"
)

func TestRestoreFeedsDecompressedSQLToMySQLClient(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "received.sql")
	script := filepath.Join(dir, "fake-mysql")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ncat > \"$FAKE_OUT\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_OUT", out)
	dump := filepath.Join(dir, "dump.sql.gz")
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	_, _ = writer.Write([]byte("CREATE TABLE restored (id INT);\n"))
	_ = writer.Close()
	if err := os.WriteFile(dump, compressed.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	backups := &Backups{config: BackupConfig{
		Dir:            dir,
		RestoreProgram: script,
		MySQL:          &mysql.Config{User: "u", Passwd: "p", Net: "tcp", Addr: "127.0.0.1:3306", DBName: "goboard"},
	}}
	if err := backups.Restore(context.Background(), dump); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "CREATE TABLE restored (id INT);\n" {
		t.Fatalf("stdin = %q", got)
	}
}
