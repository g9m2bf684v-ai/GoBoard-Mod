package staff

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"

	"goboard/internal/service"
	"goboard/internal/store"
)

func testStaffSites(t *testing.T) *service.SubSites {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectQuery(`SELECT staff_id, domain, staff_path FROM staff_site WHERE enabled ORDER BY id`).
		WillReturnRows(sqlmock.NewRows([]string{"staff_id", "domain", "staff_path"}).
			AddRow(int64(7), "staff.example.com", "abc123xyz"))
	sites, err := service.NewSubSites(&store.Store{DB: db}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	return sites
}

func TestStaffRoutesRejectMissingOrWrongStaffPath(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &Handler{SubSites: testStaffSites(t)}
	r := gin.New()
	h.Register(r.Group("/api/v1/staff"))
	cases := []struct {
		method string
		target string
		host   string
		header string
		want   int
	}{
		{http.MethodPost, "/api/v1/staff/auth/login", "staff.example.com", "", http.StatusNotFound},
		{http.MethodPost, "/api/v1/staff/auth/login", "staff.example.com", "wrongpath", http.StatusNotFound},
		{http.MethodGet, "/api/v1/staff/dashboard", "staff.example.com", "", http.StatusNotFound},
		{http.MethodGet, "/api/v1/staff/dashboard", "staff.example.com", "wrongpath", http.StatusNotFound},
		// A valid path but no staff token must pass the path guard and reach auth.
		{http.MethodGet, "/api/v1/staff/dashboard", "staff.example.com", "abc123xyz", http.StatusUnauthorized},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.target, nil)
		req.Host = tc.host
		if tc.header != "" {
			req.Header.Set("X-Staff-Path", tc.header)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s %s header=%q status = %d, want %d; body=%s",
				tc.method, tc.target, tc.header, rec.Code, tc.want, rec.Body.String())
		}
	}
}

func TestStaffPathGuardAllowsConfiguredPath(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &Handler{SubSites: testStaffSites(t)}
	r := gin.New()
	r.GET("/guarded", h.staffPathGuard(), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	cases := []struct {
		host   string
		header string
		want   int
	}{
		{"staff.example.com", "abc123xyz", http.StatusNoContent},
		{"staff.example.com", "/ABC123XYZ/", http.StatusNoContent},
		{"panel.example.com", "abc123xyz", http.StatusNoContent},
		{"staff.example.com", "anotherpath", http.StatusNotFound},
		{"other.example.com", "abc123xyz", http.StatusNoContent},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, "/guarded", nil)
		req.Host = tc.host
		req.Header.Set("X-Staff-Path", tc.header)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("host=%q header=%q status = %d, want %d; body=%s",
				tc.host, tc.header, rec.Code, tc.want, rec.Body.String())
		}
	}
}
