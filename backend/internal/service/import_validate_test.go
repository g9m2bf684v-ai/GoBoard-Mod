package service

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"goboard/internal/legacy"
)

func seedValidationDB(t *testing.T, extra string) *legacy.Source {
	t.Helper()
	path := filepath.Join(t.TempDir(), "v3board.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	schema := `
CREATE TABLE v2_server_group (id INTEGER PRIMARY KEY, name TEXT);
CREATE TABLE v2_plan (id INTEGER PRIMARY KEY, group_id INTEGER, name TEXT, transfer_enable INTEGER, week_price INTEGER, month_price INTEGER);
CREATE TABLE v2_user (id INTEGER PRIMARY KEY, email TEXT, password TEXT, uuid TEXT, token TEXT, transfer_enable INTEGER, expired_at INTEGER, is_staff INTEGER, is_admin INTEGER);
CREATE TABLE v2_coupon (id INTEGER PRIMARY KEY, code TEXT, type INTEGER, value INTEGER, limit_period TEXT);
CREATE TABLE v2_order (id INTEGER PRIMARY KEY, trade_no TEXT, user_id INTEGER, plan_id INTEGER, period TEXT, status INTEGER, total_amount INTEGER, payment_id INTEGER, coupon_id INTEGER, coupon_discount INTEGER, balance_amount INTEGER);
CREATE TABLE v2_commission_log (id INTEGER PRIMARY KEY, trade_no TEXT, get_amount INTEGER);
CREATE TABLE v2_invite_code (id INTEGER PRIMARY KEY, code TEXT, status INTEGER);
CREATE TABLE v2_ticket (id INTEGER PRIMARY KEY, subject TEXT, level INTEGER, status INTEGER);
CREATE TABLE v2_ticket_message (id INTEGER PRIMARY KEY, ticket_id INTEGER);
CREATE TABLE v2_notice (id INTEGER PRIMARY KEY, title TEXT, content TEXT);
CREATE TABLE v2_knowledge (id INTEGER PRIMARY KEY, language TEXT, category TEXT, title TEXT, body TEXT);
CREATE TABLE v2_server_vmess (id INTEGER PRIMARY KEY, name TEXT, host TEXT, port INTEGER, server_port INTEGER, rate INTEGER);
INSERT INTO v2_server_group VALUES (1, 'default');
INSERT INTO v2_plan VALUES (1, 1, 'month', 1073741824, 250, 900);
INSERT INTO v2_user VALUES (1, 'a@example.com', 'hash', 'uuid-1', 'token-1', 1073741824, 0, 0, 0),
  (2, 'b@example.com', 'hash', 'uuid-2', 'token-2', 1073741824, 0, 1, 0);
INSERT INTO v2_order VALUES (1, 'ORDER-1', 1, 1, 'month_price', 3, 900, 1, 0, 0, 0),
  (2, 'ORDER-2', 1, 1, 'week_price', 1, 250, 0, 0, 0, 0);
INSERT INTO v2_commission_log VALUES (1, 'ORDER-1', 100);
INSERT INTO v2_invite_code VALUES (1, 'INVITE-1', 0);
INSERT INTO v2_ticket (id, subject, level, status) VALUES (1, 'ticket', 1, 0);
INSERT INTO v2_ticket_message VALUES (1, 1);
INSERT INTO v2_notice VALUES (1, 'notice', 'content');
INSERT INTO v2_knowledge VALUES (1, 'zh-CN', 'cat', 'title', 'body');
INSERT INTO v2_server_vmess VALUES (1, 'node', 'host.example.com', 443, 443, 100);
` + extra
	if _, err := db.Exec(schema); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	source, err := legacy.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = source.Close() })
	return source
}

func TestValidateLegacyImportValid(t *testing.T) {
	got, err := ValidateLegacyImport(context.Background(), seedValidationDB(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Issues) != 0 {
		t.Fatalf("issues = %v", got.Issues)
	}
	counts := map[string]int{}
	for _, c := range got.Counts {
		counts[c.Name] = c.Read
	}
	if counts["v2_user"] != 2 || counts["v2_order"] != 2 || counts["v2_server_vmess"] != 1 {
		t.Fatalf("counts = %#v", counts)
	}
	if len(got.Warnings) != 0 {
		t.Fatalf("warnings = %v", got.Warnings)
	}
}

func TestValidateLegacyImportReportsDuplicatesAndMissingColumns(t *testing.T) {
	source := seedValidationDB(t, `
INSERT INTO v2_user (id, email, password, uuid, token, transfer_enable, expired_at) VALUES (3, 'A@example.com', 'hash', 'uuid-3', 'token-3', 0, 0);
INSERT INTO v2_order VALUES (3, 'ORDER-1', 1, 1, 'month_price', 3, 900, 1, 0, 0, 0);
`)
	got, err := ValidateLegacyImport(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Issues) == 0 || !strings.Contains(strings.Join(got.Issues, "\n"), "v2_order.trade_no") {
		t.Fatalf("issues = %v", got.Issues)
	}
	if !strings.Contains(strings.Join(got.Warnings, "\n"), "v2_user.email") {
		t.Fatalf("warnings = %v", got.Warnings)
	}

	// 缺少必需列时不允许继续（只报告，不写库）。
	path := filepath.Join(t.TempDir(), "bad.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE v2_user (id INTEGER, email TEXT);`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	bad, err := legacy.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer bad.Close()
	got, err = ValidateLegacyImport(context.Background(), bad)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(got.Issues, "\n"), "v2_user 缺少必需列") {
		t.Fatalf("issues = %v", got.Issues)
	}
}
