package device

import "testing"

func TestResolveExplicitIDAndMacOS(t *testing.T) {
	ua := "ClashX/1.117.0 (macOS 14.1; MacBookAir10,1)"
	got := Resolve("203.0.113.5", ua, "12345678-abcd", "MacBook-Kai", "")
	if !got.Explicit || got.ID != "12345678-abcd" || got.Platform != "macos" {
		t.Fatalf("identity = %+v", got)
	}
	if got.Name == "" {
		t.Fatal("empty name")
	}
}

func TestResolveFallbackAndBrowser(t *testing.T) {
	a := Resolve("203.0.113.5", "ClashX/1.117.0 (macOS 14.1)", "", "MacBook", "")
	b := Resolve("203.0.113.5", "ClashX/1.117.0 (macOS 14.1)", "", "MacBook", "")
	if a.Explicit || len(a.ID) != 32 || a.ID != b.ID {
		t.Fatalf("fallback = %+v", a)
	}
	if !IsBrowserUA("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 Chrome/120.0 Safari/537.36") {
		t.Fatal("browser not detected")
	}
}
