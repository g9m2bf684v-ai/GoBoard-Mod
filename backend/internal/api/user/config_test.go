package user

import (
	"testing"

	"goboard/internal/service"
)

func TestPublicConfigOnlyExposesValidClientDownloads(t *testing.T) {
	enabled, disabled := true, false
	s := &service.Settings{}
	s.Client.DownloadsEnabled = true
	s.Client.DownloadPageEnabled = true
	s.Client.DownloadTitle = "Get the app"
	s.Client.DownloadSubtitle = "For every device"
	s.Client.DownloadLoginEnabled = true
	s.Client.DownloadRegisterEnabled = false
	s.Client.Downloads = []service.ClientDownload{
		{Platform: "ios", Name: "Nextin", URL: "https://example.com/nextin", Enabled: &enabled},
		{Platform: "android", Name: "Hidden", URL: "https://example.com/android", Enabled: &disabled},
		{Platform: "windows", Name: "Empty", URL: "", Enabled: &enabled},
		{Platform: "macos", Name: "Unsafe", URL: "javascript:alert(1)", Enabled: &enabled},
	}

	s.Crisp = service.CrispSettings{CrispEnabled: true, CrispWebsiteID: "not-a-uuid"}
	out := PublicConfig(s).(config)
	if out.CrispEnabled || out.CrispWebsiteID != "" {
		t.Fatalf("invalid crisp config leaked: %+v", out)
	}
	s.Crisp = service.CrispSettings{CrispEnabled: false, CrispWebsiteID: "123e4567-e89b-12d3-a456-426614174000"}
	out = PublicConfig(s).(config)
	if out.CrispEnabled || out.CrispWebsiteID != "" {
		t.Fatalf("disabled crisp config leaked: %+v", out)
	}
	s.Crisp = service.CrispSettings{CrispEnabled: true, CrispWebsiteID: "123e4567-e89b-12d3-a456-426614174000"}
	out = PublicConfig(s).(config)
	if !out.CrispEnabled || out.CrispWebsiteID != "123e4567-e89b-12d3-a456-426614174000" {
		t.Fatalf("valid crisp config = %+v", out)
	}
	s.Appearance.ThemeID = service.ThemeEZGoBoard
	s.Appearance.EzSeason = "garbage"
	out = PublicConfig(s).(config)
	if out.Appearance.EzSeason != service.EzSeasonDefault || out.Appearance.EzSeasonEffect {
		t.Fatalf("season fallback = %+v", out.Appearance)
	}
	s.Appearance.EzSeason = "summer"
	s.Appearance.EzSeasonEffect = true
	out = PublicConfig(s).(config)
	if out.Appearance.EzSeason != service.EzSeasonSummer || !out.Appearance.EzSeasonEffect {
		t.Fatalf("season public config = %+v", out.Appearance)
	}
	if len(out.Clients) != 1 || out.Clients[0].Platform != "ios" {
		t.Fatalf("clients = %+v", out.Clients)
	}
	if !out.DownloadsEnabled || !out.DownloadPageEnabled || out.DownloadTitle != "Get the app" ||
		out.DownloadSubtitle != "For every device" || !out.DownloadLoginEnabled || out.DownloadRegisterEnabled {
		t.Fatalf("download config = %+v", out)
	}
}
