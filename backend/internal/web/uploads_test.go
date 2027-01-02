package web

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"goboard/internal/upload"
)

func TestUploadsForwardedToStaticHandler(t *testing.T) {
	uploadDir := filepath.Join(t.TempDir(), "uploads")
	uploads, err := upload.New(uploadDir)
	if err != nil {
		t.Fatal(err)
	}
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	url, err := uploads.SaveLogo("logo.png", bytes.NewReader(pngData.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	page := &Pages{settings: webSettingsForTest(t, "{}"), api: uploads}
	rec := httptest.NewRecorder()
	page.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if rec.Header().Get("Content-Type") != "image/png" || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("headers = %v", rec.Header())
	}
	if rec.Body.Len() != pngData.Len() {
		t.Fatalf("body length = %d, want %d", rec.Body.Len(), pngData.Len())
	}
}
