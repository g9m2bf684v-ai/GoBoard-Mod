package service

import (
	_ "embed"
	"encoding/json"
)

//go:embed client_download_defaults.json
var clientDownloadDefaultsJSON []byte

// DefaultClientDownloads returns a fresh copy of the four sample platforms and
// their localized installation guides. Admin defaults endpoint and effective
// client list seeding use this data; it is never written over a saved list.
func DefaultClientDownloads() []ClientDownload {
	var out []ClientDownload
	if err := json.Unmarshal(clientDownloadDefaultsJSON, &out); err != nil {
		panic("客户端下载默认配置无效: " + err.Error())
	}
	return out
}

func defaultClientDownloadByPlatform(platform string) (ClientDownload, bool) {
	for _, d := range DefaultClientDownloads() {
		if d.Platform == platform {
			return d, true
		}
	}
	return ClientDownload{}, false
}

func defaultClientDownloadsWithLegacy(app AppSettings) []ClientDownload {
	out := DefaultClientDownloads()
	legacy := map[string]string{
		"windows": app.WindowsDownloadURL,
		"macos":   app.MacOSDownloadURL,
		"android": app.AndroidDownloadURL,
	}
	for i := range out {
		if raw := legacy[out[i].Platform]; validClientDownloadURL(raw) {
			out[i].URL = raw
		}
	}
	return out
}
