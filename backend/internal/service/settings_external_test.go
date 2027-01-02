package service

import (
	"context"
	"encoding/json"
	"reflect"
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
	valid := ClientSettings{
		ClientOnlyMode: true,
		Downloads: []ClientDownload{{
			Platform: "ios", Name: "App", Description: "  App Store  ", URL: "https://example.com/app",
			Icon: "/uploads/logo_" + strings.Repeat("a", 64) + ".png", UseSiteLogo: false,
		}},
		DownloadTitle: "  Test  ", DownloadSubtitle: "  Subtitle  ",
		OrderClientUA: "Clash=clash-verge",
	}
	if err := valid.normalize(); err != nil {
		t.Fatal(err)
	}
	if !valid.Downloads[0].IsEnabled() || valid.Downloads[0].Enabled == nil {
		t.Fatal("download should default to enabled")
	}
	if valid.Downloads[0].Description != "App Store" || valid.DownloadTitle != "Test" || valid.DownloadSubtitle != "Subtitle" {
		t.Fatalf("normalized client settings = %+v", valid)
	}
	if err := (&ClientSettings{Downloads: []ClientDownload{{Platform: "ios", Name: "App", URL: "javascript:alert(1)"}}}).normalize(); err == nil {
		t.Fatal("javascript download URL accepted")
	}
	if err := (&ClientSettings{Downloads: []ClientDownload{{Platform: "ios", Name: "App", URL: "https://example.com/app", Icon: "http://example.com/icon.png"}}}).normalize(); err == nil {
		t.Fatal("http icon accepted")
	}
	if err := (&ClientSettings{Downloads: []ClientDownload{{Platform: "ios", Name: "App", Description: strings.Repeat("x", 121)}}}).normalize(); err == nil {
		t.Fatal("long client description accepted")
	}
	if err := (&ClientSettings{OrderClientUA: "missing separator"}).normalize(); err == nil {
		t.Fatal("invalid client UA rule accepted")
	}
}

func TestClientDownloadPublicFilters(t *testing.T) {
	s := defaultSettings()
	s.Client.Downloads = []ClientDownload{
		{ID: "ios", Platform: "ios", Order: 1, Name: "Disabled", URL: "https://example.com/ios", Enabled: boolPtr(false)},
		{ID: "android", Platform: "android", Order: 2, Name: "Empty", URL: ""},
		{ID: "macos", Platform: "macos", Order: 3, Name: "Unsafe", URL: "javascript:alert(1)"},
		{ID: "windows", Platform: "windows", Order: 4, Name: "Valid", URL: "https://example.com/windows"},
		{ID: "windows-2", Platform: "windows", Order: 2, Name: "Valid First", URL: "https://example.com/windows-first"},
	}
	got := s.PublicClientDownloads()
	if len(got) != 2 || got[0].Platform != "windows" || got[0].Name != "Valid First" || got[1].Name != "Valid" {
		t.Fatalf("public clients = %+v", got)
	}
}

func TestClientDownloadSeedWhenEmpty(t *testing.T) {
	loaded, err := loadSettings(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Client.Downloads) != 0 {
		t.Fatalf("empty DB should not persist seeded downloads: %+v", loaded.Client.Downloads)
	}
	effective := loaded.EffectiveClientDownloads()
	if len(effective) != 4 {
		t.Fatalf("effective seeded downloads = %+v", effective)
	}
	want := []struct{ platform, name, subtitle string }{
		{"ios", "iOS (Nextin)", "App Store · iPhone & iPad"},
		{"android", "Android", "APK · Android"},
		{"macos", "macOS", "DMG · macOS"},
		{"windows", "Windows", "EXE · Windows"},
	}
	for i, item := range effective {
		if item.Platform != want[i].platform || item.Name != want[i].name || item.Subtitle != want[i].subtitle || item.Order != i+1 {
			t.Fatalf("seeded item %d = %+v", i, item)
		}
		if item.TutorialTitle["en"] == "" || item.TutorialHTML["en"] == "" || len(item.TutorialTitle) != 8 || len(item.TutorialHTML) != 8 {
			t.Fatalf("seeded tutorial %d = %+v", i, item)
		}
		if !strings.Contains(item.TutorialHTML["zh-CN"], "guide-steps") || !strings.Contains(item.TutorialHTML["en"], "step-note") {
			t.Fatalf("seeded tutorial html %d is missing sample classes", i)
		}
		if !item.TutorialConfigured {
			t.Fatalf("seeded tutorial %d should be configured", i)
		}
	}
	if effective[0].TutorialTitle["zh-CN"] != "在 iPhone 和 iPad 上安装" || effective[3].TutorialTitle["vi"] != "Cài đặt trên Windows" {
		t.Fatalf("localized tutorial titles = %+v", effective)
	}
	if !strings.Contains(effective[3].TutorialHTML["en"], "Server list empty after switching servers") || !strings.Contains(effective[3].TutorialHTML["en"], "step-note") {
		t.Fatal("Windows troubleshooting tutorial HTML is missing")
	}
	if !strings.Contains(effective[0].TutorialHTML["en"], `class="nextin-banner"`) {
		t.Fatal("iOS tutorial HTML is missing the Nextin banner")
	}
	// Empty current language must fall back to en, then zh-CN.
	fallback := effective[1]
	fallback.TutorialTitle["ja"] = ""
	fallback.TutorialHTML["ja"] = ""
	title, html := fallback.TutorialForLanguage("ja")
	if title != fallback.TutorialTitle["en"] || html != fallback.TutorialHTML["en"] {
		t.Fatalf("fallback = %q / %q", title, html)
	}
	fallback.TutorialTitle["en"] = ""
	fallback.TutorialHTML["en"] = ""
	title, html = fallback.TutorialForLanguage("ja")
	if title != fallback.TutorialTitle["zh-CN"] || html != fallback.TutorialHTML["zh-CN"] {
		t.Fatalf("fallback to zh-CN = %q / %q", title, html)
	}
	public := loaded.PublicClientDownloads()
	if len(public) != 4 || public[0].Platform != "ios" || public[3].Platform != "windows" {
		t.Fatalf("public seeded downloads = %+v", public)
	}
}

func TestDefaultClientDownloadsHaveAllTutorialLanguagesAndFallback(t *testing.T) {
	platforms := map[string]bool{"ios": false, "android": false, "macos": false, "windows": false}
	for _, item := range DefaultClientDownloads() {
		platforms[item.Platform] = true
		for _, language := range clientTutorialLanguages {
			if strings.TrimSpace(item.TutorialTitle[language]) == "" || strings.TrimSpace(item.TutorialHTML[language]) == "" {
				t.Fatalf("missing tutorial %s/%s", item.Platform, language)
			}
			title, html := item.TutorialForLanguage(language)
			if title == "" || html == "" {
				t.Fatalf("tutorial resolver failed %s/%s", item.Platform, language)
			}
		}
		fallback := item
		fallback.TutorialTitle["fa"] = ""
		fallback.TutorialHTML["fa"] = ""
		title, html := fallback.TutorialForLanguage("fa")
		if title != item.TutorialTitle["en"] || html != item.TutorialHTML["en"] {
			t.Fatalf("%s fa fallback = %q / %q", item.Platform, title, html)
		}
		fallback.TutorialTitle["en"] = ""
		fallback.TutorialHTML["en"] = ""
		title, html = fallback.TutorialForLanguage("fa")
		if title != item.TutorialTitle["zh-CN"] || html != item.TutorialHTML["zh-CN"] {
			t.Fatalf("%s fa fallback to zh-CN = %q / %q", item.Platform, title, html)
		}
	}
	for platform, found := range platforms {
		if !found {
			t.Fatalf("default platform %s missing", platform)
		}
	}
}

func TestClientDownloadAdminOverrideStopsSeeding(t *testing.T) {
	loaded, err := loadSettings([]storedb.Setting{
		{Name: "client", Value: []byte(`{"downloads_configured":true,"downloads":[],"downloads_enabled":true}`)},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := loaded.EffectiveClientDownloads(); len(got) != 0 {
		t.Fatalf("explicitly cleared downloads got seeded: %+v", got)
	}
	custom, err := loadSettings([]storedb.Setting{
		{Name: "client", Value: []byte(`{"downloads_configured":true,"downloads":[{"id":"custom","platform":"android","order":3,"name":"My Android","subtitle":"My APK","url":"https://example.com/app.apk","enabled":true}]}`)},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := custom.EffectiveClientDownloads()
	if len(got) != 1 || got[0].Name != "My Android" || got[0].Platform != "android" || got[0].Order != 3 {
		t.Fatalf("saved custom downloads were overwritten: %+v", got)
	}
}

func TestDefaultClientDownloadsNormalize(t *testing.T) {
	s := ClientSettings{Downloads: DefaultClientDownloads()}
	if err := s.normalize(); err != nil {
		t.Fatal(err)
	}
	if !s.DownloadsConfigured || len(s.Downloads) != 4 {
		t.Fatalf("normalized defaults = %+v", s)
	}
	for _, d := range s.Downloads {
		if d.ID == "" || d.Subtitle == "" || d.Order == 0 || d.TutorialTitle["zh-CN"] == "" || d.TutorialHTML["zh-CN"] == "" || !d.TutorialConfigured {
			t.Fatalf("default missing fields: %+v", d)
		}
	}
}

func TestClientTutorialBackfillsEmptyHTMLWhenConfigured(t *testing.T) {
	raw := `{"downloads":[`
	raw += `{"id":"ios","platform":"ios","order":1,"name":"iOS","url":"https://example.com/ios","tutorial_configured":true,"tutorial_title":{"zh-CN":"自定义标题"},"tutorial_html":{}},`
	raw += `{"id":"android","platform":"android","order":2,"name":"Android","url":"https://example.com/android","tutorial_configured":true,"tutorial_html":{"zh-CN":"","vi":"","en":""}},`
	raw += `{"id":"macos","platform":"macos","order":3,"name":"macOS","url":"https://example.com/macos","tutorial_configured":true,"tutorial_html":null},`
	raw += `{"id":"windows","platform":"windows","order":4,"name":"Windows","url":"https://example.com/windows","tutorial_configured":true,"tutorial_html":{"en":"<div class=\"custom\">my guide</div>"}}`
	raw += `]}`
	loaded, err := loadSettings([]storedb.Setting{{Name: "client", Value: []byte(raw)}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range loaded.EffectiveClientDownloads() {
		if len(entry.TutorialHTML) != 8 {
			t.Fatalf("%s tutorial language count = %d", entry.Platform, len(entry.TutorialHTML))
		}
		for language, html := range entry.TutorialHTML {
			if strings.TrimSpace(html) == "" {
				t.Fatalf("%s/%s tutorial HTML was not backfilled", entry.Platform, language)
			}
		}
		if entry.Platform != "windows" && (!strings.Contains(entry.TutorialHTML["zh-CN"], "guide-steps") || !strings.Contains(entry.TutorialHTML["en"], "guide-steps")) {
			t.Fatalf("%s tutorial was not backfilled from defaults", entry.Platform)
		}
		if entry.Platform == "windows" && entry.TutorialHTML["en"] != `<div class="custom">my guide</div>` {
			t.Fatalf("custom Windows HTML was overwritten: %q", entry.TutorialHTML["en"])
		}
	}
	ios := loaded.EffectiveClientDownloads()[0]
	if ios.TutorialTitle["zh-CN"] != "自定义标题" || ios.TutorialTitle["en"] != "Install on iPhone & iPad" {
		t.Fatalf("titles = %+v", ios.TutorialTitle)
	}
}

func TestClientDownloadLegacyGuideMigratesToHTML(t *testing.T) {
	loaded, err := loadSettings([]storedb.Setting{{
		Name:  "client",
		Value: []byte(`{"downloads":[{"id":"windows","platform":"windows","order":1,"name":"Windows","subtitle":"EXE · Windows","url":"https://example.com/vpn.exe","enabled":true,"guide":{"title":{"zh":"旧教程","vi":"Hướng dẫn cũ","en":"Old guide"},"intro":{"zh":"旧简介","vi":"Giới thiệu cũ","en":"Old intro"},"steps":[{"title":{"zh":"旧步骤","vi":"Bước cũ","en":"Old step"},"desc":{"zh":"旧描述","vi":"Mô tả cũ","en":"Old desc"},"note":{"zh":"旧备注","vi":"Ghi chú cũ","en":"Old note"}}]}}]}`),
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	entry := loaded.Client.Downloads[0]
	if entry.TutorialConfigured {
		t.Fatal("legacy entry should be migrated on read, not marked configured")
	}
	if entry.TutorialTitle["zh-CN"] != "旧教程" || entry.TutorialTitle["en"] != "Old guide" {
		t.Fatalf("legacy tutorial titles = %+v", entry.TutorialTitle)
	}
	if !strings.Contains(entry.TutorialHTML["zh-CN"], "旧步骤") || !strings.Contains(entry.TutorialHTML["zh-CN"], "step-note") {
		t.Fatalf("legacy zh tutorial HTML = %q", entry.TutorialHTML["zh-CN"])
	}
	if !strings.Contains(entry.TutorialHTML["en"], "Old step") || !strings.Contains(entry.TutorialHTML["en"], "Old note") {
		t.Fatalf("legacy en tutorial HTML = %q", entry.TutorialHTML["en"])
	}
	// The five new languages are seeded from the default sample for the platform.
	if entry.TutorialHTML["ja"] == "" || entry.TutorialTitle["ja"] == "" {
		t.Fatal("legacy migration did not seed the remaining languages")
	}
}

func TestClientGuideEmptyNoteRoundTrip(t *testing.T) {
	s := ClientSettings{Downloads: []ClientDownload{{
		ID: "ios", Platform: "ios", Name: "iOS", URL: "https://example.com/ios",
		Guide: ClientDownloadGuide{
			Steps: []ClientDownloadGuideStep{{
				Title: ClientDownloadGuideText{"zh": "标题"},
				Desc:  ClientDownloadGuideText{"zh": "描述"},
				Note:  ClientDownloadGuideText{"zh": "", "vi": "", "en": ""},
			}},
		},
	}}}
	if err := s.normalize(); err != nil {
		t.Fatal(err)
	}
	if s.Downloads[0].Guide.Steps[0].Note != nil {
		t.Fatal("empty guide note should be nil after normalize")
	}
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var loaded ClientSettings
	if err := json.Unmarshal(raw, &loaded); err != nil {
		t.Fatal(err)
	}
	loaded.applyDownloadDefaults()
	if !reflect.DeepEqual(s.Downloads, loaded.Downloads) {
		t.Fatalf("normalized downloads differ after save/load: %+v / %+v", s.Downloads, loaded.Downloads)
	}
}

func TestClientTutorialValidation(t *testing.T) {
	base := ClientDownload{ID: "ios", Platform: "ios", Name: "iOS", URL: "https://example.com/ios", TutorialConfigured: true}
	badLang := base
	badLang.TutorialTitle = ClientDownloadGuideText{"zh": "only three-letter legacy key"}
	if err := (&ClientSettings{Downloads: []ClientDownload{badLang}}).normalize(); err == nil {
		t.Fatal("non-tutorial language key accepted")
	}
	tooLong := base
	tooLong.TutorialTitle = ClientDownloadGuideText{"en": strings.Repeat("x", 201)}
	if err := (&ClientSettings{Downloads: []ClientDownload{tooLong}}).normalize(); err == nil {
		t.Fatal("long tutorial title accepted")
	}
	ok := base
	ok.TutorialTitle = ClientDownloadGuideText{"en": "Install"}
	ok.TutorialHTML = ClientDownloadGuideText{"en": "<div class=\"step-note\">safe</div>"}
	if err := (&ClientSettings{Downloads: []ClientDownload{ok}}).normalize(); err != nil {
		t.Fatal(err)
	}
}

func TestClientDownloadGuideValidation(t *testing.T) {
	base := ClientDownload{ID: "ios", Platform: "ios", Name: "iOS", URL: "https://example.com/ios"}
	badLang := base
	badLang.Guide = ClientDownloadGuide{Title: ClientDownloadGuideText{"fr": "Installer"}}
	if err := (&ClientSettings{Downloads: []ClientDownload{badLang}}).normalize(); err == nil {
		t.Fatal("unsupported guide language accepted")
	}
	tooMany := base
	for i := 0; i < 21; i++ {
		tooMany.Guide.Steps = append(tooMany.Guide.Steps, ClientDownloadGuideStep{})
	}
	if err := (&ClientSettings{Downloads: []ClientDownload{tooMany}}).normalize(); err == nil {
		t.Fatal("too many guide steps accepted")
	}
}

func TestClientDownloadsBackwardCompatibility(t *testing.T) {
	loaded, err := loadSettings([]storedb.Setting{
		{Name: "app", Value: []byte(`{"windows_download_url":"https://example.com/windows.exe","macos_download_url":"https://example.com/app.dmg","android_download_url":"https://example.com/app.apk"}`)},
		{Name: "client", Value: []byte(`{"client_only_mode":false,"downloads":[{"platform":"ios","name":"Nextin","url":"https://example.com/nextin"}],"order_client_ua":""}`)},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.Client.DownloadsEnabled || !loaded.Client.DownloadPageEnabled || !loaded.Client.DownloadLoginEnabled || !loaded.Client.DownloadRegisterEnabled {
		t.Fatalf("legacy client defaults = %+v", loaded.Client)
	}
	if len(loaded.Client.Downloads) != 1 {
		t.Fatalf("old client downloads should stay in the client group: %+v", loaded.Client.Downloads)
	}
	if loaded.Client.Downloads[0].Enabled == nil || !*loaded.Client.Downloads[0].Enabled {
		t.Fatalf("legacy download not enabled: %+v", loaded.Client.Downloads[0])
	}
	public := loaded.PublicClientDownloads()
	if len(public) != 4 {
		t.Fatalf("public legacy downloads = %+v", public)
	}

	empty, err := loadSettings([]storedb.Setting{{Name: "client", Value: []byte(`{"downloads":null}`)}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if empty.Client.Downloads == nil || len(empty.Client.Downloads) != 0 {
		t.Fatalf("null downloads should become an empty list: %+v", empty.Client.Downloads)
	}
}

func TestUpdateClientDownloadSettings(t *testing.T) {
	st, mock := newTestStore(t)
	mock.ExpectQuery(`SELECT name, value, updated_at FROM setting`).
		WillReturnRows(sqlmock.NewRows([]string{"name", "value", "updated_at"}))
	settings, err := NewSettingsStore(context.Background(), st)
	if err != nil {
		t.Fatal(err)
	}
	raw := json.RawMessage(`{
		"client_only_mode": false,
		"downloads_enabled": false,
		"download_page_enabled": true,
		"download_title": "Get the app",
		"download_subtitle": "For every device",
		"download_login_enabled": false,
		"download_register_enabled": false,
		"downloads": [
			{"platform":"ios","name":"iOS (Nextin)","description":"App Store · iPhone & iPad","url":"https://example.com/nextin","icon":"/uploads/logo_` + strings.Repeat("b", 64) + `.png","use_site_logo":false,"enabled":true},
			{"platform":"android","name":"Android","url":"https://example.com/android.apk","use_site_logo":true,"enabled":false}
		],
		"order_client_ua": ""
	}`)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT name, value, updated_at FROM setting FOR UPDATE`).
		WillReturnRows(sqlmock.NewRows([]string{"name", "value", "updated_at"}))
	mock.ExpectExec(`INSERT INTO setting`).WithArgs("client", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	if err := settings.Update(context.Background(), "client", raw); err != nil {
		t.Fatal(err)
	}
	got := settings.Get().Client
	if !got.DownloadsConfigured {
		t.Fatal("saving the client group must mark downloads as configured")
	}
	if got.DownloadsEnabled || !got.DownloadPageEnabled || got.DownloadTitle != "Get the app" || got.DownloadLoginEnabled || got.DownloadRegisterEnabled {
		t.Fatalf("saved client settings = %+v", got)
	}
	if len(got.Downloads) != 2 || !got.Downloads[0].IsEnabled() || got.Downloads[1].IsEnabled() {
		t.Fatalf("saved downloads = %+v", got.Downloads)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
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

func TestCrispOldDatabaseFallback(t *testing.T) {
	loaded, err := loadSettings(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Crisp.CrispEnabled || loaded.Crisp.CrispWebsiteID != "" {
		t.Fatalf("missing crisp group = %+v", loaded.Crisp)
	}
	loaded, err = loadSettings([]storedb.Setting{{Name: "crisp", Value: []byte(`{}`)}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Crisp.CrispEnabled || loaded.Crisp.CrispWebsiteID != "" {
		t.Fatalf("empty crisp row = %+v", loaded.Crisp)
	}
}

func TestCrispWebsiteIDValidation(t *testing.T) {
	valid := CrispSettings{CrispEnabled: true, CrispWebsiteID: "  123e4567-e89b-12d3-a456-426614174000  "}
	if err := valid.normalize(); err != nil {
		t.Fatal(err)
	}
	if valid.CrispWebsiteID != "123e4567-e89b-12d3-a456-426614174000" {
		t.Fatalf("trimmed website id = %q", valid.CrispWebsiteID)
	}
	if got := valid.PublicWebsiteID(); got != valid.CrispWebsiteID {
		t.Fatalf("public website id = %q", got)
	}
	for _, websiteID := range []string{"bad", "", "123e4567-e89b-12d3-a456-42661417400", "123e4567e89b12d3a456426614174000", "123e4567-e89b-12d3-a456-426614174000-extra"} {
		invalid := CrispSettings{CrispEnabled: true, CrispWebsiteID: websiteID}
		if err := invalid.normalize(); err == nil {
			t.Fatalf("invalid enabled website id %q accepted", websiteID)
		}
	}
	disabled := CrispSettings{CrispEnabled: false, CrispWebsiteID: "not-a-uuid"}
	if err := disabled.normalize(); err != nil {
		t.Fatalf("disabled website id should be allowed: %v", err)
	}
	if got := disabled.PublicWebsiteID(); got != "" {
		t.Fatalf("disabled public website id = %q", got)
	}
}

func TestAppearanceEzSeasonNormalize(t *testing.T) {
	for _, season := range []string{"default", "auto", "spring", "summer", "autumn", "winter", " SPring ", "SUMmer"} {
		a := AppearanceSettings{ThemeColor: "#4F46E5", DefaultColorMode: "system", EzSeason: season, EzSeasonEffect: true}
		if err := a.normalize(); err != nil {
			t.Fatalf("valid season %q rejected: %v", season, err)
		}
		want := strings.ToLower(strings.TrimSpace(season))
		if a.EzSeason != want || !a.EzSeasonEffect {
			t.Fatalf("season %q normalized to %+v", season, a)
		}
	}
	for _, season := range []string{"monsoon", "springx", "winter!"} {
		a := AppearanceSettings{ThemeColor: "#4F46E5", DefaultColorMode: "system", EzSeason: season}
		if err := a.normalize(); err == nil {
			t.Fatalf("garbage season %q accepted", season)
		}
	}
}

func TestAppearanceEzSeasonOldDBFallback(t *testing.T) {
	loaded, err := loadSettings([]storedb.Setting{{Name: "appearance", Value: []byte(`{"theme_id":"ez-goboard"}`)}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Appearance.EzSeason != EzSeasonDefault || loaded.Appearance.EzSeasonEffect {
		t.Fatalf("old DB season fallback = %+v", loaded.Appearance)
	}
	for _, raw := range []string{`{"ez_season":""}`, `{"ez_season":"garbage"}`} {
		loaded, err := loadSettings([]storedb.Setting{{Name: "appearance", Value: []byte(raw)}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if loaded.Appearance.EzSeason != EzSeasonDefault {
			t.Fatalf("invalid stored season %q became %q", raw, loaded.Appearance.EzSeason)
		}
	}
	loaded, err = loadSettings([]storedb.Setting{{Name: "appearance", Value: []byte(`{"ez_season":"spring","ez_season_effect":true}`)}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Appearance.EzSeason != EzSeasonSpring || !loaded.Appearance.EzSeasonEffect {
		t.Fatalf("stored season = %+v", loaded.Appearance)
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
