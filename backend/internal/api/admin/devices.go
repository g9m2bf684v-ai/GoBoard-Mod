package admin

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"goboard/internal/device"
	"goboard/internal/httpx"
)

func (h *Handler) listUserDevices(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	if h.Devices == nil {
		return device.List{Items: []device.Device{}}, nil
	}
	return h.Devices.List(c.Request.Context(), id, "")
}

func (h *Handler) deleteUserDevice(c *gin.Context) (any, error) {
	userID, err := httpx.ID(c)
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
	if err := h.Devices.Kick(c.Request.Context(), userID, deviceID); err != nil {
		return nil, err
	}
	return nil, nil
}

func (h *Handler) deleteUserDevices(c *gin.Context) (any, error) {
	userID, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	if h.Devices == nil {
		return nil, nil
	}
	n, err := h.Devices.KickUser(c.Request.Context(), userID)
	if err != nil {
		return nil, err
	}
	return gin.H{"removed": n}, nil
}

func (h *Handler) listDevices(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	if h.Devices == nil {
		return httpx.List[device.AdminDevice]{Items: []device.AdminDevice{}}, nil
	}
	items, total, err := h.Devices.ListAllFiltered(c.Request.Context(), device.AdminDeviceFilter{
		Query: c.Query("q"), User: c.Query("user"), Device: c.Query("device"), IP: c.Query("ip"), Status: c.Query("status"),
	}, page)
	if err != nil {
		return nil, err
	}
	if h.Tracker != nil {
		counts := h.Tracker.DeviceCounts()
		for i := range items {
			items[i].OnlineDevices = counts[items[i].UserID]
			items[i].AliveIP = items[i].OnlineDevices
		}
	}
	if len(items) > 0 {
		ids := make([]int64, 0, len(items))
		seen := map[int64]struct{}{}
		for i := range items {
			if _, ok := seen[items[i].UserID]; !ok {
				seen[items[i].UserID] = struct{}{}
				ids = append(ids, items[i].UserID)
			}
		}
		slots, err := h.Devices.SlotCounts(c.Request.Context(), ids)
		if err != nil {
			return nil, err
		}
		for i := range items {
			items[i].DeviceCount = slots[items[i].UserID]
		}
	}
	return httpx.List[device.AdminDevice]{Items: items, Total: total}, nil
}

func (h *Handler) kickDevice(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	if h.Devices == nil {
		return nil, httpx.ErrNotFound
	}
	if err := h.Devices.KickDevice(c.Request.Context(), id); err != nil {
		return nil, err
	}
	return nil, nil
}

func (h *Handler) kickUserDevices(c *gin.Context) (any, error) {
	userID, err := strconv.ParseInt(c.Param("user_id"), 10, 64)
	if err != nil || userID <= 0 {
		return nil, httpx.Invalid("用户编号不正确")
	}
	if h.Devices == nil {
		return nil, nil
	}
	n, err := h.Devices.KickUser(c.Request.Context(), userID)
	if err != nil {
		return nil, err
	}
	return gin.H{"removed": n}, nil
}
