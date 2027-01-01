package service

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"goboard/internal/legacy"
)

func TestLegacySettingValueDecodesJSONStrings(t *testing.T) {
	cases := map[string]string{
		`Xboard Old`:          `Xboard Old`,
		`"Xboard Old"`:        `Xboard Old`,
		`["one","two"]`:       `["one","two"]`,
		`"[\"one\",\"two\"]"`: `["one","two"]`,
		`true`:                `true`,
		`12`:                  `12`,
		`{`:                   `{`,
	}
	for input, want := range cases {
		if got := legacySettingValue(input); got != want {
			t.Errorf("legacySettingValue(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestReadConfigFromXboardSettingsWithoutID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE v2_settings (name TEXT, value TEXT);
		INSERT INTO v2_settings VALUES
		 ('app_name', '"Xboard Old"'),
		 ('server_token', '"xboard-node-key"'),
		 ('email_verify', '"1"'),
		 ('email_whitelist_suffix', '["gmail.com","qq.com"]');`); err != nil {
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
	run := &importRun{ctx: context.Background(), source: source, report: &ImportReport{}}
	if err := run.readConfig(); err != nil {
		t.Fatal(err)
	}
	if run.config["app_name"] != "Xboard Old" || run.config["server_token"] != "xboard-node-key" ||
		run.config["email_verify"] != "1" || run.config["email_whitelist_suffix"] != `["gmail.com","qq.com"]` {
		t.Fatalf("config = %#v", run.config)
	}
}
