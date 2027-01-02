package admin

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"mime/multipart"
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
	"goboard/internal/upload"
)

func TestUploadLogoRejectsMissingAndNonAdminTokens(t *testing.T) {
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
	tokens := auth.NewTokens([]byte("upload-test-secret"))
	accounts, err := service.NewAccounts(st, service.AccountDeps{Tokens: tokens, Jobs: service.NewJobs(st)})
	if err != nil {
		t.Fatal(err)
	}
	uploads, err := upload.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{Accounts: accounts, Settings: settings, Uploads: uploads}
	r := gin.New()
	h.Register(r.Group("/api/v1/admin"))

	userToken, err := tokens.Issue(auth.AudienceUser, auth.Claims{
		AccountID: 7, SessionID: 8, Version: 1, ExpiresAt: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name  string
		token string
	}{
		{"missing", ""},
		{"user token", userToken},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/upload/logo", nil)
			if test.token != "" {
				req.Header.Set("Authorization", "Bearer "+test.token)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
			}
		})
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestUploadLogoStoresFileAndUpdatesSetting(t *testing.T) {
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
	uploads, err := upload.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{Settings: settings, Uploads: uploads}

	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, img); err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	file, err := form.CreateFormFile("file", "site.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(pngData.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/upload/logo", &body)
	c.Request.Header.Set("Content-Type", form.FormDataContentType())
	c.Set("user", &storedb.User{ID: 1})
	c.Set("session", int64(42))
	c.Set("audience", string(auth.AudienceAdmin))

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT name, value, updated_at FROM setting FOR UPDATE`).
		WillReturnRows(sqlmock.NewRows([]string{"name", "value", "updated_at"}))
	mock.ExpectExec(`INSERT INTO setting`).WithArgs("site", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT id FROM session WHERE id = \? AND user_id = \? FOR SHARE`).
		WithArgs(int64(42), int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(42)))
	mock.ExpectCommit()

	h.uploadLogo(c)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	logo := settings.Get().Site.LogoURL
	if _, ok := upload.LogoName(logo); !ok {
		t.Fatalf("logo = %q", logo)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
