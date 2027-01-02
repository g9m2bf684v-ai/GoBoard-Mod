package service

import (
	"context"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/guard"
	storedb "goboard/internal/store/db"
)

func TestExternalSettingsNormalize(t *testing.T) {
	cfg := ExternalSettings{}
	if err := cfg.normalize(); err != nil {
		t.Fatal(err)
	}
	if cfg.ScanIntervalSeconds != 15 || cfg.HealthIntervalSeconds != 15 || cfg.TimeoutMillis != 3000 || cfg.MaxConcurrency != 4 {
		t.Fatalf("defaults = %+v", cfg)
	}
	for _, bad := range []ExternalSettings{
		{ScanIntervalSeconds: 10, HealthIntervalSeconds: 15, TimeoutMillis: 3000, MaxConcurrency: 4},
		{ScanIntervalSeconds: 15, HealthIntervalSeconds: 10, TimeoutMillis: 3000, MaxConcurrency: 4},
		{ScanIntervalSeconds: 15, HealthIntervalSeconds: 14, TimeoutMillis: 3000, MaxConcurrency: 4},
		{ScanIntervalSeconds: 15, HealthIntervalSeconds: 15, TimeoutMillis: 100, MaxConcurrency: 4},
		{ScanIntervalSeconds: 15, HealthIntervalSeconds: 15, TimeoutMillis: 3000, MaxConcurrency: 17},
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

func TestAppearanceThemeAndNextinNormalize(t *testing.T) {
	valid := AppearanceSettings{
		ThemeColor:             "#F97316",
		DefaultColorMode:       "system",
		ThemeID:                ThemeEZGoBoard,
		NextinLoginEnabled:     true,
		NextinSiteIdentifier:   "site_01",
		NextinLoginDeepLink:    "nextin://install-config?siteIdentifier={siteIdentifier}&authData={authData}",
		NextinLoginTitle:       "Đăng nhập nhanh Nextin",
		NextinLoginDescription: "Đăng nhập Nextin không cần nhập mật khẩu",
		NextinLoginButton:      "Đăng nhập",
	}
	if err := valid.normalize(); err != nil {
		t.Fatal(err)
	}
	if valid.ThemeID != ThemeEZGoBoard || valid.NextinSiteIdentifier != "site_01" {
		t.Fatalf("normalized appearance = %+v", valid)
	}

	empty := AppearanceSettings{ThemeColor: "#4F46E5", DefaultColorMode: "system"}
	if err := empty.normalize(); err != nil {
		t.Fatal(err)
	}
	if empty.ThemeID != ThemeClassic || empty.NextinLoginTitle != "" || empty.NextinLoginDescription != "" || empty.NextinLoginButton != "" || empty.NextinLoginDeepLink != defaultNextinLoginDeepLink {
		t.Fatalf("defaults = %+v", empty)
	}
	spaces := AppearanceSettings{ThemeColor: "#4F46E5", DefaultColorMode: "system", NextinLoginTitle: "  ", NextinLoginDescription: "  ", NextinLoginButton: "  ", NextinLoginDeepLink: "  "}
	if err := spaces.normalize(); err != nil {
		t.Fatal(err)
	}
	if spaces.NextinLoginTitle != "" || spaces.NextinLoginDescription != "" || spaces.NextinLoginButton != "" || spaces.NextinLoginDeepLink != defaultNextinLoginDeepLink {
		t.Fatalf("whitespace defaults = %+v", spaces)
	}
	legacy := AppearanceSettings{
		ThemeColor: "#4F46E5", DefaultColorMode: "system",
		NextinLoginTitle: legacyNextinLoginTitle, NextinLoginDescription: legacyNextinLoginDescription,
	}
	if err := legacy.normalize(); err != nil {
		t.Fatal(err)
	}
	if legacy.NextinLoginTitle != "" || legacy.NextinLoginDescription != "" {
		t.Fatalf("legacy defaults not cleared: %+v", legacy)
	}
	loaded, err := loadSettings([]storedb.Setting{{Name: "appearance", Value: []byte(`{"nextin_login_title":"Nextin One-Click Login","nextin_login_description":"Sign in to Nextin from the web without re-entering your password."}`)}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Appearance.NextinLoginTitle != "" || loaded.Appearance.NextinLoginDescription != "" {
		t.Fatalf("legacy defaults not cleared on load: %+v", loaded.Appearance)
	}

	for _, bad := range []AppearanceSettings{
		{ThemeColor: "#4F46E5", DefaultColorMode: "system", ThemeID: "missing"},
		{ThemeColor: "#4F46E5", DefaultColorMode: "system", ThemeID: ThemeEZGoBoard, NextinLoginEnabled: true},
		{ThemeColor: "#4F46E5", DefaultColorMode: "system", ThemeID: ThemeEZGoBoard, NextinLoginEnabled: true, NextinSiteIdentifier: "bad id"},
		{ThemeColor: "#4F46E5", DefaultColorMode: "system", ThemeID: ThemeEZGoBoard, NextinLoginEnabled: true, NextinSiteIdentifier: "ok", NextinLoginDeepLink: "javascript:alert(1)"},
		{ThemeColor: "#4F46E5", DefaultColorMode: "system", ThemeID: ThemeEZGoBoard, NextinLoginEnabled: true, NextinSiteIdentifier: "ok", NextinLoginDeepLink: "https://example.com/login?token=1"},
	} {
		if err := bad.normalize(); err == nil {
			t.Errorf("invalid theme settings accepted: %+v", bad)
		}
	}
}

func TestSiteLogoUploadPathNormalize(t *testing.T) {
	logo := "/uploads/logo_" + strings.Repeat("a", 64) + ".png"
	valid := SiteSettings{Name: "GoBoard", Currency: "CNY", CurrencySymbol: "¥", LogoURL: logo}
	if err := valid.normalize(); err != nil {
		t.Fatal(err)
	}
	if valid.LogoURL != logo {
		t.Fatalf("logo = %q", valid.LogoURL)
	}
	for _, bad := range []string{
		"/uploads/logo_" + strings.Repeat("a", 64) + ".svg",
		"/uploads/../logo_" + strings.Repeat("a", 64) + ".png",
		"/uploads/logo_short.png",
		"http://example.com/logo.png",
	} {
		settings := SiteSettings{Name: "GoBoard", Currency: "CNY", CurrencySymbol: "¥", LogoURL: bad}
		if err := settings.normalize(); err == nil {
			t.Errorf("invalid logo path accepted: %q", bad)
		}
	}
}
