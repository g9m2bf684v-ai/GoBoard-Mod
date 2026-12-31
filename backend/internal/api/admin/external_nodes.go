package admin

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"goboard/internal/httpx"
	"goboard/internal/service"
)

func (h *Handler) listExternalNodes(c *gin.Context) (any, error) {
	return h.ExternalNodes.List(c.Request.Context())
}

func (h *Handler) healthExternalNodes(c *gin.Context) (any, error) {
	return h.ExternalNodes.HealthItems(c.Request.Context(), c.Query("filter"))
}

func (h *Handler) externalDDNSHistory(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	limit := 0
	if raw := c.Query("limit"); raw != "" {
		if limit, err = strconv.Atoi(raw); err != nil || limit <= 0 {
			return nil, httpx.ErrBadRequest
		}
	}
	return h.ExternalNodes.DDNSIPHistory(c.Request.Context(), id, limit)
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

func (h *Handler) batchSyncExternalNodes(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		IDs []int64 `json:"ids"`
	}](c)
	if err != nil {
		return nil, err
	}
	return h.ExternalNodes.BatchSyncDDNS(c.Request.Context(), in.IDs)
}

func (h *Handler) batchShowExternalNodes(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		IDs  []int64 `json:"ids"`
		Show bool    `json:"show"`
	}](c)
	if err != nil {
		return nil, err
	}
	n, err := h.ExternalNodes.BatchSetShow(c.Request.Context(), in.IDs, in.Show)
	if err != nil {
		return nil, err
	}
	return map[string]any{"updated": n}, nil
}

func (h *Handler) batchGroupExternalNodes(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		IDs         []int64 `json:"ids"`
		NodeGroupID *int64  `json:"node_group_id"`
	}](c)
	if err != nil {
		return nil, err
	}
	n, err := h.ExternalNodes.BatchSetNodeGroup(c.Request.Context(), in.IDs, in.NodeGroupID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"updated": n}, nil
}

func (h *Handler) batchGroupsExternalNodes(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		IDs      []int64 `json:"ids"`
		GroupIDs []int64 `json:"group_ids"`
	}](c)
	if err != nil {
		return nil, err
	}
	n, err := h.ExternalNodes.BatchSetGroups(c.Request.Context(), in.IDs, in.GroupIDs)
	if err != nil {
		return nil, err
	}
	return map[string]any{"updated": n}, nil
}

func (h *Handler) batchProxyExternalNodes(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		IDs      []int64 `json:"ids"`
		ProxyURL string  `json:"proxy_url"`
	}](c)
	if err != nil {
		return nil, err
	}
	n, err := h.ExternalNodes.BatchSetProxyURL(c.Request.Context(), in.IDs, in.ProxyURL)
	if err != nil {
		return nil, err
	}
	return map[string]any{"updated": n}, nil
}

func (h *Handler) batchDeleteExternalNodes(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		IDs []int64 `json:"ids"`
	}](c)
	if err != nil {
		return nil, err
	}
	n, err := h.ExternalNodes.BatchDelete(c.Request.Context(), in.IDs)
	if err != nil {
		return nil, err
	}
	return map[string]any{"deleted": n}, nil
}

func (h *Handler) testExternalNodeProxy(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.ExternalProxyTestInput](c)
	if err != nil {
		return nil, err
	}
	return h.ExternalNodes.TestProxy(c.Request.Context(), in)
}
