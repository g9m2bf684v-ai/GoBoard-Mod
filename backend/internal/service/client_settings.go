package service

import (
	"fmt"
	"html"
	"net/url"
	"sort"
	"strings"
	"unicode/utf8"

	"goboard/internal/httpx"
	"goboard/internal/node"
)

// ClientPlatforms are the official client download platforms shown on the user site.
var clientPlatforms = map[string]bool{
	"windows": true, "macos": true, "ios": true, "android": true, "linux": true, "harmony": true,
}

// ClientDownloadGuideText is one localized guide text. The admin editor manages
// zh, vi and en; the user portal falls back between them for other languages.
type ClientDownloadGuideText map[string]string

// ClientDownloadGuideStep is one step in an installation guide.
type ClientDownloadGuideStep struct {
	Title ClientDownloadGuideText `json:"title"`
	Desc  ClientDownloadGuideText `json:"desc"`
	Note  ClientDownloadGuideText `json:"note,omitempty"`
}

// ClientDownloadGuide is the installation guide for one platform.
type ClientDownloadGuide struct {
	Title ClientDownloadGuideText   `json:"title"`
	Intro ClientDownloadGuideText   `json:"intro"`
	Steps []ClientDownloadGuideStep `json:"steps"`
}

func (g ClientDownloadGuide) isZero() bool {
	if len(g.Title) > 0 || len(g.Intro) > 0 || len(g.Steps) > 0 {
		return false
	}
	return true
}

// ClientDownload is one official client download entry.
type ClientDownload struct {
	ID                 string                  `json:"id"`
	Platform           string                  `json:"platform"`
	Enabled            *bool                   `json:"enabled"`
	Order              int                     `json:"order"`
	Name               string                  `json:"name"`
	Subtitle           string                  `json:"subtitle"`
	Description        string                  `json:"description,omitempty"` // legacy alias of subtitle
	URL                string                  `json:"url"`
	Icon               string                  `json:"icon"`
	UseSiteLogo        bool                    `json:"use_site_logo"`
	TutorialTitle      ClientDownloadGuideText `json:"tutorial_title"`
	TutorialHTML       ClientDownloadGuideText `json:"tutorial_html"`
	TutorialConfigured bool                    `json:"tutorial_configured,omitempty"`
	Guide              ClientDownloadGuide     `json:"guide"`
}

// IsEnabled treats entries saved before the enabled flag was introduced as enabled.
func (d ClientDownload) IsEnabled() bool { return d.Enabled == nil || *d.Enabled }

// ClientSettings controls client-only mode, official downloads and order source UA recognition.
type ClientSettings struct {
	ClientOnlyMode          bool             `json:"client_only_mode"`
	Downloads               []ClientDownload `json:"downloads"`
	DownloadsConfigured     bool             `json:"downloads_configured"`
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
	applyClientDownloadEntryDefaults(s.Downloads)
}

// EffectiveClientDownloads returns the entries managed by the admin, including
// seeded defaults when no configuration was saved yet. Disabled and invalid
// entries are kept so the admin can edit them; PublicClientDownloads filters.
func (s *Settings) EffectiveClientDownloads() []ClientDownload {
	var out []ClientDownload
	if len(s.Client.Downloads) == 0 && !s.Client.DownloadsConfigured {
		out = defaultClientDownloadsWithLegacy(s.App)
	} else {
		out = append([]ClientDownload(nil), s.Client.Downloads...)
		if !s.Client.DownloadsConfigured {
			out = appendLegacyClientDownloads(out, s.App)
		}
	}
	applyClientDownloadEntryDefaults(out)
	return out
}

// PublicClientDownloads returns only enabled entries with a usable download URL,
// sorted by the configured order.
func (s *Settings) PublicClientDownloads() []ClientDownload {
	items := s.EffectiveClientDownloads()
	out := make([]ClientDownload, 0, len(items))
	for _, d := range items {
		if d.IsEnabled() && validClientDownloadURL(d.URL) {
			out = append(out, d)
		}
	}
	sortClientDownloads(out)
	return out
}

func applyClientDownloadEntryDefaults(items []ClientDownload) {
	for i := range items {
		d := &items[i]
		d.Platform = strings.ToLower(strings.TrimSpace(d.Platform))
		d.ID = strings.ToLower(strings.TrimSpace(d.ID))
		d.Name = strings.TrimSpace(d.Name)
		d.Subtitle = strings.TrimSpace(d.Subtitle)
		d.Description = strings.TrimSpace(d.Description)
		d.URL = strings.TrimSpace(d.URL)
		d.Icon = strings.TrimSpace(d.Icon)
		if d.ID == "" {
			d.ID = d.Platform
		}
		if d.Subtitle == "" {
			d.Subtitle = d.Description
		}
		if d.Description == "" {
			d.Description = d.Subtitle
		}
		if d.Enabled == nil {
			d.Enabled = boolPtr(true)
		}
		if d.Order <= 0 {
			d.Order = i + 1
		}
		applyClientDownloadTutorialDefaults(d)
	}
	ensureUniqueClientDownloadIDs(items)
	sortClientDownloads(items)
}

func applyClientDownloadTutorialDefaults(d *ClientDownload) {
	// 教程为空（或部分语言为空）时补齐默认 HTML，但不覆盖已保存的内容。
	base, hasBase := defaultClientDownloadByPlatform(d.Platform)
	legacyTitle, legacyHTML := legacyGuideTutorial(d.Guide)
	if d.TutorialTitle == nil {
		d.TutorialTitle = ClientDownloadGuideText{}
	}
	if d.TutorialHTML == nil {
		d.TutorialHTML = ClientDownloadGuideText{}
	}
	for _, language := range clientTutorialLanguages {
		if strings.TrimSpace(d.TutorialTitle[language]) == "" {
			if value := legacyTitle[language]; value != "" {
				d.TutorialTitle[language] = value
			} else if hasBase {
				d.TutorialTitle[language] = base.TutorialTitle[language]
			}
		}
		if strings.TrimSpace(d.TutorialHTML[language]) == "" {
			if value := legacyHTML[language]; value != "" {
				d.TutorialHTML[language] = value
			} else if hasBase {
				d.TutorialHTML[language] = base.TutorialHTML[language]
			}
		}
	}
}

func legacyGuideTutorial(guide ClientDownloadGuide) (ClientDownloadGuideText, ClientDownloadGuideText) {
	titles := ClientDownloadGuideText{}
	bodies := ClientDownloadGuideText{}
	for _, pair := range []struct{ old, current string }{
		{"zh", "zh-CN"}, {"vi", "vi"}, {"en", "en"},
	} {
		if title := strings.TrimSpace(guide.Title[pair.old]); title != "" {
			titles[pair.current] = title
		}
		if body := legacyGuideHTML(guide, pair.old); body != "" {
			bodies[pair.current] = body
		}
	}
	return titles, bodies
}

func legacyGuideHTML(guide ClientDownloadGuide, language string) string {
	intro := legacyGuideText(guide.Intro[language])
	if intro == "" && len(guide.Steps) == 0 {
		return ""
	}
	var out strings.Builder
	if intro != "" {
		out.WriteString(`<p class="modal-subtitle">` + intro + `</p>`)
	}
	if len(guide.Steps) > 0 {
		out.WriteString(`<ol class="guide-steps">`)
		for index, step := range guide.Steps {
			title := legacyGuideText(step.Title[language])
			desc := legacyGuideText(step.Desc[language])
			note := legacyGuideText(step.Note[language])
			if title == "" && desc == "" && note == "" {
				continue
			}
			out.WriteString(`<li class="guide-step"><span class="step-num">`)
			out.WriteString(fmt.Sprintf("%d", index+1))
			out.WriteString(`</span><div class="step-content">`)
			if title != "" {
				out.WriteString(`<div class="step-title">` + title + `</div>`)
			}
			if desc != "" {
				out.WriteString(`<p class="step-desc">` + desc + `</p>`)
			}
			if note != "" {
				out.WriteString(`<div class="step-note">` + note + `</div>`)
			}
			out.WriteString(`</div></li>`)
		}
		out.WriteString(`</ol>`)
	}
	return out.String()
}

func legacyGuideText(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	value = html.EscapeString(value)
	value = strings.ReplaceAll(value, "\n", "<br>")
	value = strings.ReplaceAll(value, "youyivpn", `<span class="step-code">youyivpn</span>`)
	return value
}

// TutorialForLanguage resolves the current language and falls back to en, then zh-CN.
func (d ClientDownload) TutorialForLanguage(language string) (string, string) {
	return tutorialLocalized(d.TutorialTitle, language), tutorialLocalized(d.TutorialHTML, language)
}

func tutorialLocalized(values ClientDownloadGuideText, language string) string {
	if value := strings.TrimSpace(values[language]); value != "" {
		return values[language]
	}
	for _, fallback := range []string{"en", "zh-CN"} {
		if value := strings.TrimSpace(values[fallback]); value != "" {
			return values[fallback]
		}
	}
	for _, item := range clientTutorialLanguages {
		if value := strings.TrimSpace(values[item]); value != "" {
			return values[item]
		}
	}
	return ""
}

func ensureUniqueClientDownloadIDs(items []ClientDownload) {
	seen := make(map[string]bool, len(items))
	for i := range items {
		base := items[i].ID
		if base == "" {
			base = items[i].Platform
		}
		if base == "" {
			base = "client"
		}
		id := base
		for n := 2; seen[id]; n++ {
			id = fmt.Sprintf("%s-%d", base, n)
		}
		items[i].ID = id
		seen[id] = true
	}
}

func sortClientDownloads(items []ClientDownload) {
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].Order < items[j].Order
	})
}

func appendLegacyClientDownloads(items []ClientDownload, app AppSettings) []ClientDownload {
	present := make(map[string]bool, len(items)+3)
	for _, d := range items {
		present[d.Platform] = true
	}
	for _, legacy := range []struct {
		platform string
		url      string
	}{
		{"windows", app.WindowsDownloadURL},
		{"macos", app.MacOSDownloadURL},
		{"android", app.AndroidDownloadURL},
	} {
		if present[legacy.platform] || !validClientDownloadURL(legacy.url) {
			continue
		}
		base, ok := defaultClientDownloadByPlatform(legacy.platform)
		if !ok {
			continue
		}
		base.URL = strings.TrimSpace(legacy.url)
		items = append(items, base)
		present[legacy.platform] = true
	}
	return items
}

func validClientDownloadURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func validClientDownloadID(value string) bool {
	if len(value) == 0 || len(value) > 64 {
		return false
	}
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

var clientGuideLanguages = map[string]bool{"zh": true, "vi": true, "en": true}

var clientTutorialLanguages = []string{"zh-CN", "zh-TW", "en", "ja", "ko", "vi", "ru", "fa"}

var clientTutorialLanguageSet = func() map[string]bool {
	out := make(map[string]bool, len(clientTutorialLanguages))
	for _, language := range clientTutorialLanguages {
		out[language] = true
	}
	return out
}()

func guideUnprintable(r rune) bool {
	return r != '\n' && r != '\t' && node.Unprintable(r)
}

func normalizeGuideText(label httpx.Term, values *ClientDownloadGuideText, maxLength int) error {
	if *values == nil {
		*values = ClientDownloadGuideText{}
		return nil
	}
	for language, value := range *values {
		if !clientGuideLanguages[language] {
			return httpx.Invalid("安装教程仅支持 zh、vi、en 三种语言")
		}
		value = strings.ReplaceAll(value, "\r\n", "\n")
		value = strings.ReplaceAll(value, "\r", "\n")
		value = strings.TrimSpace(value)
		if utf8.RuneCountInString(value) > maxLength || strings.ContainsFunc(value, guideUnprintable) {
			return httpx.Invalidf("%s不能超过 %d 个字符", label, maxLength)
		}
		(*values)[language] = value
	}
	return nil
}

func guideTextEmpty(values ClientDownloadGuideText) bool {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return false
		}
	}
	return true
}

func normalizeTutorialText(label httpx.Term, values *ClientDownloadGuideText, maxLength int) error {
	if *values == nil {
		*values = ClientDownloadGuideText{}
	}
	for language, value := range *values {
		if !clientTutorialLanguageSet[language] {
			return httpx.Invalid("安装教程仅支持 zh-CN、zh-TW、en、ja、ko、vi、ru、fa 八种语言")
		}
		value = strings.ReplaceAll(value, "\r\n", "\n")
		value = strings.ReplaceAll(value, "\r", "\n")
		value = strings.TrimSpace(value)
		if utf8.RuneCountInString(value) > maxLength || strings.ContainsFunc(value, guideUnprintable) {
			return httpx.Invalidf("%s不能超过 %d 个字符", label, maxLength)
		}
		(*values)[language] = value
	}
	for _, language := range clientTutorialLanguages {
		if _, ok := (*values)[language]; !ok {
			(*values)[language] = ""
		}
	}
	return nil
}

func normalizeClientTutorial(d *ClientDownload) error {
	if err := firstError(
		normalizeTutorialText("教程标题", &d.TutorialTitle, 200),
		normalizeTutorialText("教程 HTML", &d.TutorialHTML, 100000),
	); err != nil {
		return err
	}
	return nil
}

func normalizeClientGuide(guide *ClientDownloadGuide) error {
	if guide.Steps == nil {
		guide.Steps = []ClientDownloadGuideStep{}
	}
	if len(guide.Steps) > 20 {
		return httpx.Invalid("安装教程最多 20 个步骤")
	}
	if err := firstError(
		normalizeGuideText("安装教程标题", &guide.Title, 160),
		normalizeGuideText("安装教程简介", &guide.Intro, 1000),
	); err != nil {
		return err
	}
	for i := range guide.Steps {
		step := &guide.Steps[i]
		if err := firstError(
			normalizeGuideText("安装教程步骤标题", &step.Title, 160),
			normalizeGuideText("安装教程步骤描述", &step.Desc, 2000),
			normalizeGuideText("安装教程步骤备注", &step.Note, 2000),
		); err != nil {
			return err
		}
		// note 使用 omitempty 存储；统一把空备注置为 nil，避免内存和重新读取后
		// 出现 map[string]string{} / nil 的差异，导致后续保存被误判为设置冲突。
		if guideTextEmpty(step.Note) {
			step.Note = nil
		}
	}
	return nil
}

func (s *ClientSettings) normalize() error {
	s.DownloadsConfigured = true
	if s.Downloads == nil {
		s.Downloads = []ClientDownload{}
	}
	if len(s.Downloads) > 60 {
		return httpx.Invalid("客户端下载最多 60 个")
	}
	applyClientDownloadEntryDefaults(s.Downloads)
	for i := range s.Downloads {
		d := &s.Downloads[i]
		if !clientPlatforms[d.Platform] {
			return httpx.Invalidf("第 %d 个客户端的平台不正确", i+1)
		}
		if !validClientDownloadID(d.ID) {
			return httpx.Invalidf("第 %d 个客户端的标识不正确", i+1)
		}
		if n := utf8.RuneCountInString(d.Name); n == 0 || n > 64 || strings.ContainsFunc(d.Name, node.Unprintable) {
			return httpx.Invalidf("第 %d 个客户端的名称不能为空且不超过 64 个字符", i+1)
		}
		if err := normalizeText("客户端副标题", &d.Subtitle, 120); err != nil {
			return err
		}
		if d.Subtitle == "" {
			d.Subtitle = d.Description
		}
		d.Description = d.Subtitle
		if err := normalizeURL("客户端下载地址", &d.URL); err != nil {
			return err
		}
		if err := normalizeLogoURL("客户端图标", &d.Icon); err != nil {
			return err
		}
		if err := normalizeClientGuide(&d.Guide); err != nil {
			return err
		}
		if err := normalizeClientTutorial(d); err != nil {
			return err
		}
	}
	ensureUniqueClientDownloadIDs(s.Downloads)
	sortClientDownloads(s.Downloads)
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
