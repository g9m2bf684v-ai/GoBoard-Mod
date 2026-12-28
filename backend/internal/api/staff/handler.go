// Package staff 提供员工端接口：员工只能访问 inviter_id 指向自己的客户及其设备。
package staff

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/auth"
	"goboard/internal/device"
	"goboard/internal/httpx"
	"goboard/internal/service"
)

type Handler struct {
	Accounts *service.Accounts
	Devices  *device.Service
}

func (h *Handler) Register(r *gin.RouterGroup) {
	s := &session.Handler{Audience: auth.AudienceStaff, Accounts: h.Accounts}
	r.POST("/auth/login", httpx.Handler(s.Login).Gin)
	private := r.Group("", s.Require)
	private.GET("/profile", httpx.Handler(s.Profile).Gin)
	s.Register(private)
	private.GET("/clients", httpx.Handler(h.listClients).Gin)
	private.GET("/clients/:pubid/devices", httpx.Handler(h.listDevices).Gin)
	private.DELETE("/clients/:pubid/devices/:device", httpx.Handler(h.kickDevice).Gin)
}

func (h *Handler) listClients(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	items, total, err := h.Accounts.StaffClients(c.Request.Context(), session.Current(c).ID, c.Query("q"), page.Limit, page.Offset)
	if err != nil {
		return nil, err
	}
	return httpx.List[any]{Items: anySlice(items), Total: total}, nil
}

// anySlice avoids exposing the DB row type in the API package while preserving JSON tags.
func anySlice[T any](in []T) []any {
	out := make([]any, len(in))
	for i := range in {
		out[i] = in[i]
	}
	return out
}

func (h *Handler) resolveClient(c *gin.Context) (int64, error) {
	pubid, err := strconv.ParseInt(c.Param("pubid"), 10, 64)
	if err != nil || pubid <= 0 {
		return 0, httpx.Invalid("客户编号不正确")
	}
	return h.Accounts.ResolveUserID(c.Request.Context(), pubid)
}

func (h *Handler) listDevices(c *gin.Context) (any, error) {
	userID, err := h.resolveClient(c)
	if err != nil {
		return nil, err
	}
	if h.Devices == nil {
		return device.List{Items: []device.Device{}}, nil
	}
	return h.Devices.ListForStaff(c.Request.Context(), session.Current(c).ID, userID, "")
}

func (h *Handler) kickDevice(c *gin.Context) (any, error) {
	userID, err := h.resolveClient(c)
	if err != nil {
		return nil, err
	}
	deviceID, err := strconv.ParseInt(c.Param("device"), 10, 64)
	if err != nil || deviceID <= 0 {
		return nil, httpx.Invalid("设备编号不正确")
	}
	if h.Devices == nil {
		return nil, httpx.ErrNotFound
	}
	if err := h.Devices.KickForStaff(c.Request.Context(), session.Current(c).ID, userID, deviceID); err != nil {
		return nil, err
	}
	return nil, nil
}
