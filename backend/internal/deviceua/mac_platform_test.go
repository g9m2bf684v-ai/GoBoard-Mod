package deviceua

import "testing"

// MacBook phải được nhận là macos, không bị nhầm thành iPad/iOS.
func TestMacBookDetectedAsMacOS(t *testing.T) {
	cases := []struct {
		ua   string
		want string
	}{
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36", "macos"},
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:121.0) Gecko/20100101 Firefox/121.0", "macos"},
		{"ClashX/1.117.0 (macOS 14.1; MacBookAir10,1)", "macos"},
		{"MyApp/1.2.3 Darwin/24.6.0", "macos"},
		// CA thật: Mac chạy app iPad (Designed for iPad) gửi cứng iPad8,6; iPadOS -> vẫn là ios.
		{"youyiapp/1.4.2(242) (iPad8,6; iPadOS 18.3)", "ios"},
		// iPhone/iPad thật.
		{"NextIn/2.0 (iOS; iPhone15,2)", "ios"},
		// NextIn/CFNetwork trên iOS: có CFNetwork + Darwin -> vẫn ios.
		{"Nextin/242 CFNetwork/3826.400.120 Darwin/24.6.0", "ios"},
	}
	for _, c := range cases {
		p := ParseUserAgent(c.ua)
		if p.Platform != c.want {
			t.Fatalf("UA %q -> platform %q, want %q", c.ua, p.Platform, c.want)
		}
	}
}
