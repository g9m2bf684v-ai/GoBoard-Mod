package staff

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"goboard/internal/httpx"
	"goboard/internal/service"
)

func TestStaffUserCreateAcceptsAndIgnoresSensitivePayload(t *testing.T) {
	gin.SetMode(gin.TestMode)
	body := `{
		"email":"client@example.com","password":"Password123!","plan_id":9,"period":"weekly",
		"is_admin":1,"is_staff":1,"balance":99999,"inviter_id":99,
		"remarks":"ignored","device_limit":999,"transfer_enable":1,
		"expired_at":"2020-01-01T00:00:00Z"
	}`
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/staff/users", strings.NewReader(body))
	in, err := httpx.Bind[service.StaffCreateUserInput](c)
	if err != nil {
		t.Fatalf("bind failed: %v", err)
	}
	if in.Email != "client@example.com" || in.PlanID == nil || *in.PlanID != 9 || in.Period != "weekly" {
		t.Fatalf("legitimate fields = %+v", in)
	}
	// These fields are deliberately accepted only to be ignored by the service.
	if in.IsAdmin == nil || in.IsStaff == nil || in.InviterID == nil {
		t.Fatalf("sensitive fields were not absorbed: %+v", in.StaffIgnoredFields)
	}
}
