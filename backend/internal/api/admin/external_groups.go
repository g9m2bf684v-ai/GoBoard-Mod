package admin

import (
	"github.com/gin-gonic/gin"

	"goboard/internal/httpx"
	"goboard/internal/service"
)

func (h *Handler) listExternalNodeGroups(c *gin.Context) (any, error) {
	return h.ExternalNodes.ListGroups(c.Request.Context())
}

func (h *Handler) createExternalNodeGroup(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		Name string `json:"name"`
		Sort int32  `json:"sort"`
	}](c)
	if err != nil {
		return nil, err
	}
	return h.ExternalNodes.SaveGroup(c.Request.Context(), 0, in.Name, in.Sort)
}

func (h *Handler) updateExternalNodeGroup(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	in, err := httpx.Bind[struct {
		Name string `json:"name"`
		Sort int32  `json:"sort"`
	}](c)
	if err != nil {
		return nil, err
	}
	return h.ExternalNodes.SaveGroup(c.Request.Context(), id, in.Name, in.Sort)
}

func (h *Handler) deleteExternalNodeGroup(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.ExternalNodes.DeleteGroup(c.Request.Context(), id)
}

func (h *Handler) importExternalNodes(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		Source        string  `json:"source"`
		Content       string  `json:"content"`
		GroupIDs      []int64 `json:"group_ids"`
		PlanIDs       []int64 `json:"plan_ids"`
		NodeGroupID   *int64  `json:"node_group_id"`
		Show          *bool   `json:"show"`
		HealthEnabled *bool   `json:"health_enabled"`
	}](c)
	if err != nil {
		return nil, err
	}
	show, health := true, true
	if in.Show != nil {
		show = *in.Show
	}
	if in.HealthEnabled != nil {
		health = *in.HealthEnabled
	}
	return h.ExternalNodes.Import(c.Request.Context(), in.Source, in.Content, service.ExternalImportOptions{
		GroupIDs: in.GroupIDs, PlanIDs: in.PlanIDs, NodeGroupID: in.NodeGroupID,
		Show: show, HealthEnabled: health,
	})
}
