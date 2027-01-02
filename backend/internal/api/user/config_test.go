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

	out := PublicConfig(s).(config)
	if len(out.Clients) != 1 || out.Clients[0].Platform != "ios" {
		t.Fatalf("clients = %+v", out.Clients)
	}
	if !out.DownloadsEnabled || !out.DownloadPageEnabled || out.DownloadTitle != "Get the app" ||
		out.DownloadSubtitle != "For every device" || !out.DownloadLoginEnabled || out.DownloadRegisterEnabled {
		t.Fatalf("download config = %+v", out)
	}
}
