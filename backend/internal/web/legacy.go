package web

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"html"
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"goboard/internal/legacytheme"
	"goboard/internal/service"
)

var (
	legacyTitle = regexp.MustCompile(`(?is)<title>.*?</title>`)
	legacyHead  = regexp.MustCompile(`(?is)</head>`)
)

// serveLegacy serves an enabled legacy Vue theme. The React/TS user site stays
// the default and this branch is only reached when the administrator selects a
// theme. Theme files are opened through legacytheme's symlink/traversal checks.
func (p *Pages) serveLegacy(w http.ResponseWriter, r *http.Request, s *service.Settings, theme *legacytheme.Theme, path, first string) bool {
	nonce := rand.Text()
	w.Header().Set("Content-Security-Policy", legacyUserPolicy(s, nonce))
	if path != "" {
		if file, info, err := theme.Open(path); err == nil {
			defer file.Close()
			if strings.HasPrefix(path, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				w.Header().Set("Cache-Control", "no-cache")
			}
			http.ServeContent(w, r, path, info.ModTime(), file)
			return true
		}
		// A missing file with an extension is a real 404; extension-less paths
		// may be Vue hash-router entry paths and fall back to the theme shell.
		if strings.Contains(lastSegment(path), ".") {
			http.NotFound(w, r)
			return true
		}
	}
	body, err := p.legacyIndex(s, theme, nonce)
	if err != nil {
		// The optional theme failed at request time; let the caller serve the
		// default React/TS page instead of breaking the user site.
		slog.Error("读取旧主题页面失败，回退 React 用户端", "theme", theme.ID, "err", err)
		return false
	}
	status := http.StatusOK
	if path != "" && !service.IsUserPage(first) {
		status = http.StatusNotFound
	}
	writeIndex(w, body, status, nil)
	return true
}

func lastSegment(path string) string {
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		return path[i+1:]
	}
	return path
}

func legacyUserPolicy(s *service.Settings, nonce string) string {
	p := userPolicy(s, nonce)
	if !strings.Contains(p, "'nonce-") {
		p = strings.Replace(p, "script-src 'self'", "script-src 'self' 'nonce-"+nonce+"'", 1)
	}
	return p
}

// legacyIndex injects the upstream window.APP_CONFIG contract into the Vue
// theme's index.html. The JSON is produced by encoding/json, which escapes HTML
// metacharacters, and the inline script is protected by the CSP nonce.
func (p *Pages) legacyIndex(s *service.Settings, theme *legacytheme.Theme, nonce string) (string, error) {
	page, err := theme.Index()
	if err != nil {
		return "", err
	}
	register := map[string]any{
		"closed":          !s.Site.RegistrationEnabled,
		"email_code":      s.Safe.EmailVerificationEnabled,
		"invite_required": s.Invite.InviteRequired,
		"email_suffixes":  []string{},
		"captcha_key":     "",
	}
	if s.Safe.EmailSuffixWhitelistEnabled {
		register["email_suffixes"] = s.Safe.EmailSuffixWhitelist
	}
	if s.Safe.CaptchaEnabled {
		register["captcha_key"] = s.Safe.CaptchaSiteKey()
	}
	site := map[string]any{
		"name": s.Site.Name, "description": s.Site.Description, "url": s.Site.SiteURL,
		"logo": s.Site.LogoURL, "terms_url": s.Site.TosURL, "home": true,
	}
	config := theme.Config(s.LegacyTheme.Configs[theme.ID])
	appConfig := map[string]any{
		"api":         "/api/v1/user",
		"site":        site,
		"register":    register,
		"theme":       map[string]any{"id": theme.ID, "config": config},
		"client_only": s.Client.ClientOnlyMode,
		"clients":     s.PublicClientDownloads(),
	}
	encoded, err := json.Marshal(appConfig)
	if err != nil {
		return "", err
	}
	script := `<script nonce="` + html.EscapeString(nonce) + `">window.APP_CONFIG=` + string(encoded) + `;</script>`
	text := legacyTitle.ReplaceAllString(string(page), "<title>"+html.EscapeString(s.Site.Name)+"</title>")
	if loc := legacyHead.FindStringIndex(text); loc != nil {
		text = text[:loc[0]] + script + text[loc[0]:]
	} else {
		text = script + text
	}
	if text == "" {
		return "", errors.New("旧主题 index.html 为空")
	}
	return text, nil
}
