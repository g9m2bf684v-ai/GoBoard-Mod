package legacytheme

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTheme(t *testing.T, dir, id, manifest string) {
	t.Helper()
	themeDir := filepath.Join(dir, id)
	if err := os.MkdirAll(filepath.Join(themeDir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "theme.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "index.html"), []byte(`<!doctype html><html><head><title></title></head><body></body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "assets", "app.js"), []byte("console.log('legacy')"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestManagerLoadsThemesAndValidatesConfig(t *testing.T) {
	root := t.TempDir()
	writeTheme(t, root, "alpha", `{
		"name":"Alpha","description":"legacy","version":"1.0.0",
		"configs":[
			{"label":"颜色","field_name":"color","field_type":"select","select_options":{"blue":"蓝","green":"绿"},"default_value":"blue"},
			{"label":"自定义","field_name":"custom_html","field_type":"textarea"}
		]}`)
	m, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	list := m.List()
	if len(list) != 1 || list[0].ID != "alpha" || list[0].Name != "Alpha" || len(list[0].Fields) != 2 {
		t.Fatalf("themes = %+v", list)
	}
	theme, err := m.Get("alpha")
	if err != nil {
		t.Fatal(err)
	}
	cfg := theme.Config(map[string]any{"color": "green", "custom_html": "<b>x</b>"})
	if cfg["color"] != "green" || cfg["custom_html"] != "<b>x</b>" {
		t.Fatalf("config = %+v", cfg)
	}
	// Invalid saved values fall back to the manifest default.
	cfg = theme.Config(map[string]any{"color": "red"})
	if cfg["color"] != "blue" {
		t.Fatalf("invalid select did not fall back: %+v", cfg)
	}
	valid, err := theme.ValidateConfig(map[string]any{"color": "green", "unknown": "ignored"})
	if err != nil {
		t.Fatal(err)
	}
	if valid["color"] != "green" || len(valid) != 1 {
		t.Fatalf("validated = %+v", valid)
	}
	if _, err := theme.ValidateConfig(map[string]any{"color": "red"}); err == nil {
		t.Fatal("invalid select option must fail")
	}
}

func TestManagerFileBoundariesAndMissingDirectory(t *testing.T) {
	root := t.TempDir()
	writeTheme(t, root, "alpha", `{"name":"Alpha","configs":[]}`)
	m, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	theme, err := m.Get("alpha")
	if err != nil {
		t.Fatal(err)
	}
	if file, _, err := theme.Open("assets/app.js"); err != nil {
		t.Fatal(err)
	} else {
		_ = file.Close()
	}
	for _, name := range []string{"theme.json", "index.html", "../alpha/theme.json", ".hidden", "assets/missing.js"} {
		if _, _, err := theme.Open(name); err == nil {
			t.Errorf("Open(%q) must be rejected", name)
		}
	}
	if _, err := m.Get("missing"); err == nil {
		t.Fatal("missing theme must not resolve")
	}
	empty, err := New(filepath.Join(t.TempDir(), "does-not-exist"))
	if err != nil || len(empty.List()) != 0 {
		t.Fatalf("missing theme dir = %v, %v", empty, err)
	}
}

func TestManagerSkipsInvalidManifest(t *testing.T) {
	root := t.TempDir()
	writeTheme(t, root, "bad", `{"name":"Bad","configs":[{"field_name":"x","field_type":"select","select_options":{}}]}`)
	m, err := New(root)
	if err != nil {
		t.Fatalf("a bad optional theme must not fail startup: %v", err)
	}
	if len(m.List()) != 0 {
		t.Fatalf("invalid theme was loaded: %+v", m.List())
	}
}
