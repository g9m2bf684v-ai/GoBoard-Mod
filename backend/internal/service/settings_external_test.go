package service

import "testing"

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
