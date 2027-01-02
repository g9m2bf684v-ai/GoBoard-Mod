package admin

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/httpx"
	"goboard/internal/service"
	"goboard/internal/upload"
)

type logoUploadResponse struct {
	URL  string                `json:"url"`
	Site *service.SiteSettings `json:"site,omitempty"`
}

// 上传目录不可写属于服务器故障，不把文件系统路径返回给客户端；详细原因只写日志。
var errLogoStorage = httpx.New(http.StatusInternalServerError, "upload_storage", "无法保存上传文件，请检查服务器上传目录权限")

// uploadLogo 保存管理员上传的站点图标，并立即更新 site.logo_url。
func (h *Handler) uploadLogo(c *gin.Context) {
	target := c.Query("target")
	if target == "" {
		target = "site"
	}
	if target != "site" && target != "download" {
		httpx.Abort(c, httpx.Invalid("上传目标不正确"))
		return
	}
	if h.Uploads == nil {
		slog.ErrorContext(c.Request.Context(), "上传存储未初始化")
		httpx.Abort(c, httpx.ErrBusy)
		return
	}
	if err := c.Request.ParseMultipartForm(upload.MaxLogoRequestBytes); err != nil {
		httpx.Abort(c, httpx.Invalid("请选择要上传的 Logo 文件"))
		return
	}
	if c.Request.MultipartForm != nil {
		defer c.Request.MultipartForm.RemoveAll()
	}
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		httpx.Abort(c, httpx.Invalid("请选择要上传的 Logo 文件"))
		return
	}
	defer file.Close()
	url, err := h.Uploads.SaveLogo(header.Filename, file)
	if err != nil {
		h.writeUploadError(c, err)
		return
	}
	if target == "download" {
		c.JSON(http.StatusOK, gin.H{"data": logoUploadResponse{URL: url}})
		return
	}
	old := h.Settings.Get().Site.LogoURL
	raw, err := json.Marshal(map[string]string{"logo_url": url})
	if err != nil {
		_ = h.Uploads.RemoveLogoURL(url)
		httpx.Abort(c, err)
		return
	}
	err = h.Settings.UpdateBy(c.Request.Context(), session.ActorOf(c), "site", raw, func(_, _ *service.Settings) error {
		return nil
	})
	if err != nil {
		_ = h.Uploads.RemoveLogoURL(url)
		httpx.Abort(c, err)
		return
	}
	if old != "" && old != url {
		if err := h.Uploads.RemoveLogoURL(old); err != nil {
			slog.WarnContext(c.Request.Context(), "清理旧 Logo 文件失败", "err", err)
		}
	}
	site := h.Settings.Get().Site
	c.JSON(http.StatusOK, gin.H{"data": logoUploadResponse{URL: url, Site: &site}})
}

func (h *Handler) writeUploadError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, upload.ErrLogoTooLarge):
		httpx.Abort(c, httpx.Invalid("Logo 不能超过 2 MB"))
	case errors.Is(err, upload.ErrLogoInvalid):
		httpx.Abort(c, httpx.Invalid("仅支持 PNG、JPG、JPEG、WebP、ICO 图片"))
	default:
		slog.ErrorContext(c.Request.Context(), "保存上传 Logo 失败", "dir", h.Uploads.Dir(), "err", err)
		httpx.Abort(c, errLogoStorage)
	}
}
