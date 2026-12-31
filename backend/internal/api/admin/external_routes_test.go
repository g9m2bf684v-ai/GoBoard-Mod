package admin

import (
	"testing"

	"github.com/gin-gonic/gin"
)

// Registering the whole admin router must not panic (for example because a
// static batch route conflicts with the :id wildcard), and the new external
// node endpoints must be present.
func TestExternalNodeBulkRoutesRegistered(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	(&Handler{}).Register(r.Group("/api/v1/admin"))
	found := map[string]bool{}
	for _, route := range r.Routes() {
		found[route.Method+" "+route.Path] = true
	}
	for _, want := range []string{
		"POST /api/v1/admin/external-nodes/batch-sync-doh",
		"POST /api/v1/admin/external-nodes/batch-show",
		"POST /api/v1/admin/external-nodes/batch-group",
		"POST /api/v1/admin/external-nodes/batch-groups",
		"POST /api/v1/admin/external-nodes/batch-proxy",
		"POST /api/v1/admin/external-nodes/batch-delete",
		"POST /api/v1/admin/external-nodes/test-proxy",
		"GET /api/v1/admin/external-nodes/ddns-health",
		"POST /api/v1/admin/external-nodes/:id/health-check",
		"POST /api/v1/admin/external-nodes/:id/doh-sync",
		"GET /api/v1/admin/external-nodes/:id/ddns-ip-history",
		"POST /api/v1/admin/external-nodes/batch-ddns",
		"POST /api/v1/admin/external-nodes/batch-interval",
		"POST /api/v1/admin/external-nodes/batch-health-mode",
		"POST /api/v1/admin/external-nodes/batch-record-type",
		"POST /api/v1/admin/external-nodes/batch-doh",
		"POST /api/v1/admin/external-nodes/batch-cf",
	} {
		if !found[want] {
			t.Errorf("missing route %s", want)
		}
	}
}
