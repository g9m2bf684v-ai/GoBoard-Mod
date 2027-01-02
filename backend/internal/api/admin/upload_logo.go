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
	URL  string               `json:"url"`
	Site service.SiteSettings `json:"site"`
}

// uploadLogo 保存管理员上传的站点图标，并立即更新 site.logo_url。
func (h *Handler) uploadLogo(c *gin.Context) {
	if h.Uploads == nil {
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
		writeUploadError(c, err)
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
	c.JSON(http.StatusOK, gin.H{"data": logoUploadResponse{URL: url, Site: h.Settings.Get().Site}})
}

func writeUploadError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, upload.ErrLogoTooLarge):
		httpx.Abort(c, httpx.Invalid("Logo 不能超过 2 MB"))
	case errors.Is(err, upload.ErrLogoInvalid):
		httpx.Abort(c, httpx.Invalid("仅支持 PNG、JPG、JPEG、WebP、ICO 图片"))
	default:
		httpx.Abort(c, err)
	}
}
