package service

import "testing"

func TestSubSiteStaffMountRequiresConfiguredPath(t *testing.T) {
	sub := &SubSites{}
	sub.routes.Store(&[]subSiteRoute{
		{StaffID: 7, Domain: "dealer.example.com", StaffPath: "dealer01"},
		{StaffID: 8, Domain: "other.example.com", StaffPath: "dealer02"},
	})
	if mount, ok := sub.StaffMount("DEALER.EXAMPLE.COM:443", ""); ok {
		t.Fatalf("dealer host root must not mount staff: %q", mount)
	}
	if mount, ok := sub.StaffMount("dealer.example.com", "login"); ok {
		t.Fatalf("dealer host /login must not mount staff: %q", mount)
	}
	if mount, ok := sub.StaffMount("dealer.example.com", "dealer02"); ok {
		t.Fatalf("dealer host mounted another dealer path: %q", mount)
	}
	if mount, ok := sub.StaffMount("dealer.example.com", "dealer01"); !ok || mount != "/dealer01" {
		t.Fatalf("host+path mount = %q, %v", mount, ok)
	}
	if mount, ok := sub.StaffMount("DEALER.EXAMPLE.COM.:443", "dealer01"); !ok || mount != "/dealer01" {
		t.Fatalf("trailing-dot host mount = %q, %v", mount, ok)
	}
	if mount, ok := sub.StaffMount("dealer.example.com", "/Dealer01/"); !ok || mount != "/dealer01" {
		t.Fatalf("normalized host+path mount = %q, %v", mount, ok)
	}
	if mount, ok := sub.StaffMount("panel.example.com", "dealer02"); !ok || mount != "/dealer02" {
		t.Fatalf("path mount = %q, %v", mount, ok)
	}
	if _, ok := sub.StaffMount("panel.example.com", "other"); ok {
		t.Fatal("unknown path must not match")
	}
	if got := normalizeHost("[2001:db8::1]:443"); got != "2001:db8::1" {
		t.Fatalf("normalizeHost = %q", got)
	}
}

func TestSubSiteStaffAccessRequiresOwnPath(t *testing.T) {
	sub := &SubSites{}
	sub.routes.Store(&[]subSiteRoute{
		{StaffID: 7, Domain: "dealer.example.com", StaffPath: "dealer01"},
		{StaffID: 8, Domain: "other.example.com", StaffPath: "dealer02"},
	})
	if _, ok := sub.StaffAccess("dealer.example.com", ""); ok {
		t.Fatal("empty path must not be accepted")
	}
	if got, ok := sub.StaffAccess("dealer.example.com", "dealer01"); !ok || got != "dealer01" {
		t.Fatalf("dealer access = %q, %v", got, ok)
	}
	if _, ok := sub.StaffAccess("dealer.example.com", "dealer02"); ok {
		t.Fatal("dealer host must not accept another dealer path")
	}
	if got, ok := sub.StaffAccess("panel.example.com", "dealer01"); !ok || got != "dealer01" {
		t.Fatalf("panel path access = %q, %v", got, ok)
	}
	if _, ok := sub.StaffAccess("panel.example.com", "login"); ok {
		t.Fatal("/login must never be accepted as a staff path")
	}
	if !sub.StaffAccountAccess(7, "dealer.example.com", "dealer01") {
		t.Fatal("owner should access own host and path")
	}
	if sub.StaffAccountAccess(7, "dealer.example.com", "dealer02") {
		t.Fatal("owner must not access another path")
	}
	if sub.StaffAccountAccess(7, "other.example.com", "dealer01") {
		t.Fatal("staff must not use another dealer host")
	}
	if sub.StaffAccountAccess(8, "panel.example.com", "dealer01") {
		t.Fatal("staff must not use another dealer path")
	}
	if !sub.StaffAccountAccess(8, "panel.example.com", "dealer02") {
		t.Fatal("staff should access own path on panel host")
	}
	if got, domain, ok := sub.StaffPathForAccount(7); !ok || got != "dealer01" || domain != "dealer.example.com" {
		t.Fatalf("StaffPathForAccount = %q, %q, %v", got, domain, ok)
	}
}

func TestSubSiteStaffAccessDefaultPathOnlyWithoutSubSites(t *testing.T) {
	sub := &SubSites{}
	if got, ok := sub.StaffAccess("panel.example.com", "staff"); !ok || got != "staff" {
		t.Fatalf("default staff access = %q, %v", got, ok)
	}
	if _, ok := sub.StaffAccess("panel.example.com", "login"); ok {
		t.Fatal("/login must not match the default staff path")
	}
	if !sub.StaffAccountAccess(9, "panel.example.com", "staff") {
		t.Fatal("default built-in path should work without dealer sub-sites")
	}
	if sub.StaffAccountAccess(9, "panel.example.com", "staff2") {
		t.Fatal("non-default path must fail without dealer sub-sites")
	}
}

func TestSubSiteEmptyStaffPathNeverMountsRoot(t *testing.T) {
	sub := &SubSites{}
	sub.routes.Store(&[]subSiteRoute{{StaffID: 1, Domain: "dealer.example.com", StaffPath: ""}})
	if mount, ok := sub.StaffMount("dealer.example.com", ""); ok {
		t.Fatalf("empty staff_path mounted root: %q", mount)
	}
	if mount, ok := sub.StaffMount("dealer.example.com", "staff"); ok {
		t.Fatalf("empty staff_path mounted default: %q", mount)
	}
	if _, ok := sub.StaffAccess("dealer.example.com", "staff"); ok {
		t.Fatal("empty staff_path accepted a request")
	}
	if sub.StaffAccountAccess(1, "dealer.example.com", "staff") {
		t.Fatal("empty staff_path must not authorize its owner")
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
