package service

import "testing"

func TestSubSiteStaffMountByHostAndPath(t *testing.T) {
	sub := &SubSites{}
	sub.routes.Store(&[]subSiteRoute{{Domain: "dealer.example.com", StaffPath: "dealer01"}})
	if mount, ok := sub.StaffMount("DEALER.EXAMPLE.COM:443", ""); !ok || mount != "/" {
		t.Fatalf("host mount = %q, %v", mount, ok)
	}
	if mount, ok := sub.StaffMount("panel.example.com", "dealer01"); !ok || mount != "/dealer01" {
		t.Fatalf("path mount = %q, %v", mount, ok)
	}
	if mount, ok := sub.StaffMount("dealer.example.com", "dealer01"); !ok || mount != "/dealer01" {
		t.Fatalf("host+path mount = %q, %v", mount, ok)
	}
	if _, ok := sub.StaffMount("panel.example.com", "other"); ok {
		t.Fatal("unknown path must not match")
	}
	if got := normalizeHost("[2001:db8::1]:443"); got != "2001:db8::1" {
		t.Fatalf("normalizeHost = %q", got)
	}
}

func TestPluginSettingsNormalize(t *testing.T) {
	valid := PluginSettings{
		WebhookEnabled: true, WebhookURL: "https://example.com/hook",
		WebhookSecret: "0123456789abcdef", WebhookEvents: []string{"order.created", "order.created"},
	}
	if err := valid.normalize(); err != nil {
		t.Fatal(err)
	}
	if len(valid.WebhookEvents) != 1 || valid.WebhookEvents[0] != "order.created" {
		t.Fatalf("events = %v", valid.WebhookEvents)
	}
	if err := (&PluginSettings{WebhookEnabled: true, WebhookURL: "http://example.com/hook", WebhookSecret: "0123456789abcdef", WebhookEvents: []string{"order.created"}}).normalize(); err == nil {
		t.Fatal("http URL must be rejected")
	}
	if err := (&PluginSettings{WebhookEnabled: true, WebhookURL: "https://example.com/hook", WebhookSecret: "short", WebhookEvents: []string{"order.created"}}).normalize(); err == nil {
		t.Fatal("short secret must be rejected")
	}
	if err := (&PluginSettings{WebhookEnabled: true, WebhookURL: "https://example.com/hook", WebhookSecret: "0123456789abcdef", WebhookEvents: []string{"bad"}}).normalize(); err == nil {
		t.Fatal("unknown event must be rejected")
	}
}

func TestNormalizeSubSiteTargetRejectsDangerousValues(t *testing.T) {
	settings := defaultSettings()
	settings.Safe.AdminHost = "admin.example.com"
	settings.Site.SiteURL = "https://panel.example.com"
	for _, bad := range []string{"", "https://sub.example.com", "127.0.0.1", "admin.example.com", "PANEL.EXAMPLE.COM"} {
		if _, err := normalizeSubSiteDomain(settings, bad); err == nil {
			t.Errorf("domain %q must be rejected", bad)
		}
	}
	if got, err := normalizeSubSiteDomain(settings, "SUB.Example.com"); err != nil || got != "sub.example.com" {
		t.Fatalf("valid domain = %q, %v", got, err)
	}
	for _, bad := range []string{"", "ab", "api", "staff", "dealer/name"} {
		if _, err := normalizeSubSiteStaffPath(settings, bad); err == nil {
			t.Errorf("staff path %q must be rejected", bad)
		}
	}
	if got, err := normalizeSubSiteStaffPath(settings, "/Dealer01/"); err != nil || got != "dealer01" {
		t.Fatalf("valid path = %q, %v", got, err)
	}
}
