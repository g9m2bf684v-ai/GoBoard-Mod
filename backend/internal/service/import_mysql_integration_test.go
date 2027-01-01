package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"strings"
	"testing"
	"time"

	"goboard/internal/compat"
	"goboard/internal/config"
	"goboard/internal/store"
)

// These tests need a disposable MySQL database and an account that can create
// databases named goboard_import_it_*. They are skipped in the normal unit-test
// run; set GOBOARD_IMPORT_TEST_ADMIN_DSN to a disposable admin DSN.
func integrationTarget(t *testing.T) (*store.Store, *store.Store) {
	t.Helper()
	raw := strings.TrimSpace(os.Getenv("GOBOARD_IMPORT_TEST_ADMIN_DSN"))
	if raw == "" {
		t.Skip("GOBOARD_IMPORT_TEST_ADMIN_DSN is not set")
	}
	adminCfg, err := config.ParseDSN(raw)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	adminStore, err := store.Connect(adminCfg, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := adminStore.DB.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	random := make([]byte, 5)
	if _, err := rand.Read(random); err != nil {
		t.Fatal(err)
	}
	name := "goboard_import_it_" + hex.EncodeToString(random)
	if _, err := adminStore.DB.ExecContext(ctx, "CREATE DATABASE `"+name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = adminStore.DB.Exec("DROP DATABASE IF EXISTS `" + name + "`")
		_ = adminStore.DB.Close()
	})
	target := adminCfg.Clone()
	target.DBName = name
	s, err := store.Open(ctx, target, 4)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.DB.Close() })
	return s, adminStore
}

func TestImporterRollsBackDuplicateEmailMySQL(t *testing.T) {
	s, _ := integrationTarget(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	settings, err := NewSettingsStore(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	source := seedValidationDB(t, `
INSERT INTO v2_user (id, email, password, uuid, token, transfer_enable, expired_at)
VALUES (3, ' A@example.com ', 'hash', 'uuid-3', 'token-3', 0, 0);
`)
	importer := NewImporter(s, settings)
	if err := importer.SetDuplicateEmailPolicy(DuplicateEmailError); err != nil {
		t.Fatal(err)
	}
	_, err = importer.Run(ctx, source, true)
	if err == nil || !strings.Contains(err.Error(), "邮箱与其他用户重复") {
		t.Fatalf("Run error = %v, want duplicate-email failure", err)
	}
	for _, table := range []string{"user", "plan", "server", "server_group", "orders", "session"} {
		var count int
		if err := s.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM `"+table+"`").Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("%s has %d rows after rollback", table, count)
		}
	}
}

func TestImporterSessionWithoutRedisMySQL(t *testing.T) {
	s, _ := integrationTarget(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	settings, err := NewSettingsStore(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	source := seedValidationDB(t, `
ALTER TABLE v2_order ADD COLUMN type INTEGER; UPDATE v2_order SET type = 1;
ALTER TABLE v2_ticket_message ADD COLUMN user_id INTEGER; UPDATE v2_ticket_message SET user_id = 1;
ALTER TABLE v2_ticket_message ADD COLUMN message TEXT; UPDATE v2_ticket_message SET message = 'hello';
`)
	importer := NewImporter(s, settings)
	importer.SetLegacySessions([]compat.ExportedSession{{
		Key: "p:USER_SESSIONS_1", UserID: 1,
		RawPHPSerialize: `a:1:{s:36:"0f8c0e3c-1111-2222-3333-444455556666";a:1:{s:2:"ip";s:7:"1.2.3.4";}}`,
		TTLms:           3600000,
	}})
	report, err := importer.Run(ctx, source, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, imported := importCountForTest(report, "旧版登录会话"); imported != 1 {
		t.Fatalf("session import count = %d, report=%+v", imported, report.Counts)
	}
	var guid string
	if err := s.DB.QueryRowContext(ctx, "SELECT legacy_guid FROM session WHERE user_id = 1").Scan(&guid); err != nil {
		t.Fatal(err)
	}
	if guid != "0f8c0e3c-1111-2222-3333-444455556666" {
		t.Fatalf("legacy_guid = %q", guid)
	}
}

func importCountForTest(report *ImportReport, name string) (read, imported int) {
	for _, count := range report.Counts {
		if count.Name == name {
			return count.Read, count.Imported
		}
	}
	return 0, 0
}
