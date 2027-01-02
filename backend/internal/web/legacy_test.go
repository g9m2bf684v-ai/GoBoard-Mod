package web

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/legacytheme"
	"goboard/internal/service"
	"goboard/internal/store"
	storedb "goboard/internal/store/db"
)

func legacyThemeForWebTest(t *testing.T) *legacytheme.Manager {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "alpha")
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"name":"Alpha","description":"legacy","version":"1.0.0","configs":[{"label":"颜色","field_name":"color","field_type":"select","select_options":{"blue":"蓝","green":"绿"},"default_value":"blue"},{"label":"自定义","field_name":"custom_html","field_type":"textarea"}]}`
	for name, content := range map[string]string{
		"theme.json":       manifest,
		"index.html":       `<!doctype html><html><head><title></title><script type="module" src="./assets/app.js"></script></head><body><div id="app"></div></body></html>`,
		"assets/app.js":    `console.log('legacy')`,
		"assets/style.css": `body{}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	manager, err := legacytheme.New(root)
	if err != nil {
		t.Fatal(err)
	}
	return manager
}

func webSettingsForTest(t *testing.T, legacyJSON string) *service.SettingsStore {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectQuery(`SELECT name, value, updated_at FROM setting`).
		WillReturnRows(sqlmock.NewRows([]string{"name", "value", "updated_at"}).
			AddRow("legacy_theme", []byte(legacyJSON), time.Now()))
	settings, err := service.NewSettingsStore(context.Background(), &store.Store{Queries: storedb.New(db), DB: db})
	if err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	return settings
}

func pagesForLegacyTest(settings *service.SettingsStore, manager *legacytheme.Manager) *Pages {
	reactIndex := `<!doctype html><html lang="en"><head><title></title><link rel="icon" href="/favicon.ico"><script type="module" src="/assets/index-abc.js"></script></head><body><div id="root"></div></body></html>`
	return &Pages{
		settings:     settings,
		config:       func(*service.Settings) any { return map[string]any{"site": map[string]any{"name": "GoBoard"}} },
		api:          http.NotFoundHandler(),
		user:         fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte(reactIndex)}},
		admin:        fstest.MapFS{},
		legacyThemes: manager,
	}
}

func renderRoot(p *Pages) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	return rec
}

func TestLegacyThemeServesConfiguredThemeWithCSPNonce(t *testing.T) {
	settings := webSettingsForTest(t, `{"enabled":true,"id":"alpha","configs":{"alpha":{"color":"green"}}}`)
	p := pagesForLegacyTest(settings, legacyThemeForWebTest(t))
	rec := renderRoot(p)
	body := rec.Body.String()
	for _, want := range []string{`window.APP_CONFIG=`, `"id":"alpha"`, `"color":"green"`, `"api":"/api/v1/user"`, `script nonce=`} {
		if !strings.Contains(body, want) {
			t.Fatalf("legacy page missing %q:\n%s", want, body)
		}
	}
	if !strings.Contains(rec.Header().Get("Content-Security-Policy"), "'nonce-") {
		t.Fatalf("legacy CSP has no nonce: %s", rec.Header().Get("Content-Security-Policy"))
	}
	if strings.Contains(body, "site-config") {
		t.Fatal("legacy page unexpectedly used the React shell")
	}
}

func TestLegacyThemeFallsBackToReactWhenDisabledOrMissing(t *testing.T) {
	manager := legacyThemeForWebTest(t)
	cases := []struct {
		name string
		json string
	}{
		{"disabled", `{"enabled":false,"id":"alpha","configs":{}}`},
		{"missing", `{"enabled":true,"id":"missing","configs":{}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			settings := webSettingsForTest(t, tc.json)
			rec := renderRoot(pagesForLegacyTest(settings, manager))
			body := rec.Body.String()
			if !strings.Contains(body, `id="site-config"`) || !strings.Contains(body, `src="/assets/index-abc.js"`) {
				t.Fatalf("React fallback not served: %s", body)
			}
			if strings.Contains(body, "window.APP_CONFIG=") {
				t.Fatal("legacy theme served although unavailable")
			}
		})
	}
}

func TestClientOnlyModeFallsBackToReact(t *testing.T) {
	manager := legacyThemeForWebTest(t)
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectQuery(`SELECT name, value, updated_at FROM setting`).
		WillReturnRows(sqlmock.NewRows([]string{"name", "value", "updated_at"}).
			AddRow("legacy_theme", []byte(`{"enabled":true,"id":"alpha","configs":{}}`), time.Now()).
			AddRow("client", []byte(`{"client_only_mode":true,"downloads":[],"order_client_ua":""}`), time.Now()))
	settings, err := service.NewSettingsStore(context.Background(), &store.Store{Queries: storedb.New(db), DB: db})
	if err != nil {
		t.Fatal(err)
	}
	rec := renderRoot(pagesForLegacyTest(settings, manager))
	body := rec.Body.String()
	if !strings.Contains(body, `id="site-config"`) || !strings.Contains(body, `src="/assets/index-abc.js"`) {
		t.Fatalf("React fallback not served in client-only mode: %s", body)
	}
	if strings.Contains(body, "window.APP_CONFIG=") {
		t.Fatal("legacy theme served in client-only mode")
	}
}

func TestDownloadPageSkipsLegacyTheme(t *testing.T) {
	manager := legacyThemeForWebTest(t)
	settings := webSettingsForTest(t, `{"enabled":true,"id":"alpha","configs":{}}`)
	rec := httptest.NewRecorder()
	pagesForLegacyTest(settings, manager).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/download", nil))
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, `id="site-config"`) {
		t.Fatalf("download page did not use the React site: %d %s", rec.Code, body)
	}
	if strings.Contains(body, "window.APP_CONFIG=") {
		t.Fatal("legacy theme served the download page")
	}
}

func TestLegacyThemeServesAssetsAndRejectsManifest(t *testing.T) {
	settings := webSettingsForTest(t, `{"enabled":true,"id":"alpha","configs":{}}`)
	p := pagesForLegacyTest(settings, legacyThemeForWebTest(t))
	asset := httptest.NewRecorder()
	p.ServeHTTP(asset, httptest.NewRequest(http.MethodGet, "/assets/app.js", nil))
	if asset.Code != http.StatusOK || !strings.Contains(asset.Body.String(), "legacy") {
		t.Fatalf("legacy asset = %d %s", asset.Code, asset.Body.String())
	}
	for _, path := range []string{"/theme.json", "/index.html", "/assets/missing.js"} {
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s = %d, want 404", path, rec.Code)
		}
	}
}

func TestLegacyIndexEscapesSiteAndThemeConfig(t *testing.T) {
	manager := legacyThemeForWebTest(t)
	theme, err := manager.Get("alpha")
	if err != nil {
		t.Fatal(err)
	}
	loaded := webSettingsForTest(t, `{"enabled":true,"id":"alpha","configs":{}}`)
	loaded.Get().Site.Name = "<script>alert(1)</script>"
	loaded.Get().LegacyTheme.Configs = map[string]map[string]any{"alpha": {
		"color": "green", "custom_html": "</script><script>alert(2)</script>",
	}}
	body, err := (&Pages{}).legacyIndex(loaded.Get(), theme, "n1")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body, "<script>alert(1)</script>") || strings.Contains(body, "</script><script>alert(2)</script>") {
		t.Fatalf("unsafe theme injection: %s", body)
	}
	if !strings.Contains(body, fmt.Sprintf(`<title>%s</title>`, "&lt;script&gt;alert(1)&lt;/script&gt;")) {
		t.Fatalf("title was not escaped: %s", body)
	}
}
