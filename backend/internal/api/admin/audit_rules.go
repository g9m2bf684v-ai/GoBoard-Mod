package admin

import (
	"github.com/gin-gonic/gin"

	"goboard/internal/httpx"
	"goboard/internal/service"
)

func (h *Handler) listAuditRules(c *gin.Context) (any, error) {
	return h.Routes.AuditRulesAll(c.Request.Context())
}

func (h *Handler) createAuditRule(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.AuditRuleInput](c)
	if err != nil {
		return nil, err
	}
	return newID(h.Routes.CreateAuditRule(c.Request.Context(), in))
}

func (h *Handler) updateAuditRule(c *gin.Context) (any, error) {
	id, in, err := bindWithID[service.AuditRuleInput](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Routes.UpdateAuditRule(c.Request.Context(), id, in)
}

func (h *Handler) deleteAuditRule(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.Routes.DeleteAuditRule(c.Request.Context(), id)
}
