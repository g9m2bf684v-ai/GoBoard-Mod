package admin

import (
	"github.com/gin-gonic/gin"

	"goboard/internal/httpx"
)

type pluginView struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Builtin     bool   `json:"builtin"`
	Enabled     bool   `json:"enabled"`
	Description string `json:"description"`
}

// listPlugins exposes the compiled-in extension registry. GoBoard intentionally
// does not load runtime plugin code or executable packages.
func (h *Handler) listPlugins(c *gin.Context) (any, error) {
	settings := h.Settings.Get().Plugins
	return []pluginView{{
		Code: "webhook", Name: "Webhook 推送", Version: "1.0.0", Builtin: true,
		Enabled:     settings.WebhookEnabled,
		Description: "把订单与收款事件以 HMAC 签名的 JSON POST 推送到 HTTPS 地址，失败由任务队列重试。",
	}}, nil
}

func (h *Handler) testWebhook(c *gin.Context) (any, error) {
	if err := h.Webhooks.Test(c.Request.Context()); err != nil {
		return nil, httpx.Invalid(err.Error())
	}
	return true, nil
}
