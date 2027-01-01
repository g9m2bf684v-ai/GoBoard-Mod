package legacy

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"goboard/internal/config"
)

func routeSet(r *gin.Engine) map[string]bool {
	out := make(map[string]bool)
	for _, route := range r.Routes() {
		out[route.Method+" "+route.Path] = true
	}
	return out
}

func serve(r *gin.Engine, method, path string) int {
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(method, path, nil))
	return w.Code
}

func TestV2BoardAPIRoutesAreGated(t *testing.T) {
	gin.SetMode(gin.TestMode)
	paths := []string{
		"POST /api/v1/passport/auth/login",
		"GET /api/v1/guest/comm/config",
		"GET /api/v1/user/info",
		"GET /api/v1/user/plan/fetch",
		"GET /api/v1/user/notice/fetch",
		"GET /api/v1/user/getSubscribe",
		"GET /api/v1/user/getStat",
		"POST /api/v1/user/coupon/check",
		"GET /api/v1/user/order/fetch",
		"POST /api/v1/user/order/cancel",
		"POST /api/v1/user/order/save",
		"GET /api/v1/user/order/detail",
		"GET /api/v1/user/order/getPaymentMethod",
		"POST /api/v1/user/order/checkout",
		"GET /api/v1/admin/user/fetch",
	}

	off := gin.New()
	(&Handler{Compat: config.CompatConfig{}}).Register(off)
	for _, key := range paths {
		if routeSet(off)[key] {
			t.Fatalf("route %q must not be mounted when v2board_api is false", key)
		}
	}
	if code := serve(off, http.MethodPost, "/api/v1/passport/auth/login"); code != http.StatusNotFound {
		t.Fatalf("disabled legacy login status = %d, want 404", code)
	}

	on := gin.New()
	(&Handler{Compat: config.CompatConfig{V2BoardAPI: true}}).Register(on)
	set := routeSet(on)
	for _, key := range paths {
		if !set[key] {
			t.Fatalf("route %q is missing when v2board_api is true", key)
		}
	}
	// 兼容路由必须保留认证中间件：没有凭据时用户端和管理端都返回原项目的 403。
	for _, path := range []string{
		"/api/v1/user/info", "/api/v1/user/plan/fetch", "/api/v1/user/notice/fetch", "/api/v1/user/getSubscribe",
	} {
		if code := serve(on, http.MethodGet, path); code != http.StatusForbidden {
			t.Fatalf("legacy route %s without auth status = %d, want 403", path, code)
		}
	}
	if code := serve(on, http.MethodGet, "/api/v1/admin/user/fetch"); code != http.StatusForbidden {
		t.Fatalf("legacy admin route without auth status = %d, want 403", code)
	}
}

func TestLegacyCallbackRoutesAreGated(t *testing.T) {
	gin.SetMode(gin.TestMode)
	callbacks := []string{
		"GET /api/v1/guest/payment/notify/:method/:uuid",
		"POST /api/v1/guest/payment/notify/:method/:uuid",
		"POST /api/v1/guest/telegram/webhook",
	}

	off := gin.New()
	// 即使 v2board_api 打开，回调仍应由 legacy_callback 单独控制。
	(&Handler{Compat: config.CompatConfig{V2BoardAPI: true}}).Register(off)
	for _, key := range callbacks {
		if routeSet(off)[key] {
			t.Fatalf("callback route %q must not be mounted when legacy_callback is false", key)
		}
	}
	if code := serve(off, http.MethodPost, "/api/v1/guest/payment/notify/epay/legacy-uuid"); code != http.StatusNotFound {
		t.Fatalf("disabled legacy callback status = %d, want 404", code)
	}

	on := gin.New()
	(&Handler{Compat: config.CompatConfig{LegacyCallback: true}}).Register(on)
	set := routeSet(on)
	for _, key := range callbacks {
		if !set[key] {
			t.Fatalf("callback route %q is missing when legacy_callback is true", key)
		}
	}
	if set["GET /api/v1/user/info"] {
		t.Fatal("legacy_callback alone must not mount v2board user API")
	}
}

func TestCompatRoutesCanBeEnabledTogether(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	(&Handler{Compat: config.CompatConfig{V2BoardAPI: true, LegacyCallback: true}}).Register(r)
	set := routeSet(r)
	for _, key := range []string{
		"GET /api/v1/guest/comm/config",
		"POST /api/v1/guest/telegram/webhook",
		"POST /api/v1/guest/payment/notify/:method/:uuid",
	} {
		if !set[key] {
			t.Fatalf("route %q missing when both flags are enabled", key)
		}
	}
}
