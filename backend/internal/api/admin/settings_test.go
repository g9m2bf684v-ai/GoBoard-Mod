package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"

	"goboard/internal/auth"
	"goboard/internal/httpx"
	"goboard/internal/service"
	"goboard/internal/store"
	storedb "goboard/internal/store/db"
)

func TestGetSettingsIncludesDefaultClientDownloads(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	mock.ExpectQuery(`SELECT name, value, updated_at FROM setting`).
		WillReturnRows(sqlmock.NewRows([]string{"name", "value", "updated_at"}))
	st := &store.Store{Queries: storedb.New(sqlDB), DB: sqlDB}
	settings, err := service.NewSettingsStore(context.Background(), st)
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{Settings: settings, Backups: &service.Backups{}}
	data, err := h.getSettings(nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Client struct {
			Downloads []service.ClientDownload `json:"downloads"`
		} `json:"client"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Client.Downloads) != 4 || out.Client.Downloads[0].Platform != "ios" || out.Client.Downloads[3].Platform != "windows" {
		t.Fatalf("admin settings downloads = %+v", out.Client.Downloads)
	}
	if out.Client.Downloads[0].TutorialTitle["en"] == "" || out.Client.Downloads[0].TutorialHTML["en"] == "" || out.Client.Downloads[0].Subtitle == "" {
		t.Fatalf("admin settings download details = %+v", out.Client.Downloads[0])
	}
	if got := settings.Get().Client.Downloads; len(got) != 0 {
		t.Fatalf("admin read should not persist seeded downloads: %+v", got)
	}
}

func TestClientDownloadDefaultsEndpoint(t *testing.T) {
	h := &Handler{}
	data, err := h.clientDownloadDefaults(nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Downloads []service.ClientDownload `json:"downloads"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Downloads) != 4 || out.Downloads[1].Platform != "android" || out.Downloads[1].TutorialTitle["vi"] == "" || len(out.Downloads[1].TutorialHTML) != 8 {
		t.Fatalf("default endpoint downloads = %+v", out.Downloads)
	}
}

func TestClientDownloadDefaultsRejectsNonAdminToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	mock.ExpectQuery(`SELECT name, value, updated_at FROM setting`).
		WillReturnRows(sqlmock.NewRows([]string{"name", "value", "updated_at"}))
	st := &store.Store{Queries: storedb.New(sqlDB), DB: sqlDB}
	settings, err := service.NewSettingsStore(context.Background(), st)
	if err != nil {
		t.Fatal(err)
	}
	tokens := auth.NewTokens([]byte("settings-test-secret"))
	accounts, err := service.NewAccounts(st, service.AccountDeps{Tokens: tokens, Jobs: service.NewJobs(st)})
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{Accounts: accounts, Settings: settings}
	r := gin.New()
	h.Register(r.Group("/api/v1/admin"))
	userToken, err := tokens.Issue(auth.AudienceUser, auth.Claims{
		AccountID: 7, SessionID: 8, Version: 1, ExpiresAt: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"", userToken} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/settings/client/defaults", nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
	}
}

func TestUpdateAppearanceRejectsInvalidEzSeason(t *testing.T) {
	gin.SetMode(gin.TestMode)
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	mock.ExpectQuery(`SELECT name, value, updated_at FROM setting`).
		WillReturnRows(sqlmock.NewRows([]string{"name", "value", "updated_at"}))
	st := &store.Store{Queries: storedb.New(sqlDB), DB: sqlDB}
	settings, err := service.NewSettingsStore(context.Background(), st)
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{Settings: settings}
	r := gin.New()
	r.PUT("/settings/:group", func(c *gin.Context) {
		c.Set("user", &storedb.User{ID: 1})
		c.Set("session", int64(1))
		httpx.Handler(h.updateSettings).Gin(c)
	})
	req := httptest.NewRequest(http.MethodPut, "/settings/appearance", strings.NewReader(`{"ez_season":"monsoon"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateCrispRejectsInvalidWebsiteID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	mock.ExpectQuery(`SELECT name, value, updated_at FROM setting`).
		WillReturnRows(sqlmock.NewRows([]string{"name", "value", "updated_at"}))
	st := &store.Store{Queries: storedb.New(sqlDB), DB: sqlDB}
	settings, err := service.NewSettingsStore(context.Background(), st)
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{Settings: settings}
	r := gin.New()
	r.PUT("/settings/:group", func(c *gin.Context) {
		c.Set("user", &storedb.User{ID: 1})
		c.Set("session", int64(1))
		httpx.Handler(h.updateSettings).Gin(c)
	})
	req := httptest.NewRequest(http.MethodPut, "/settings/crisp", strings.NewReader(`{"crisp_enabled":true,"crisp_website_id":"bad"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
