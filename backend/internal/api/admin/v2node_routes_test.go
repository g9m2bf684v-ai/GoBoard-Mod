package admin

import (
	"testing"

	"github.com/gin-gonic/gin"
)

// TestV2NodeRoutesRegister guards the admin route tree against duplicate or
// shadowed Gin paths. It does not need a database because no handler runs.
func TestV2NodeRoutesRegister(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := &Handler{}
	h.Register(r.Group("/api/v1/admin"))
	want := map[string]bool{
		"GET /api/v1/admin/v2node/nodes":                  true,
		"GET /api/v1/admin/machines":                      true,
		"POST /api/v1/admin/machines":                     true,
		"PUT /api/v1/admin/machines/:id":                  true,
		"POST /api/v1/admin/machines/:id/enroll":          true,
		"POST /api/v1/admin/machines/:id/revoke":          true,
		"DELETE /api/v1/admin/machines/:id":               true,
		"GET /api/v1/admin/servers/:id/v2node":            true,
		"PUT /api/v1/admin/servers/:id/v2node":            true,
		"POST /api/v1/admin/v2node/nodes/sort":            true,
		"DELETE /api/v1/admin/servers/:id/v2node":         true,
		"GET /api/v1/admin/risk/blacklist":                true,
		"POST /api/v1/admin/risk/blacklist":               true,
		"DELETE /api/v1/admin/risk/blacklist/:id":         true,
		"GET /api/v1/admin/risk/activities":               true,
		"GET /api/v1/admin/users/:id/devices":             true,
		"DELETE /api/v1/admin/users/:id/devices":          true,
		"DELETE /api/v1/admin/users/:id/devices/:device":  true,
		"PUT /api/v1/admin/users/:id/staff":               true,
		"POST /api/v1/admin/guard/external-clash/test":    true,
		"POST /api/v1/admin/guard/external-clash/refresh": true,
		"GET /api/v1/admin/period-logs":                   true,
		"GET /api/v1/admin/balance-logs":                  true,
		"GET /api/v1/admin/audit-rules":                   true,
		"POST /api/v1/admin/audit-rules":                  true,
		"PUT /api/v1/admin/audit-rules/:id":               true,
		"DELETE /api/v1/admin/audit-rules/:id":            true,
		"GET /api/v1/admin/sub-sites":                     true,
		"POST /api/v1/admin/sub-sites":                    true,
		"PUT /api/v1/admin/sub-sites/:id":                 true,
		"PUT /api/v1/admin/sub-sites/:id/enabled":         true,
		"DELETE /api/v1/admin/sub-sites/:id":              true,
		"GET /api/v1/admin/plugins":                       true,
		"POST /api/v1/admin/plugins/webhook/test":         true,
		"GET /api/v1/admin/devices":                       true,
		"POST /api/v1/admin/devices/:id/kick":             true,
		"DELETE /api/v1/admin/devices/:id":                true,
		"POST /api/v1/admin/devices/user/:user_id/kick":   true,
		"POST /api/v1/admin/users/batch":                  true,
		"GET /api/v1/admin/staff":                         true,
	}
	got := map[string]bool{}
	for _, route := range r.Routes() {
		got[route.Method+" "+route.Path] = true
	}
	for route := range want {
		if !got[route] {
			t.Errorf("missing admin route %s", route)
		}
	}
}
