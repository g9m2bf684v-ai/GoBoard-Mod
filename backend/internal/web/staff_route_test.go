package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/service"
	"goboard/internal/store"
)

type webStaffRoute struct {
	StaffID   int64
	Domain    string
	StaffPath string
}

func webStaffSitesForTest(t *testing.T, routes ...webStaffRoute) *service.SubSites {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	rows := sqlmock.NewRows([]string{"staff_id", "domain", "staff_path"})
	for _, route := range routes {
		rows.AddRow(route.StaffID, route.Domain, route.StaffPath)
	}
	mock.ExpectQuery(`SELECT staff_id, domain, staff_path FROM staff_site WHERE enabled ORDER BY id`).
		WillReturnRows(rows)
	sub, err := service.NewSubSites(&store.Store{DB: db}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	return sub
}

func webStaffPagesForTest(t *testing.T, sites *service.SubSites) *Pages {
	t.Helper()
	userIndex := `<!doctype html><html><head><title>User</title><link rel="icon" href="/favicon.ico"><script type="module" src="/assets/index-abc.js"></script></head><body>User shell</body></html>`
	staffIndex := `<!doctype html><html><head><title>Staff console</title><script type="module" src="/assets/index-abc.js"></script></head><body>Sign in to staff console</body></html>`
	return &Pages{
		settings:   webSettingsForTest(t, "{}"),
		config:     func(*service.Settings) any { return map[string]any{} },
		api:        http.NotFoundHandler(),
		user:       fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte(userIndex)}},
		admin:      fstest.MapFS{},
		staff:      fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte(staffIndex)}},
		staffSites: sites,
	}
}

func TestStaffPageRequiresStaffPathPrefix(t *testing.T) {
	sites := webStaffSitesForTest(t, webStaffRoute{
		StaffID: 7, Domain: "staff.example.com", StaffPath: "abc123xyz",
	})
	pages := webStaffPagesForTest(t, sites)
	for _, target := range []string{
		"/", "/login", "/wrong-path/login", "//login", "/./login",
		"/%2flogin", "/../login", "/%2e%2e/login", "/staff/login",
	} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Host = "staff.example.com"
		rec := httptest.NewRecorder()
		pages.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s status = %d, want 404; body=%s", target, rec.Code, rec.Body.String())
			continue
		}
		if strings.Contains(rec.Body.String(), "Sign in to staff console") {
			t.Errorf("%s leaked the staff login page", target)
		}
	}
}

func TestStaffPageServesConfiguredStaffPath(t *testing.T) {
	sites := webStaffSitesForTest(t, webStaffRoute{
		StaffID: 7, Domain: "staff.example.com", StaffPath: "abc123xyz",
	})
	pages := webStaffPagesForTest(t, sites)
	for _, target := range []string{"/abc123xyz", "/abc123xyz/", "/abc123xyz/login"} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Host = "staff.example.com"
		rec := httptest.NewRecorder()
		pages.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200; body=%s", target, rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if !strings.Contains(body, "Sign in to staff console") {
			t.Fatalf("%s body missing staff login: %s", target, body)
		}
		if !strings.Contains(body, `src="/abc123xyz/assets/index-abc.js"`) {
			t.Fatalf("%s did not rewrite assets to the staff path: %s", target, body)
		}
	}
}

func TestStaffBuiltinMountDisabledWhenSubSitesExist(t *testing.T) {
	sites := webStaffSitesForTest(t, webStaffRoute{
		StaffID: 7, Domain: "staff.example.com", StaffPath: "abc123xyz",
	})
	pages := webStaffPagesForTest(t, sites)
	req := httptest.NewRequest(http.MethodGet, "/staff/login", nil)
	req.Host = "panel.example.com"
	rec := httptest.NewRecorder()
	pages.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("built-in /staff status = %d, want 404; body=%s", rec.Code, rec.Body.String())
	}
}

func TestStaffBuiltinMountRemainsWhenNoSubSites(t *testing.T) {
	pages := webStaffPagesForTest(t, webStaffSitesForTest(t))
	req := httptest.NewRequest(http.MethodGet, "/staff/login", nil)
	req.Host = "panel.example.com"
	rec := httptest.NewRecorder()
	pages.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Sign in to staff console") {
		t.Fatalf("built-in /staff status = %d; body=%s", rec.Code, rec.Body.String())
	}
}
