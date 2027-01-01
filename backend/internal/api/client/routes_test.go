package client

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func hasRoute(r *gin.Engine, method, path string) bool {
	for _, route := range r.Routes() {
		if route.Method == method && route.Path == path {
			return true
		}
	}
	return false
}

func TestLegacySubscribeRouteGated(t *testing.T) {
	gin.SetMode(gin.TestMode)
	off := gin.New()
	(&Handler{}).Register(off, false)
	if hasRoute(off, http.MethodGet, "/api/v1/client/subscribe") {
		t.Fatal("legacy subscribe route must not be mounted when legacy_subscribe is false")
	}
	w := httptest.NewRecorder()
	off.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/client/subscribe?token=x", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("disabled legacy subscribe status = %d, want 404", w.Code)
	}

	on := gin.New()
	(&Handler{}).Register(on, true)
	if !hasRoute(on, http.MethodGet, "/api/v1/client/subscribe") {
		t.Fatal("legacy subscribe route is missing when legacy_subscribe is true")
	}
}
