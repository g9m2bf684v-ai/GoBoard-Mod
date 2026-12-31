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

func TestRequireAcceptsAdminTokenOnStaffAudienceRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	accounts, tokens, mock := newAuthTestAccounts(t)
	token, err := tokens.Issue(auth.AudienceAdmin, auth.Claims{
		AccountID: 99, SessionID: 200, Version: 1, ExpiresAt: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery(`(?s)SELECT user\.id, user\.email, user\.password_hash.*FROM session\s+JOIN user ON user\.id = session\.user_id\s+WHERE session\.id = \? AND session\.audience = \? AND session\.expires_at > \?`).
		WithArgs(int64(200), "admin", sqlmock.AnyArg()).
		WillReturnRows(sessionUserRow(t, true))

	h := &Handler{Accounts: accounts, Audiences: []auth.Audience{auth.AudienceStaff, auth.AudienceAdmin}}
	r := gin.New()
	r.GET("/staff-only", h.Require, func(c *gin.Context) { c.Status(http.StatusNoContent) })
	req := httptest.NewRequest(http.MethodGet, "/staff-only", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("admin on widened staff route: %d %s", rec.Code, rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRequireRejectsStaffTokenOnAdminOnlyRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	accounts, tokens, mock := newAuthTestAccounts(t)
	token, err := tokens.Issue(auth.AudienceStaff, auth.Claims{
		AccountID: 7, SessionID: 100, Version: 1, ExpiresAt: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{Accounts: accounts, Audiences: []auth.Audience{auth.AudienceAdmin}}
	r := gin.New()
	r.GET("/admin-only", h.Require, func(c *gin.Context) { c.Status(http.StatusNoContent) })
	req := httptest.NewRequest(http.MethodGet, "/admin-only", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("staff on admin route: %d %s", rec.Code, rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func sessionUserRow(t *testing.T, admin bool) *sqlmock.Rows {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	columns := make([]string, 40)
	for i := range columns {
		columns[i] = "c"
	}
	return sqlmock.NewRows(columns).AddRow(
		int64(99), "admin@example.com", "hash", int32(1), int32(1), admin, false,
		"uuid", "token", nil, int64(0), int64(0), int64(0), nil,
		nil, nil, nil, now, now, int64(0),
		int64(0), nil, "system", nil, nil,
		nil, "", true, true, nil, nil,
		int32(0), nil, nil, int64(0), int32(0),
		nil, nil, nil, now,
	)
}
