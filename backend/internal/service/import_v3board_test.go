package service

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"goboard/internal/billing"
	"goboard/internal/legacy"
)

func writeTestFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadV3BoardEnv(t *testing.T) {
	path := writeTestFile(t, ".env", `APP_NAME=V2Board
REDIS_HOST=10.0.0.5
REDIS_PORT=6380
REDIS_PASSWORD="secret"
REDIS_CACHE_DB=2
REDIS_PREFIX=custom_database_
`)
	env, err := ReadV3BoardEnv(path)
	if err != nil {
		t.Fatal(err)
	}
	if env.RedisAddr != "10.0.0.5:6380" || env.RedisPassword != "secret" || env.LegacySessionDB != 2 {
		t.Fatalf("env = %+v", env)
	}
	if got := env.LegacySessionPrefixes; len(got) != 1 || got[0] != "custom_database_v2board_cache:" {
		t.Fatalf("prefixes = %v", got)
	}
	yaml := env.CompatYAML()
	for _, want := range []string{"v3board_migration: true", "legacy_sessions: true", "legacy_session_db: 2", "custom_database_v2board_cache:"} {
		if !strings.Contains(yaml, want) {
			t.Fatalf("CompatYAML missing %q:\n%s", want, yaml)
		}
	}
	if strings.Contains(yaml, "secret") {
		t.Fatal("CompatYAML must not print the Redis password")
	}
}

func TestReadV3BoardEnvDefaultsFromAppName(t *testing.T) {
	env, err := ReadV3BoardEnv(writeTestFile(t, ".env", "APP_NAME=V3Board\n"))
	if err != nil {
		t.Fatal(err)
	}
	if env.RedisAddr != "127.0.0.1:6379" || env.LegacySessionDB != 1 || env.RedisPassword != "" {
		t.Fatalf("env defaults = %+v", env)
	}
	if got := env.LegacySessionPrefixes[0]; got != "v3board_database_v3board_cache:" {
		t.Fatalf("prefix = %q", got)
	}
	if _, err := ReadV3BoardEnv(writeTestFile(t, ".env", "REDIS_CACHE_DB=not-a-number\n")); err == nil {
		t.Fatal("invalid REDIS_CACHE_DB must be rejected")
	}
}

func TestLoadLegacySettingsJSON(t *testing.T) {
	path := writeTestFile(t, "settings.json", `{
		"v2board": {
			"app_name": "Example",
			"app_url": "https://example.com",
			"server_token": "token-1",
			"email_verify": true,
			"invite_commission": 12,
			"email_whitelist_suffix": ["gmail.com", "qq.com"],
			"null_value": null
		}
	}`)
	got, err := LoadLegacySettingsJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	if got["app_name"] != "Example" || got["server_token"] != "token-1" || got["email_verify"] != "true" ||
		got["invite_commission"] != "12" || got["email_whitelist_suffix"] != `["gmail.com","qq.com"]` {
		t.Fatalf("settings = %#v", got)
	}
	if _, ok := got["null_value"]; ok {
		t.Fatal("null setting should be skipped")
	}
	if _, err := LoadLegacySettingsJSON(writeTestFile(t, "bad.json", `[]`)); err == nil {
		t.Fatal("non-object settings JSON must be rejected")
	}
	if empty, err := LoadLegacySettingsJSON(writeTestFile(t, "empty.json", `{}`)); err != nil || len(empty) != 0 {
		t.Fatalf("empty object settings = %#v, %v", empty, err)
	}
}

func openOrderSource(t *testing.T) *legacy.Source {
	t.Helper()
	path := filepath.Join(t.TempDir(), "orders.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE v2_order (id INTEGER, payment_id INTEGER, coupon_id INTEGER, coupon_discount INTEGER);
		INSERT INTO v2_order VALUES (1, 9, 0, 0), (2, 0, 0, 0), (3, 0, 7, 0), (4, 0, 0, 0);`); err != nil {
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

func TestLegacyOrderApprovalSource(t *testing.T) {
	source := openOrderSource(t)
	var got []any
	err := source.Each(context.Background(), "v2_order", nil, func(row legacy.Row) error {
		switch row.Int("id") {
		case 1:
			got = append(got, legacyOrderApprovalSource(row, billing.OrderCompleted, 100, 0, 0))
		case 2:
			got = append(got, legacyOrderApprovalSource(row, billing.OrderCompleted, 0, 100, 0))
		case 3:
			got = append(got, legacyOrderApprovalSource(row, billing.OrderCompleted, 0, 0, 0))
		case 4:
			got = append(got, legacyOrderApprovalSource(row, billing.OrderCancelled, 100, 0, 0))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []any{string(ApprovalPayment), string(ApprovalBalance), string(ApprovalFreeCoupon), nil}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("approval source[%d] = %#v, want %#v", i, got[i], want[i])
		}
	}
}

func TestWeekPriceIsSupported(t *testing.T) {
	if got, ok := legacyPeriod("week_price"); !ok || got != billing.Weekly {
		t.Fatalf("legacyPeriod(week_price) = %v, %v", got, ok)
	}
	// legacyPrices 的列映射包含周付，迁移后 plan.prices 中应有 weekly。
	path := filepath.Join(t.TempDir(), "plan.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE v2_plan (id INTEGER, group_id INTEGER, transfer_enable INTEGER,
		week_price INTEGER, month_price INTEGER, quarter_price INTEGER, half_year_price INTEGER, year_price INTEGER,
		two_year_price INTEGER, three_year_price INTEGER, onetime_price INTEGER, reset_price INTEGER);
		INSERT INTO v2_plan VALUES (1, 1, 100, 250, 900, 2500, 4800, 9000, 0, 0, 0, 0);`); err != nil {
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
	var prices billing.Prices
	if err := source.Each(context.Background(), "v2_plan", []string{"group_id", "transfer_enable"}, func(row legacy.Row) error {
		var err error
		prices, err = legacyPrices(row)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if prices[billing.Weekly] != 250 || prices[billing.Monthly] != 900 {
		t.Fatalf("prices = %v", prices)
	}
}
