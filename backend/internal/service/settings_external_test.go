package service

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/guard"
)

func TestExternalSettingsNormalize(t *testing.T) {
	cfg := ExternalSettings{}
	if err := cfg.normalize(); err != nil {
		t.Fatal(err)
	}
	if cfg.ScanIntervalSeconds != 60 || cfg.HealthIntervalSeconds != 60 || cfg.TimeoutMillis != 3000 || cfg.MaxConcurrency != 4 {
		t.Fatalf("defaults = %+v", cfg)
	}
	for _, bad := range []ExternalSettings{
		{ScanIntervalSeconds: 30, HealthIntervalSeconds: 60, TimeoutMillis: 3000, MaxConcurrency: 4},
		{ScanIntervalSeconds: 60, HealthIntervalSeconds: 10, TimeoutMillis: 3000, MaxConcurrency: 4},
		{ScanIntervalSeconds: 60, HealthIntervalSeconds: 30, TimeoutMillis: 3000, MaxConcurrency: 4},
		{ScanIntervalSeconds: 60, HealthIntervalSeconds: 60, TimeoutMillis: 100, MaxConcurrency: 4},
		{ScanIntervalSeconds: 60, HealthIntervalSeconds: 60, TimeoutMillis: 3000, MaxConcurrency: 17},
	} {
		if err := bad.normalize(); err == nil {
			t.Errorf("invalid external settings accepted: %+v", bad)
		}
	}
}

func TestLegacyThemeSettingsNormalize(t *testing.T) {
	for _, bad := range []LegacyThemeSettings{
		{Enabled: true},
		{ID: "../bad"},
		{ID: "ok", Configs: map[string]map[string]any{"ok": {"color": 1}}},
	} {
		if err := bad.normalize(); err == nil {
			t.Errorf("invalid legacy theme settings accepted: %+v", bad)
		}
	}
	valid := LegacyThemeSettings{Enabled: true, ID: "alpha", Configs: map[string]map[string]any{"alpha": {"color": "green"}}}
	if err := valid.normalize(); err != nil {
		t.Fatal(err)
	}
}

func TestCleanGuardNodeRefs(t *testing.T) {
	st, mock := newTestStore(t)
	mock.ExpectQuery(`SELECT id, protocol FROM server`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "protocol"}).
			AddRow(int64(1), "vless").AddRow(int64(2), "trojan"))
	mock.ExpectQuery(`SELECT id FROM v2_server_external`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(10)))
	settings := guardSettings{NodeWhitelistRules: []guard.NodeWhitelistRule{
		{UA: "client", Nodes: []guard.NodeRef{
			{Type: "vless", ID: 1},
			{Type: "vless", ID: 9},
			{Type: "trojan", ID: 1},
			{Type: "external", ID: 10},
			{Type: "external", ID: 11},
		}},
	}}
	s := &SettingsStore{store: st}
	if err := s.cleanGuardNodeRefs(context.Background(), &settings); err != nil {
		t.Fatal(err)
	}
	nodes := settings.NodeWhitelistRules[0].Nodes
	if len(nodes) != 2 || nodes[0].Type != "vless" || nodes[0].ID != 1 ||
		nodes[1].Type != "external" || nodes[1].ID != 10 {
		t.Fatalf("cleaned nodes = %+v", nodes)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSubscribeEncryptionSettingsNormalize(t *testing.T) {
	valid := SubscribeSettings{Path: "s", DefaultResetMethod: ResetMonthlyFirst, EncryptionEnabled: true, EncryptionKey: "0123456789abcdef", EncryptionIV: "0123456789abcdef"}
	if err := valid.normalize(); err != nil {
		t.Fatal(err)
	}
	if err := (&SubscribeSettings{Path: "s", DefaultResetMethod: ResetMonthlyFirst, EncryptionEnabled: true, EncryptionKey: "short", EncryptionIV: "0123456789abcdef"}).normalize(); err == nil {
		t.Fatal("short AES key accepted")
	}
	if err := (&SubscribeSettings{Path: "s", DefaultResetMethod: ResetMonthlyFirst, EncryptionEnabled: true, EncryptionKey: "0123456789abcdef", EncryptionIV: "short"}).normalize(); err == nil {
		t.Fatal("short IV accepted")
	}
	if err := (&SubscribeSettings{Path: "s", DefaultResetMethod: ResetMonthlyFirst, EncryptionEnabled: true}).normalize(); err == nil {
		t.Fatal("enabled encryption without key/IV accepted")
	}
}

func TestServerInstallAndAuthFlagsNormalize(t *testing.T) {
	valid := ServerSettings{NodeKey: "0123456789abcdef", PullInterval: 60, PushInterval: 60, InstallScriptURL: "https://example.com/install.sh"}
	if err := valid.normalize(); err != nil {
		t.Fatal(err)
	}
	if err := (&ServerSettings{NodeKey: "0123456789abcdef", PullInterval: 60, PushInterval: 60, InstallScriptURL: "http://example.com/install.sh"}).normalize(); err == nil {
		t.Fatal("http install script accepted")
	}
	legacy := ServerSettings{NodeKey: "0123456789abcdef", PullInterval: 60, PushInterval: 60, InstallScriptURL: "https://example.com/wyx2685/v2node/install.sh"}
	if err := legacy.normalize(); err != nil || legacy.InstallScriptURL != defaultInstallScriptURL {
		t.Fatalf("legacy install URL = %q, %v", legacy.InstallScriptURL, err)
	}
	empty := ServerSettings{NodeKey: "0123456789abcdef", PullInterval: 60, PushInterval: 60}
	if err := empty.normalize(); err != nil || empty.InstallScriptURL != defaultInstallScriptURL {
		t.Fatalf("empty install URL = %q, %v", empty.InstallScriptURL, err)
	}
}

func TestClientSettingsNormalize(t *testing.T) {
	valid := ClientSettings{ClientOnlyMode: true, Downloads: []ClientDownload{{Platform: "ios", Name: "App", URL: "https://example.com/app"}}, OrderClientUA: "Clash=clash-verge"}
	if err := valid.normalize(); err != nil {
		t.Fatal(err)
	}
	if err := (&ClientSettings{Downloads: []ClientDownload{{Platform: "ios", Name: "App", URL: "javascript:alert(1)"}}}).normalize(); err == nil {
		t.Fatal("javascript download URL accepted")
	}
	if err := (&ClientSettings{Downloads: []ClientDownload{{Platform: "ios", Name: "App", URL: "https://example.com/app", Icon: "http://example.com/icon.png"}}}).normalize(); err == nil {
		t.Fatal("http icon accepted")
	}
	if err := (&ClientSettings{OrderClientUA: "missing separator"}).normalize(); err == nil {
		t.Fatal("invalid client UA rule accepted")
	}
}

func TestAdminSessionScopeChanged(t *testing.T) {
	base := defaultSettings()
	same := *base
	path := *base
	path.Safe.AdminPath = "another-admin"
	host := *base
	host.Safe.AdminHost = "admin.example.com"
	if adminSessionScopeChanged(base, &same) {
		t.Fatal("unchanged settings must keep sessions")
	}
	if !adminSessionScopeChanged(base, &path) {
		t.Fatal("AdminPath change must revoke other admin sessions")
	}
	if !adminSessionScopeChanged(base, &host) {
		t.Fatal("AdminHost change must revoke other admin sessions")
	}
}
