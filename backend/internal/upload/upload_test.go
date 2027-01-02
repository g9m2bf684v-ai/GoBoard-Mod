package upload

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func PNGBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func JPEGBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{G: 255, A: 255})
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, nil); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func decodeBase64(t *testing.T, value string) []byte {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// 1×1 的合法 WebP 和 ICO 样本。
const webpSample = "UklGRjwAAABXRUJQVlA4IDAAAADQAQCdASoBAAEAAUAmJaACdLoB+AADsAD+8ut//NgVzXPv9//S4P0uD9Lg/9KQAAA="
const icoSample = "AAABAAEAEBAAAAAAIABeAAAAFgAAAIlQTkcNChoKAAAADUlIRFIAAAAQAAAAEAgGAAAAH/P/YQAAACVJREFUeJxj/M/A8J+BAsBEieZRAyCAiYFCwDRqAMOoAQyUGwAAWG0CHi7JjB8AAAAASUVORK5CYII="

func TestSaveLogoFormats(t *testing.T) {
	for _, test := range []struct {
		name string
		file string
		data []byte
		want string
	}{
		{"png", "logo.png", PNGBytes(t), ".png"},
		{"jpg", "logo.JPG", JPEGBytes(t), ".jpg"},
		{"jpeg", "logo.jpeg", JPEGBytes(t), ".jpg"},
		{"webp", "logo.webp", decodeBase64(t, webpSample), ".webp"},
		{"ico", "logo.ico", decodeBase64(t, icoSample), ".ico"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			store, err := New(dir)
			if err != nil {
				t.Fatal(err)
			}
			url, err := store.SaveLogo(test.file, bytes.NewReader(test.data))
			if err != nil {
				t.Fatal(err)
			}
			if !IsLogoURL(url) || !strings.HasSuffix(url, test.want) {
				t.Fatalf("url = %q", url)
			}
			name, ok := LogoName(url)
			if !ok {
				t.Fatal("LogoName rejected saved URL")
			}
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(data, test.data) {
				t.Fatal("saved bytes differ")
			}
		})
	}
}

func TestSaveLogoCreatesMissingDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data", "uploads")
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("directory should not exist yet: %v", err)
	}
	store, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	url, err := store.SaveLogo("logo.png", bytes.NewReader(PNGBytes(t)))
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !info.IsDir() || info.Mode().Perm()&0o700 != 0o700 {
		t.Fatalf("upload dir mode = %v", info.Mode())
	}
	name, _ := LogoName(url)
	if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
}

func TestSaveLogoRejectsInvalidAndLarge(t *testing.T) {
	store, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	pngData := PNGBytes(t)
	cases := []struct {
		name string
		file string
		data []byte
		want error
	}{
		{"text", "logo.png", []byte("not an image"), ErrLogoInvalid},
		{"svg", "logo.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`), ErrLogoInvalid},
		{"mismatch", "logo.png", JPEGBytes(t), ErrLogoInvalid},
		{"empty", "logo.png", nil, ErrLogoInvalid},
		{"too large", "logo.png", append(append([]byte{}, pngData...), make([]byte, MaxLogoBytes)...), ErrLogoTooLarge},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			_, err := store.SaveLogo(test.file, bytes.NewReader(test.data))
			if !errors.Is(err, test.want) {
				t.Fatalf("err = %v, want %v", err, test.want)
			}
		})
	}
}

func TestSaveLogoUsesFreshRandomName(t *testing.T) {
	store, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	data := PNGBytes(t)
	first, err := store.SaveLogo("logo.png", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.SaveLogo("logo.png", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatalf("same content got the same filename: %q", first)
	}
	for _, url := range []string{first, second} {
		if !IsLogoURL(url) {
			t.Fatalf("invalid logo URL: %q", url)
		}
	}
}

func TestSaveLogoUsesSafeName(t *testing.T) {
	dir := t.TempDir()
	store, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	url, err := store.SaveLogo("../../evil.png", bytes.NewReader(PNGBytes(t)))
	if err != nil {
		t.Fatal(err)
	}
	name, ok := LogoName(url)
	if !ok || strings.ContainsAny(name, `/\\`) {
		t.Fatalf("unsafe saved name %q", name)
	}
	if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "..", "..", "evil.png")); err == nil {
		t.Fatal("file escaped upload directory")
	}
}

func TestServeLogoHeadersAndTraversal(t *testing.T) {
	store, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	url, err := store.SaveLogo("logo.png", bytes.NewReader(PNGBytes(t)))
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, url, nil)
	response := httptest.NewRecorder()
	store.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d", response.Code)
	}
	if response.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("content type = %q", response.Header().Get("Content-Type"))
	}
	if response.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing nosniff")
	}
	if !strings.Contains(response.Header().Get("Cache-Control"), "immutable") {
		t.Fatal("missing immutable cache header")
	}
	if response.Body.Len() == 0 {
		t.Fatal("empty response")
	}

	for _, path := range []string{"/uploads/", "/uploads/not-a-logo.png", "/uploads/../" + strings.TrimPrefix(url, "/uploads/")} {
		response := httptest.NewRecorder()
		store.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusNotFound {
			t.Errorf("%s status = %d", path, response.Code)
		}
	}
}

func TestRemoveLogoURLOnlyRemovesOwnFile(t *testing.T) {
	dir := t.TempDir()
	store, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	url, err := store.SaveLogo("logo.png", bytes.NewReader(PNGBytes(t)))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.RemoveLogoURL("https://example.com/logo.png"); err != nil {
		t.Fatal(err)
	}
	if err := store.RemoveLogoURL(url); err != nil {
		t.Fatal(err)
	}
	name, _ := LogoName(url)
	if _, err := os.Stat(filepath.Join(dir, name)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("file still exists: %v", err)
	}
}
