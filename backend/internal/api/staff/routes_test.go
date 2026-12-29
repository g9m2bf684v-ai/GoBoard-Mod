package staff

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"goboard/internal/service"
)

func TestStaffRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := &Handler{Accounts: &service.Accounts{}}
	h.Register(r.Group("/api/v1/staff"))
	want := map[string]bool{
		"POST /api/v1/staff/auth/login":                       true,
		"GET /api/v1/staff/profile":                           true,
		"PUT /api/v1/staff/password":                          true,
		"GET /api/v1/staff/sessions":                          true,
		"DELETE /api/v1/staff/sessions/:id":                   true,
		"DELETE /api/v1/staff/sessions":                       true,
		"GET /api/v1/staff/clients":                           true,
		"GET /api/v1/staff/clients/:pubid/devices":            true,
		"DELETE /api/v1/staff/clients/:pubid/devices/:device": true,
		"POST /api/v1/staff/auth/logout":                      true,
	}
	for _, route := range r.Routes() {
		delete(want, route.Method+" "+route.Path)
		switch route.Path {
		case "/api/v1/staff/devices", "/api/v1/staff/sub-sites", "/api/v1/staff/audit-rules":
			t.Errorf("admin-only route exposed on staff site: %s %s", route.Method, route.Path)
		}
	}
	for route := range want {
		t.Errorf("missing route %s", route)
	}
	// Verify the staff-only session guard is attached to a private route.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/staff/clients", nil)
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("clients without session: %d", rec.Code)
	}
}
