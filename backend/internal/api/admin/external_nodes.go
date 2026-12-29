package admin

import (
	"github.com/gin-gonic/gin"

	"goboard/internal/httpx"
	"goboard/internal/service"
)

func (h *Handler) listExternalNodes(c *gin.Context) (any, error) {
	return h.ExternalNodes.List(c.Request.Context())
}

func (h *Handler) getExternalNode(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return h.ExternalNodes.Get(c.Request.Context(), id)
}

func (h *Handler) createExternalNode(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.ExternalNodeInput](c)
	if err != nil {
		return nil, err
	}
	return h.ExternalNodes.Save(c.Request.Context(), 0, in)
}

func (h *Handler) updateExternalNode(c *gin.Context) (any, error) {
	id, in, err := bindWithID[service.ExternalNodeInput](c)
	if err != nil {
		return nil, err
	}
	return h.ExternalNodes.Save(c.Request.Context(), id, in)
}

func (h *Handler) deleteExternalNode(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.ExternalNodes.Delete(c.Request.Context(), id)
}

func (h *Handler) showExternalNode(c *gin.Context) (any, error) {
	id, in, err := bindWithID[struct {
		Show bool `json:"show"`
	}](c)
	if err != nil {
		return nil, err
	}
	return nil, h.ExternalNodes.SetShow(c.Request.Context(), id, in.Show)
}

func (h *Handler) syncExternalNode(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	if err := h.ExternalNodes.SyncDDNSNow(c.Request.Context(), id); err != nil {
		return nil, err
	}
	return true, nil
}

func (h *Handler) healthExternalNode(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	if err := h.ExternalNodes.CheckHealthNow(c.Request.Context(), id); err != nil {
		return nil, err
	}
	return true, nil
}
