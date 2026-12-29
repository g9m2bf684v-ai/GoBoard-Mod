package admin

import (
	"github.com/gin-gonic/gin"

	"goboard/internal/httpx"
	"goboard/internal/service"
)

func (h *Handler) listSubSites(c *gin.Context) (any, error) {
	return h.SubSites.List(c.Request.Context())
}

func (h *Handler) createSubSite(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.SubSiteInput](c)
	if err != nil {
		return nil, err
	}
	return h.SubSites.Save(c.Request.Context(), 0, in)
}

func (h *Handler) updateSubSite(c *gin.Context) (any, error) {
	id, in, err := bindWithID[service.SubSiteInput](c)
	if err != nil {
		return nil, err
	}
	return h.SubSites.Save(c.Request.Context(), id, in)
}

func (h *Handler) setSubSiteEnabled(c *gin.Context) (any, error) {
	id, in, err := bindWithID[struct {
		Enabled bool `json:"enabled"`
	}](c)
	if err != nil {
		return nil, err
	}
	if err := h.SubSites.SetEnabled(c.Request.Context(), id, in.Enabled); err != nil {
		return nil, err
	}
	return nil, nil
}

func (h *Handler) deleteSubSite(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.SubSites.Delete(c.Request.Context(), id)
}
