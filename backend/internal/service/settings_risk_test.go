package service

import "testing"

func TestRiskDefaults(t *testing.T) {
	s := defaultSettings()
	if !s.Risk.Enabled || s.Risk.BlockStatusCode != 403 {
		t.Fatalf("risk defaults = %+v", s.Risk)
	}
	if s.Risk.LoginScanEnabled {
		t.Fatal("login scan must default off")
	}
	if !s.Risk.AutoBanEnabled || s.Risk.AutoBanThreshold != 5 {
		t.Fatalf("subscription auto-ban defaults = %+v", s.Risk)
	}
	if !s.Telegram.OrderNotifyEnabled {
		t.Fatal("order notification should be on by default when Telegram is enabled")
	}
	if !s.Server.DisableNodeDeviceLimit {
		t.Fatal("node-side device limit should be disabled by default")
	}
}

func TestAppearanceAndPluginDefaults(t *testing.T) {
	s := defaultSettings()
	if s.Appearance.DefaultColorMode != "system" {
		t.Fatalf("default color mode = %q", s.Appearance.DefaultColorMode)
	}
	if s.Plugins.WebhookEnabled || len(s.Plugins.WebhookEvents) != 2 {
		t.Fatalf("plugin defaults = %+v", s.Plugins)
	}
}
