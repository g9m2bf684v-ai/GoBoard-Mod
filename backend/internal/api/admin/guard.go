package admin

import (
	"github.com/gin-gonic/gin"

	"goboard/internal/guard"
	"goboard/internal/httpx"
)

func (h *Handler) testExternalClash(c *gin.Context) (any, error) {
	in, err := httpx.Bind[guard.ExternalClashRule](c)
	if err != nil {
		return nil, err
	}
	if h.Guard == nil {
		return nil, httpx.ErrNotFound
	}
	count, names, err := h.Guard.TestClash(c.Request.Context(), in)
	if err != nil {
		return nil, httpx.Invalid(httpx.Text(err))
	}
	return gin.H{"count": count, "names": names}, nil
}

func (h *Handler) refreshExternalClash(c *gin.Context) (any, error) {
	if h.Guard != nil {
		h.Guard.ClearCache()
	}
	return gin.H{"cleared": true}, nil
}
