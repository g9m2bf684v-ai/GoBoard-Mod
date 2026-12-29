package service

import (
	"fmt"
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
	Platform string `json:"platform"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	Icon     string `json:"icon"`
}

// ClientSettings controls client-only mode, official downloads and order source UA recognition.
type ClientSettings struct {
	ClientOnlyMode bool             `json:"client_only_mode"`
	Downloads      []ClientDownload `json:"downloads"`
	OrderClientUA  string           `json:"order_client_ua"`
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
		d.URL = strings.TrimSpace(d.URL)
		d.Icon = strings.TrimSpace(d.Icon)
		if !clientPlatforms[d.Platform] {
			return httpx.Invalidf("第 %d 个客户端的平台不正确", i+1)
		}
		if n := utf8.RuneCountInString(d.Name); n == 0 || n > 64 || strings.ContainsFunc(d.Name, node.Unprintable) {
			return httpx.Invalidf("第 %d 个客户端的名称不能为空且不超过 64 个字符", i+1)
		}
		if err := normalizeURL("客户端下载地址", &d.URL); err != nil {
			return err
		}
		if err := normalizeImageURL("客户端图标", &d.Icon); err != nil {
			return err
		}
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
