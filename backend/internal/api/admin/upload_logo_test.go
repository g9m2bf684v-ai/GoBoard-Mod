package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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
	uploadDir := filepath.Join(t.TempDir(), "data", "uploads")
	if _, err := os.Stat(uploadDir); !os.IsNotExist(err) {
		t.Fatalf("upload directory should not exist: %v", err)
	}
	uploads, err := upload.New(uploadDir)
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
	name, ok := upload.LogoName(logo)
	if !ok {
		t.Fatalf("logo = %q", logo)
	}
	if info, err := os.Stat(filepath.Join(uploadDir, name)); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("saved file: info=%v err=%v", info, err)
	}
	serve := httptest.NewRecorder()
	uploads.ServeHTTP(serve, httptest.NewRequest(http.MethodGet, logo, nil))
	if serve.Code != http.StatusOK || serve.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("static serve: status=%d type=%q", serve.Code, serve.Header().Get("Content-Type"))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestUploadLogoRejectsInvalidAndLargeFiles(t *testing.T) {
	gin.SetMode(gin.TestMode)
	uploads, err := upload.New(filepath.Join(t.TempDir(), "uploads"))
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{Uploads: uploads}
	for _, test := range []struct {
		name     string
		filename string
		data     []byte
		language string
		want     string
	}{
		{"invalid image", "logo.png", []byte("not an image"), "zh-CN", "仅支持 PNG、JPG、JPEG、WebP、ICO 图片"},
		{"unsupported extension", "logo.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`), "en-US", "Only PNG, JPG, JPEG, WebP and ICO images are supported"},
		{"too large", "logo.png", make([]byte, upload.MaxLogoBytes+1), "vi-VN", "Logo không được vượt quá 2 MB"},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := logoUploadRequest(t, test.filename, test.data, test.language)
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = req
			h.uploadLogo(c)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), test.want) {
				t.Fatalf("body = %s, want %q", rec.Body.String(), test.want)
			}
		})
	}
}

func TestUploadLogoDownloadTargetDoesNotUpdateSiteSetting(t *testing.T) {
	gin.SetMode(gin.TestMode)
	uploads, err := upload.New(filepath.Join(t.TempDir(), "uploads"))
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{Uploads: uploads}
	req := logoUploadRequest(t, "logo.png", pngTestBytes(t), "")
	req.URL.RawQuery = "target=download"
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = req
	h.uploadLogo(c)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Data struct {
			URL  string `json:"url"`
			Site any    `json:"site"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if !upload.IsLogoURL(body.Data.URL) {
		t.Fatalf("url = %q", body.Data.URL)
	}
	if body.Data.Site != nil {
		t.Fatalf("site setting should be omitted: %s", rec.Body.String())
	}
}

func TestUploadLogoReportsStorageFailureSafely(t *testing.T) {
	gin.SetMode(gin.TestMode)
	uploadDir := filepath.Join(t.TempDir(), "uploads")
	if err := os.WriteFile(uploadDir, []byte("occupied"), 0o600); err != nil {
		t.Fatal(err)
	}
	uploads, err := upload.New(uploadDir)
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	original := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(original) })

	h := &Handler{Uploads: uploads}
	req := logoUploadRequest(t, "logo.png", pngTestBytes(t), "en-US")
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = req
	h.uploadLogo(c)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Could not save the uploaded file") {
		t.Fatalf("body = %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), uploadDir) {
		t.Fatal("response leaked the upload directory")
	}
	if !strings.Contains(logs.String(), uploadDir) || !strings.Contains(logs.String(), "保存上传 Logo 失败") {
		t.Fatalf("log = %s", logs.String())
	}
}

func pngTestBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func logoUploadRequest(t *testing.T, filename string, data []byte, language string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	file, err := form.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/upload/logo", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	if language != "" {
		req.Header.Set("Accept-Language", language)
	}
	return req
}
