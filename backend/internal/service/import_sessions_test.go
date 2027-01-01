package service

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"goboard/internal/compat"
	"goboard/internal/legacy"
)

func TestLoadLegacySessionsJSONArrayAndLines(t *testing.T) {
	path := writeTestFile(t, "sessions.json", `[
		{"key":"p:USER_SESSIONS_1","user_id":1,"raw_php_serialize":"a:1:{s:4:\"g-01\";a:1:{s:2:\"ip\";s:7:\"1.2.3.4\";}}","ttl_ms":-1},
		{"key":"p:USER_SESSIONS_2","user_id":2,"raw_php_serialize":"a:1:{s:4:\"g-02\";a:1:{s:2:\"ip\";s:7:\"5.6.7.8\";}}","ttl_ms":1000}
	]`)
	got, err := LoadLegacySessionsJSON(path)
	if err != nil || len(got) != 2 || got[0].UserID != 1 || got[0].TTLms != -1 {
		t.Fatalf("array sessions = %#v, %v", got, err)
	}
	lines := writeTestFile(t, "sessions.jsonl", `{"key":"p:USER_SESSIONS_1","user_id":1,"raw_php_serialize":"a:1:{s:4:\"g-01\";a:1:{s:2:\"ip\";s:7:\"1.2.3.4\";}}","ttl_ms":1000}
{"key":"p:USER_SESSIONS_2","user_id":2,"raw_php_serialize":"a:1:{s:4:\"g-02\";a:1:{s:2:\"ip\";s:7:\"5.6.7.8\";}}","ttl_ms":1000}
`)
	if got, err = LoadLegacySessionsJSON(lines); err != nil || len(got) != 2 {
		t.Fatalf("JSON Lines sessions = %#v, %v", got, err)
	}
	if got, err := LoadLegacySessionsJSON(writeTestFile(t, "empty-array.json", "[]")); err != nil || len(got) != 0 || got == nil {
		t.Fatalf("explicit empty sessions array = %#v, %v", got, err)
	}
	for _, bad := range []string{"", `{"key":"x"}` + "\n" + "oops", `"just-a-string"`} {
		if _, err := LoadLegacySessionsJSON(writeTestFile(t, "bad.json", bad)); err == nil {
			t.Fatalf("bad sessions.json %q was accepted", bad)
		}
	}
}

func TestLegacySessionHelpers(t *testing.T) {
	if got := legacySessionTTL(-1); got != legacySessionDefaultTTL {
		t.Fatalf("ttl(-1) = %v", got)
	}
	if got := legacySessionTTL(-2); got != 0 {
		t.Fatalf("ttl(-2) = %v", got)
	}
	if got := legacySessionTTL(1500); got != 1500*time.Millisecond {
		t.Fatalf("ttl(1500) = %v", got)
	}
	if got := legacySessionTTL(legacySessionMaxTTL.Milliseconds() + 1); got != legacySessionMaxTTL {
		t.Fatalf("ttl(max) = %v", got)
	}
	if !legacyGUIDValid("0f8c0e3c-1111-2222-3333-444455556666") || legacyGUIDValid("") || legacyGUIDValid("bad guid") {
		t.Fatal("GUID validation is incorrect")
	}
	if id, ok := legacyKeyUserID("p:USER_SESSIONS_42"); !ok || id != 42 {
		t.Fatalf("legacyKeyUserID = %d, %v", id, ok)
	}
	if _, ok := legacyKeyUserID("p:USER_SESSIONS_x"); ok {
		t.Fatal("non-numeric key suffix must fail")
	}
	entries := []compat.ExportedSession{
		{Key: "p:USER_SESSIONS_1", RawPHPSerialize: `a:1:{s:4:"g-01";a:1:{s:2:"ip";s:7:"1.2.3.4";}}`},
		{Key: "p:USER_SESSIONS_2", RawPHPSerialize: `broken`},
	}
	if keys, sessions := LegacySessionStats(entries); keys != 2 || sessions != 1 {
		t.Fatalf("LegacySessionStats = %d keys, %d sessions", keys, sessions)
	}
}

func TestValidateLegacyImportDuplicateEmailPolicy(t *testing.T) {
	source := seedValidationDB(t, `
INSERT INTO v2_user (id, email, password, uuid, token, transfer_enable, expired_at) VALUES (3, ' A@example.com ', 'hash', 'uuid-3', 'token-3', 0, 0);
`)
	got, err := ValidateLegacyImportWithOptions(context.Background(), source, LegacyImportOptions{DuplicateEmails: DuplicateEmailError})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(got.Issues, "\n"), "v2_user.email") {
		t.Fatalf("issues = %v", got.Issues)
	}
	// Close and reopen because the helper's validation transaction is read-only.
	source = seedValidationDB(t, `
INSERT INTO v2_user (id, email, password, uuid, token, transfer_enable, expired_at) VALUES (3, ' A@example.com ', 'hash', 'uuid-3', 'token-3', 0, 0);
`)
	got, err = ValidateLegacyImportWithOptions(context.Background(), source, LegacyImportOptions{DuplicateEmails: DuplicateEmailRename})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Issues) != 0 || !strings.Contains(strings.Join(got.Warnings, "\n"), "v2_user.email") {
		t.Fatalf("rename policy issues=%v warnings=%v", got.Issues, got.Warnings)
	}
}

func TestLegacyUniqueEmail(t *testing.T) {
	taken := map[string]bool{"a@example.com": true}
	got, err := legacyUniqueEmail("a@example.com", 7, taken)
	if err != nil || got != "a+7@example.com" {
		t.Fatalf("renamed = %q, %v", got, err)
	}
	taken[got] = true
	next, err := legacyUniqueEmail("a@example.com", 7, taken)
	if err != nil || next == got || next != "a+7-1@example.com" {
		t.Fatalf("second renamed = %q, %v", next, err)
	}
}

func TestLegacyIDsAndInviterAliases(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ids.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE t (id INTEGER, group_id TEXT, invite_user_id INTEGER, inviter_id INTEGER);
		INSERT INTO t VALUES (1, '[1,2]', 0, 9), (2, '1,3', 4, 0), (3, '5', 0, 0);`); err != nil {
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
	got := map[int64][]int64{}
	if err := source.Each(context.Background(), "t", nil, func(row legacy.Row) error {
		got[row.Int("id")] = legacyIDs(row, "group_id")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(got[1]) != 2 || got[1][0] != 1 || got[1][1] != 2 || len(got[2]) != 2 || got[3][0] != 5 {
		t.Fatalf("legacyIDs = %#v", got)
	}
}

func TestSessionJSONRejectsEmptyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadLegacySessionsJSON(path); err == nil {
		t.Fatal("empty sessions.json must be rejected")
	}
}
