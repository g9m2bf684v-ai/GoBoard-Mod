package user

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func orderTestContext(ua, origin string) *gin.Context {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/api/v1/user/orders", nil)
	c.Request.Header.Set("User-Agent", ua)
	if origin != "" {
		c.Request.Header.Set("Origin", origin)
	}
	return c
}

func TestOrderOriginPrefersConfiguredClientUA(t *testing.T) {
	rules := "Clash Verge=clash-verge\nShadowrocket=Shadowrocket"
	if got := orderOrigin(orderTestContext("Clash-Verge/1.0", "https://site.example.com"), rules); got != "client:Clash Verge" {
		t.Fatalf("client origin = %q", got)
	}
	if got := orderOrigin(orderTestContext("Mozilla/5.0", "https://site.example.com"), rules); got != "web:site.example.com" {
		t.Fatalf("web origin = %q", got)
	}
	if got := orderOrigin(orderTestContext("Mozilla/5.0", ""), rules); got != "web" {
		t.Fatalf("browser origin = %q", got)
	}
	if got := orderOrigin(orderTestContext("curl/8.0", ""), rules); got != "client" {
		t.Fatalf("unknown client origin = %q", got)
	}
}
