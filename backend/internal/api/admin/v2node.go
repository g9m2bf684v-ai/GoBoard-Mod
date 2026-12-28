package admin

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"goboard/internal/httpx"
	"goboard/internal/v2node"
)

func (h *Handler) listV2NodeNodes(c *gin.Context) (any, error) {
	return h.V2Node.Nodes(c.Request.Context())
}

func (h *Handler) listMachines(c *gin.Context) (any, error) {
	return h.V2Node.MachineList(c.Request.Context())
}

func (h *Handler) createMachine(c *gin.Context) (any, error) {
	in, err := httpx.Bind[v2node.MachineInput](c)
	if err != nil {
		return nil, err
	}
	return h.V2Node.CreateMachine(c.Request.Context(), in)
}

func (h *Handler) updateMachine(c *gin.Context) (any, error) {
	id, in, err := bindWithID[v2node.MachineInput](c)
	if err != nil {
		return nil, err
	}
	return h.V2Node.UpdateMachine(c.Request.Context(), id, in)
}

func (h *Handler) reenrollMachine(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return h.V2Node.ReenrollMachine(c.Request.Context(), id)
}

// The API uses standard path ids, like the other GoBoard admin routes.
func (h *Handler) revokeMachine(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.V2Node.RevokeMachine(c.Request.Context(), id)
}

func (h *Handler) deleteMachine(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.V2Node.DeleteMachine(c.Request.Context(), id)
}

func (h *Handler) sortMachines(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		IDs []int64 `json:"ids"`
	}](c)
	if err != nil {
		return nil, err
	}
	return nil, h.V2Node.SortMachines(c.Request.Context(), in.IDs)
}

func (h *Handler) sortV2NodeNodes(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		IDs []int64 `json:"ids"`
	}](c)
	if err != nil {
		return nil, err
	}
	return nil, h.V2Node.SortNodes(c.Request.Context(), in.IDs)
}

func (h *Handler) getV2NodeNode(c *gin.Context) (any, error) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		return nil, httpx.ErrNotFound
	}
	return h.V2Node.GetNodeSettings(c.Request.Context(), id)
}

func (h *Handler) saveV2NodeNode(c *gin.Context) (any, error) {
	id, in, err := bindWithID[v2node.NodeSettingsInput](c)
	if err != nil {
		return nil, err
	}
	return h.V2Node.SaveNodeSettings(c.Request.Context(), id, in)
}

func (h *Handler) deleteV2NodeNode(c *gin.Context) (any, error) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		return nil, httpx.ErrNotFound
	}
	return nil, h.V2Node.DeleteNodeSettings(c.Request.Context(), id)
}
