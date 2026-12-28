package user

import (
	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/device"
	"goboard/internal/httpx"
)

func (h *Handler) listDevices(c *gin.Context) (any, error) {
	if h.Devices == nil {
		return device.List{Items: []device.Device{}}, nil
	}
	current := device.FromRequest(c).ID
	return h.Devices.List(c.Request.Context(), session.Current(c).ID, current)
}

func (h *Handler) deleteDevice(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	if h.Devices == nil {
		return nil, httpx.ErrNotFound
	}
	if err := h.Devices.Remove(c.Request.Context(), session.Current(c).ID, id); err != nil {
		return nil, err
	}
	return nil, nil
}
