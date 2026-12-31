package session

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"

	"goboard/internal/auth"
	"goboard/internal/service"
	"goboard/internal/store"
	storedb "goboard/internal/store/db"
)

func newAuthTestAccounts(t *testing.T) (*service.Accounts, *auth.Tokens, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	st := &store.Store{Queries: storedb.New(db), DB: db}
	tokens := auth.NewTokens([]byte("test-secret"))
	accounts, err := service.NewAccounts(st, service.AccountDeps{Tokens: tokens, Jobs: service.NewJobs(st)})
	if err != nil {
		t.Fatal(err)
	}
	return accounts, tokens, mock
}

func TestRequireRejectsAdminTokenOnStaffRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	accounts, tokens, mock := newAuthTestAccounts(t)
	token, err := tokens.Issue(auth.AudienceAdmin, auth.Claims{
		AccountID: 99, SessionID: 200, Version: 1, ExpiresAt: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{Accounts: accounts, Audience: auth.AudienceStaff}
	r := gin.New()
	for _, path := range []string{"/api/v1/staff/users", "/api/v1/staff/users/batch", "/api/v1/staff/orders"} {
		r.GET(path, h.Require, func(c *gin.Context) { c.Status(http.StatusNoContent) })
	}
	for _, path := range []string{"/api/v1/staff/users", "/api/v1/staff/users/batch", "/api/v1/staff/orders"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("admin on %s: %d %s", path, rec.Code, rec.Body.String())
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRequireRejectsStaffTokenOnAdminRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	accounts, tokens, mock := newAuthTestAccounts(t)
	token, err := tokens.Issue(auth.AudienceStaff, auth.Claims{
		AccountID: 7, SessionID: 100, Version: 1, ExpiresAt: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{Accounts: accounts, Audience: auth.AudienceAdmin}
	r := gin.New()
	for _, path := range []string{"/api/v1/admin/users", "/api/v1/admin/users/batch", "/api/v1/admin/orders/export"} {
		r.GET(path, h.Require, func(c *gin.Context) { c.Status(http.StatusNoContent) })
	}
	for _, path := range []string{"/api/v1/admin/users", "/api/v1/admin/users/batch", "/api/v1/admin/orders/export"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("staff on %s: %d %s", path, rec.Code, rec.Body.String())
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
