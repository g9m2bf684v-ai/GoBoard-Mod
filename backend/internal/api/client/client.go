// Package client 提供代理客户端拉取的订阅接口。
package client

import (
	"encoding/base64"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	"goboard/internal/device"
	"goboard/internal/httpx"
	"goboard/internal/risk"
	"goboard/internal/service"
	"goboard/internal/store/db"
	"goboard/internal/subscribe"
)

type Handler struct {
	Subscriptions *service.Subscriptions
	Settings      *service.SettingsStore
	Devices       *device.Service
	Risk          *risk.Service
}

// Register 注册订阅路由。第一段路径由系统设置决定，可以随时修改，所以在处理时比较。
// legacySubscribe 为 false 时不挂载 Xboard/v2board 的旧订阅地址。
func (h *Handler) Register(r *gin.Engine, legacySubscribe bool) {
	private := r.Group("/:path/:token", h.checkPath)
	private.GET("", func(c *gin.Context) { h.subscribe(c, c.Param("token")) })
	private.GET("/app-version", httpx.Handler(h.appVersion).Gin)
	if legacySubscribe {
		// Xboard 与 v2board 的订阅地址，从它们迁移来的用户不需要重新导入订阅
		r.GET("/api/v1/client/subscribe", func(c *gin.Context) { h.subscribe(c, c.Query("token")) })
	}
}

func (h *Handler) checkPath(c *gin.Context) {
	if c.Param("path") != h.Settings.Get().Subscribe.Path {
		httpx.Abort(c, httpx.ErrNotFound)
	}
}

func (h *Handler) subscribe(c *gin.Context, token string) {
	client, known := subscribe.Detect(c.Query("flag"), c.Request.UserAgent())
	if !known && isBrowser(c.Request) {
		c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte("这是订阅地址，请在代理客户端中导入，不要发给他人。\nThis is a subscription link. Import it in your proxy client and keep it private.\n"))
		return
	}
	user, err := h.Subscriptions.ByToken(c.Request.Context(), token, c.ClientIP())
	if err != nil {
		httpx.Abort(c, err)
		return
	}
	ident := device.FromRequest(c)
	if h.Risk != nil && h.Risk.ObserveSubscription(c.Request.Context(), user.ID, c.ClientIP(), c.Request.UserAgent()) {
		h.Risk.Abort(c)
		return
	}
	query := service.SubscriptionQuery{Types: c.Query("types"), Filter: c.Query("filter"), UserAgent: c.Request.UserAgent(), Flag: c.Query("flag"), IV: c.GetHeader("X-IV")}
	if h.Devices != nil {
		decision, derr := h.Devices.CheckSubscription(c.Request.Context(), user.ID, ident, c.ClientIP(), c.Request.UserAgent())
		if derr != nil {
			// 设备存储异常不阻断订阅，保持与 source 一致的可用性优先策略。
			slog.WarnContext(c.Request.Context(), "检查订阅设备失败", "err", derr)
		} else {
			query.DeviceBlocked = decision.Blocked
		}
	}
	out, err := h.Subscriptions.Render(c.Request.Context(), user, client, query)
	if err != nil {
		httpx.Abort(c, err)
		return
	}
	site := h.Settings.Get().Site
	c.Header("Subscription-Userinfo", userInfo(user))
	c.Header("Profile-Update-Interval", "24")
	c.Header("Profile-Title", "base64:"+base64.StdEncoding.EncodeToString([]byte(site.Name)))
	c.Header("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(site.Name+client.Format.Extension()))
	if site.SiteURL != "" {
		c.Header("Profile-Web-Page-Url", site.SiteURL)
	}
	for _, header := range out.Headers {
		c.Header(header[0], header[1])
	}
	c.Data(http.StatusOK, out.ContentType, out.Body)
}

// isBrowser 判断是否在浏览器里直接打开。有的代理客户端也使用浏览器的 User-Agent，但不会声明接受 HTML。
func isBrowser(r *http.Request) bool {
	return strings.HasPrefix(r.UserAgent(), "Mozilla/") && strings.Contains(r.Header.Get("Accept"), "text/html")
}

func userInfo(u *db.User) string {
	info := fmt.Sprintf("upload=%d; download=%d; total=%d", u.Upload, u.Download, u.TrafficLimit)
	if u.ExpiredAt != nil {
		info += fmt.Sprintf("; expire=%d", u.ExpiredAt.Unix())
	}
	return info
}

type appVersion struct {
	Version     string `json:"version"`
	DownloadURL string `json:"download_url"`
}

// appVersion 返回各平台客户端的最新版本，供客户端检查更新。
func (h *Handler) appVersion(c *gin.Context) (any, error) {
	if _, err := h.Subscriptions.ByToken(c.Request.Context(), c.Param("token"), c.ClientIP()); err != nil {
		return nil, err
	}
	app := h.Settings.Get().App
	return map[string]appVersion{
		"windows": {app.WindowsVersion, app.WindowsDownloadURL},
		"macos":   {app.MacOSVersion, app.MacOSDownloadURL},
		"android": {app.AndroidVersion, app.AndroidDownloadURL},
	}, nil
}
