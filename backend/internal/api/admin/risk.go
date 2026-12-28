package admin

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/httpx"
	"goboard/internal/risk"
)

func (h *Handler) listRiskBlacklist(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	if h.Risk == nil {
		return httpx.List[risk.BlacklistItem]{Items: []risk.BlacklistItem{}, Total: 0}, nil
	}
	items, total, err := h.Risk.ListBlacklist(c.Request.Context(), page)
	if err != nil {
		return nil, err
	}
	return httpx.List[risk.BlacklistItem]{Items: items, Total: total}, nil
}

func (h *Handler) addRiskBlacklist(c *gin.Context) (any, error) {
	in, err := httpx.Bind[risk.ManualBanInput](c)
	if err != nil {
		return nil, err
	}
	if h.Risk == nil {
		return nil, httpx.ErrNotFound
	}
	if err := h.Risk.AddManual(c.Request.Context(), in, session.ActorOf(c).UserID); err != nil {
		return nil, err
	}
	return nil, nil
}

func (h *Handler) removeRiskBlacklist(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	if h.Risk == nil {
		return nil, httpx.ErrNotFound
	}
	if err := h.Risk.RemoveBlacklist(c.Request.Context(), id); err != nil {
		return nil, err
	}
	return nil, nil
}

func (h *Handler) listRiskActivities(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	if h.Risk == nil {
		return httpx.List[risk.Activity]{Items: []risk.Activity{}, Total: 0}, nil
	}
	filter := risk.ActivityFilter{Event: c.Query("event"), IP: c.Query("ip")}
	if raw := c.Query("user_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			return nil, httpx.Invalid("用户编号不正确")
		}
		filter.UserID = id
	}
	items, total, err := h.Risk.ListActivities(c.Request.Context(), filter, page)
	if err != nil {
		return nil, err
	}
	return httpx.List[risk.Activity]{Items: items, Total: total}, nil
}
