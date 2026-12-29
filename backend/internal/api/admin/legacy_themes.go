package admin

import (
	"encoding/json"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/httpx"
	"goboard/internal/legacytheme"
	"goboard/internal/service"
)

type legacyThemeItem struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Version     string              `json:"version"`
	Fields      []legacytheme.Field `json:"fields"`
	Config      map[string]any      `json:"config"`
}

type legacyThemeList struct {
	Themes  []legacyThemeItem `json:"themes"`
	Enabled bool              `json:"enabled"`
	Active  string            `json:"active"`
}

func (h *Handler) listLegacyThemes(c *gin.Context) (any, error) {
	out := legacyThemeList{Themes: []legacyThemeItem{}}
	if h.LegacyThemes != nil {
		current := h.Settings.Get().LegacyTheme
		out.Enabled, out.Active = current.Enabled, current.ID
		for _, theme := range h.LegacyThemes.List() {
			view := theme.View()
			out.Themes = append(out.Themes, legacyThemeItem{
				ID: view.ID, Name: view.Name, Description: view.Description, Version: view.Version,
				Fields: view.Fields, Config: theme.Config(current.Configs[theme.ID]),
			})
		}
	}
	return out, nil
}

func (h *Handler) activateLegacyTheme(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		Enabled bool   `json:"enabled"`
		ID      string `json:"id"`
	}](c)
	if err != nil {
		return nil, err
	}
	if in.ID != "" {
		if h.LegacyThemes == nil || !h.LegacyThemes.Exists(in.ID) {
			return nil, httpx.Invalid("旧主题不存在")
		}
	}
	if in.Enabled && in.ID == "" {
		return nil, httpx.Invalid("请选择旧主题")
	}
	raw, err := json.Marshal(map[string]any{"enabled": in.Enabled, "id": in.ID})
	if err != nil {
		return nil, err
	}
	if err := h.Settings.UpdateBy(c.Request.Context(), session.ActorOf(c), "legacy_theme", raw, func(_, _ *service.Settings) error {
		return nil
	}); err != nil {
		return nil, err
	}
	return true, nil
}

func (h *Handler) saveLegacyThemeConfig(c *gin.Context) (any, error) {
	if h.LegacyThemes == nil {
		return nil, httpx.ErrNotFound
	}
	theme, err := h.LegacyThemes.Get(c.Param("id"))
	if err != nil {
		return nil, httpx.ErrNotFound
	}
	in, err := httpx.Bind[map[string]any](c)
	if err != nil {
		return nil, err
	}
	valid, err := theme.ValidateConfig(in)
	if err != nil {
		return nil, httpx.Invalid(err.Error())
	}
	if len(valid) != len(in) {
		return nil, httpx.Invalid("包含不存在的主题配置项")
	}
	current := h.Settings.Get().LegacyTheme
	configs := make(map[string]map[string]any, len(current.Configs)+1)
	for id, values := range current.Configs {
		copied := make(map[string]any, len(values))
		for key, value := range values {
			copied[key] = value
		}
		configs[id] = copied
	}
	configs[theme.ID] = valid
	raw, err := json.Marshal(map[string]any{"configs": configs})
	if err != nil {
		return nil, err
	}
	if err := h.Settings.UpdateBy(c.Request.Context(), session.ActorOf(c), "legacy_theme", raw, func(_, _ *service.Settings) error {
		return nil
	}); err != nil {
		return nil, err
	}
	return valid, nil
}
