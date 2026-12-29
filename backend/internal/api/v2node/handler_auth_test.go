package v2node

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"goboard/internal/service"
)

type fakeSettingsSource struct{ s *service.Settings }

func (f fakeSettingsSource) Get() *service.Settings { return f.s }

func TestNodeTokenQueryFlag(t *testing.T) {
	gin.SetMode(gin.TestMode)
	enabled := fakeSettingsSource{s: &service.Settings{Server: service.ServerSettings{AllowQueryToken: true}}}
	disabled := fakeSettingsSource{s: &service.Settings{Server: service.ServerSettings{AllowQueryToken: false}}}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/api/v2/server/config?token=query-token", nil)
	if got := nodeToken(c, NewHandler(nil, disabled).allowQueryToken()); got != "" {
		t.Fatalf("query token accepted while disabled: %q", got)
	}
	if got := nodeToken(c, NewHandler(nil, enabled).allowQueryToken()); got != "query-token" {
		t.Fatalf("query token = %q", got)
	}
	c.Request.Header.Set("X-Token", "header-token")
	if got := nodeToken(c, NewHandler(nil, disabled).allowQueryToken()); got != "header-token" {
		t.Fatalf("header token = %q", got)
	}
	c.Request = httptest.NewRequest("GET", "/api/v2/server/machine/config?token=query-token", nil)
	if got := NewHandler(nil, disabled).machineToken(c); got != "" {
		t.Fatalf("machine query token accepted while disabled: %q", got)
	}
	if got := NewHandler(nil, enabled).machineToken(c); got != "query-token" {
		t.Fatalf("machine query token = %q", got)
	}
	c.Request.Header.Set("Authorization", "Bearer gvm_token")
	if got := NewHandler(nil, disabled).machineToken(c); got != "gvm_token" {
		t.Fatalf("machine bearer token = %q", got)
	}
}
