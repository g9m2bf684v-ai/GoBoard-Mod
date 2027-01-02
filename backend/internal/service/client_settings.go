package service

import (
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"goboard/internal/httpx"
	"goboard/internal/node"
)

// ClientPlatforms are the official client download platforms shown on the user site.
var clientPlatforms = map[string]bool{
	"windows": true, "macos": true, "ios": true, "android": true, "linux": true, "harmony": true,
}

// ClientDownload is one official client download entry.
type ClientDownload struct {
	Platform    string `json:"platform"`
	Name        string `json:"name"`
	Description string `json:"description"`
	URL         string `json:"url"`
	Icon        string `json:"icon"`
	UseSiteLogo bool   `json:"use_site_logo"`
	Enabled     *bool  `json:"enabled"`
}

// IsEnabled treats entries saved before the enabled flag was introduced as enabled.
func (d ClientDownload) IsEnabled() bool { return d.Enabled == nil || *d.Enabled }

// ClientSettings controls client-only mode, official downloads and order source UA recognition.
type ClientSettings struct {
	ClientOnlyMode          bool             `json:"client_only_mode"`
	Downloads               []ClientDownload `json:"downloads"`
	DownloadsEnabled        bool             `json:"downloads_enabled"`
	DownloadPageEnabled     bool             `json:"download_page_enabled"`
	DownloadTitle           string           `json:"download_title"`
	DownloadSubtitle        string           `json:"download_subtitle"`
	DownloadLoginEnabled    bool             `json:"download_login_enabled"`
	DownloadRegisterEnabled bool             `json:"download_register_enabled"`
	OrderClientUA           string           `json:"order_client_ua"`
}

func boolPtr(value bool) *bool { return &value }

// applyDownloadDefaults fills fields that were absent in data saved by older versions.
func (s *ClientSettings) applyDownloadDefaults() {
	if s.Downloads == nil {
		s.Downloads = []ClientDownload{}
	}
	for i := range s.Downloads {
		if s.Downloads[i].Enabled == nil {
			s.Downloads[i].Enabled = boolPtr(true)
		}
	}
}

// publicClientDownloads returns only enabled entries with a usable download URL.
// Old app.*_download_url values are used when no client.downloads entry exists for
// that platform, so existing installations keep their links after the upgrade.
func (s *Settings) PublicClientDownloads() []ClientDownload {
	out := make([]ClientDownload, 0, len(s.Client.Downloads))
	for _, d := range s.clientDownloadsWithLegacy() {
		if d.IsEnabled() && validClientDownloadURL(d.URL) {
			out = append(out, d)
		}
	}
	return out
}

// clientDownloadsWithLegacy returns the configured entries plus legacy app URLs
// for platforms that have no entry yet. It does not filter by enabled or URL.
func (s *Settings) clientDownloadsWithLegacy() []ClientDownload {
	out := append([]ClientDownload(nil), s.Client.Downloads...)
	present := make(map[string]bool, len(out)+3)
	for _, d := range out {
		present[d.Platform] = true
	}
	for _, legacy := range []struct {
		platform string
		name     string
		url      string
	}{
		{"windows", "Windows", s.App.WindowsDownloadURL},
		{"macos", "macOS", s.App.MacOSDownloadURL},
		{"android", "Android", s.App.AndroidDownloadURL},
	} {
		if present[legacy.platform] || !validClientDownloadURL(legacy.url) {
			continue
		}
		out = append(out, ClientDownload{
			Platform: legacy.platform, Name: legacy.name, URL: legacy.url,
			UseSiteLogo: true, Enabled: boolPtr(true),
		})
		present[legacy.platform] = true
	}
	return out
}

func validClientDownloadURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func (s *ClientSettings) normalize() error {
	if s.Downloads == nil {
		s.Downloads = []ClientDownload{}
	}
	if len(s.Downloads) > 60 {
		return httpx.Invalid("客户端下载最多 60 个")
	}
	for i := range s.Downloads {
		d := &s.Downloads[i]
		d.Platform = strings.ToLower(strings.TrimSpace(d.Platform))
		d.Name = strings.TrimSpace(d.Name)
		d.Description = strings.TrimSpace(d.Description)
		d.URL = strings.TrimSpace(d.URL)
		d.Icon = strings.TrimSpace(d.Icon)
		if d.Enabled == nil {
			d.Enabled = boolPtr(true)
		}
		if !clientPlatforms[d.Platform] {
			return httpx.Invalidf("第 %d 个客户端的平台不正确", i+1)
		}
		if n := utf8.RuneCountInString(d.Name); n == 0 || n > 64 || strings.ContainsFunc(d.Name, node.Unprintable) {
			return httpx.Invalidf("第 %d 个客户端的名称不能为空且不超过 64 个字符", i+1)
		}
		if err := normalizeText("客户端描述", &d.Description, 120); err != nil {
			return err
		}
		if err := normalizeURL("客户端下载地址", &d.URL); err != nil {
			return err
		}
		if err := normalizeLogoURL("客户端图标", &d.Icon); err != nil {
			return err
		}
	}
	if err := firstError(
		normalizeText("下载页标题", &s.DownloadTitle, 120),
		normalizeText("下载页副标题", &s.DownloadSubtitle, 300),
	); err != nil {
		return err
	}
	rules, err := ParseClientUA(s.OrderClientUA)
	if err != nil {
		return httpx.Invalid(err.Error())
	}
	lines := make([]string, len(rules))
	for i, rule := range rules {
		lines[i] = rule.Name + "=" + rule.Keyword
	}
	s.OrderClientUA = strings.Join(lines, "\n")
	return nil
}

// ClientUA is one "display name=UA keyword" rule.
type ClientUA struct {
	Name    string
	Keyword string
}

// ParseClientUA parses order_client_ua, ignoring empty lines.
func ParseClientUA(text string) ([]ClientUA, error) {
	out := []ClientUA{}
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		name, keyword, ok := strings.Cut(line, "=")
		name, keyword = strings.TrimSpace(name), strings.TrimSpace(keyword)
		if !ok || name == "" || keyword == "" {
			return nil, fmt.Errorf("客户端 UA 第 %d 行格式应为“名称=UA 关键词”", i+1)
		}
		if utf8.RuneCountInString(name) > 32 || utf8.RuneCountInString(keyword) > 128 ||
			strings.ContainsFunc(name, node.Unprintable) || strings.ContainsFunc(keyword, node.Unprintable) {
			return nil, fmt.Errorf("客户端 UA 第 %d 行名称不能超过 32 个字符，关键词不能超过 128 个字符", i+1)
		}
		out = append(out, ClientUA{Name: name, Keyword: keyword})
	}
	if len(out) > 50 {
		return nil, fmt.Errorf("客户端 UA 最多 50 条")
	}
	return out, nil
}

// MatchClientUA returns the first matching display name, case-insensitively.
func MatchClientUA(rules []ClientUA, ua string) string {
	lower := strings.ToLower(ua)
	for _, rule := range rules {
		if rule.Keyword != "" && strings.Contains(lower, strings.ToLower(rule.Keyword)) {
			return rule.Name
		}
	}
	return ""
}

// ClientUASource returns the client display name for the UA, or an empty string.
func ClientUASource(rules, ua string) string {
	parsed, err := ParseClientUA(rules)
	if err != nil {
		return ""
	}
	return MatchClientUA(parsed, ua)
}
