package guard

import "testing"

func TestSettingsNormalizeIDsAndValidation(t *testing.T) {
	cfg := Settings{
		ExternalClashRules: []ExternalClashRule{
			{ID: 0, Enabled: true, URL: "https://example.com/sub", TargetType: "all"},
			{ID: 1, Enabled: false, URL: "https://example.com/other"},
		},
		NodeWhitelistRules: []NodeWhitelistRule{
			{ID: 0, Name: "stash", UA: "Stash", AllNodes: true},
			{ID: 1, Name: "clash", UA: "Clash"},
		},
	}
	if err := cfg.Normalize(); err != nil {
		t.Fatal(err)
	}
	if cfg.ExternalClashRules[0].ID == 0 || cfg.NodeWhitelistRules[0].ID == 0 {
		t.Fatalf("ids not assigned: %+v %+v", cfg.ExternalClashRules, cfg.NodeWhitelistRules)
	}
	cfg.ExternalClashRules[0].FilterRegex = "["
	if err := cfg.Normalize(); err == nil {
		t.Fatal("invalid regex must be rejected")
	}
}

func TestSettingsRejectsOversizedLists(t *testing.T) {
	keywords := make([]string, 101)
	for i := range keywords {
		keywords[i] = "ua-" + string(rune('a'+i%26)) + string(rune('a'+i/26))
	}
	cfg := Settings{ExternalClashRules: []ExternalClashRule{{Enabled: true, URL: "https://example.com/sub", UAWhitelist: keywords}}}
	if err := cfg.Normalize(); err == nil {
		t.Fatal("oversized UA whitelist must be rejected instead of silently truncated")
	}
}
