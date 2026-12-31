package deviceua

import "testing"

func headerOf(kv map[string]string) func(string) string {
	return func(name string) string {
		for k, v := range kv {
			if equalFold(k, name) {
				return v
			}
		}
		return ""
	}
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}

func TestMetaNextinNeverUnknown(t *testing.T) {
	p := ParseUserAgent("meta/nextin/1.4.2(242)")
	if p.Name != "NextIn" {
		t.Fatalf("设备名称应为 NextIn，got %q", p.Name)
	}
	if p.Platform != "ios" {
		t.Fatalf("平台应默认 ios，got %q", p.Platform)
	}
	if !p.Sticky {
		t.Fatal("meta/nextin 必须标记为 Sticky（不得覆盖旧值）")
	}
}

func TestNextinIOSFromDarwin(t *testing.T) {
	p := ParseUserAgent("Nextin/242 CFNetwork/1498.700.2 Darwin/24.6.0")
	if p.Platform != "ios" {
		t.Fatalf("平台应为 ios，got %q", p.Platform)
	}
	if p.Name != "NextIn - iOS 18" {
		t.Fatalf("设备名称应为 NextIn - iOS 18，got %q", p.Name)
	}
	if p.Sticky {
		t.Fatal("带 Darwin 的正式 App UA 不应标记 Sticky")
	}
}

func TestYouyiVPNWindowsIoT(t *testing.T) {
	ua := "youyivpn/1.45.10 (Windows; Windows 10 IoT Enterprise LTSC 2021)"
	p := ParseUserAgent(ua)
	if p.Platform != "windows" {
		t.Fatalf("平台应为 windows，got %q", p.Platform)
	}
	if p.Name != "YouyiVPN - Windows 10 IoT Enterprise" {
		t.Fatalf("设备名称 = %q，want YouyiVPN - Windows 10 IoT Enterprise", p.Name)
	}
}

func TestHeaderDeviceNameWins(t *testing.T) {
	p := Parse(headerOf(map[string]string{
		"X-Device-Name": "iPhone 15 Pro",
		"X-Device-Id":   "4fac6b42-1111-2222-3333-444455556666",
	}), "meta/nextin/1.4.2(242)")
	if p.Name != "iPhone 15 Pro" {
		t.Fatalf("必须优先使用 X-Device-Name，got %q", p.Name)
	}
	if !p.FromHeader {
		t.Fatal("应标记 FromHeader")
	}
}

func TestHeaderModelAndPlatform(t *testing.T) {
	p := Parse(headerOf(map[string]string{
		"X-Model":    "Pixel 8 Pro",
		"X-Platform": "android",
	}), "clash/1.18.0")
	if p.Name != "Pixel 8 Pro" {
		t.Fatalf("X-Model 应作为设备名，got %q", p.Name)
	}
	if p.Platform != "android" {
		t.Fatalf("X-Platform 应为 android，got %q", p.Platform)
	}
}

func TestQueryDeviceNameModelPlatform(t *testing.T) {
	p := Parse(headerOf(map[string]string{
		"device_name": "My MacBook",
		"platform":    "macos",
	}), "Mihomo/1.18.0")
	if p.Name != "My MacBook" {
		t.Fatalf("?device_name= 应作为设备名，got %q", p.Name)
	}
	if p.Platform != "macos" {
		t.Fatalf("?platform= 应为 macos，got %q", p.Platform)
	}
}

func TestCommonClients(t *testing.T) {
	cases := []struct {
		ua       string
		name     string
		platform string
	}{
		{"Shadowrocket/2.2.40 (iPhone; iOS 17.2; Scale/3.00)", "Shadowrocket - iOS 17.2 (iPhone)", "ios"},
		{"Quantumult X/1.5.0 (iPhone; iOS 17.0)", "Quantumult X - iOS 17.0 (iPhone)", "ios"},
		{"Stash/2.5.0 (iPhone; iOS 17.1)", "Stash - iOS 17.1 (iPhone)", "ios"},
		{"Surge/5.20.0 (iPhone; iOS 17.2)", "Surge - iOS 17.2 (iPhone)", "ios"},
		{"Loon/3.2.0 (iPhone; iOS 17.0)", "Loon - iOS 17.0 (iPhone)", "ios"},
		{"Clash/1.18.0", "Clash", "unknown"},
		{"Mihomo/1.18.0", "Mihomo", "unknown"},
		{"FlClash/0.8.0 (Windows; Windows 11)", "FlClash - Windows 11", "windows"},
		{"v2rayN/6.31 (Windows NT 10.0; Win64; x64)", "v2rayN - Windows 10/11", "windows"},
		{"v2rayNG/1.8.5 (Android 13; Pixel 7)", "v2rayNG - Android 13 (Pixel 7)", "android"},
		{"Hiddify/2.0.0 (Windows NT 10.0; x64)", "Hiddify - Windows 10/11", "windows"},
		{"Karing/1.0.0 (iPhone; iOS 18.0)", "Karing - iOS 18.0 (iPhone)", "ios"},
		{"Sing-box/1.8.0 (Windows; Windows 10)", "Sing-box - Windows 10", "windows"},
		{"ClashX/1.117.0 (macOS 14.1; MacBookAir10,1)", "ClashX - macOS 14.1 (MacBookAir10,1)", "macos"},
	}
	for _, c := range cases {
		p := ParseUserAgent(c.ua)
		if p.Name != c.name {
			t.Errorf("%s: name = %q, want %q", c.ua, p.Name, c.name)
		}
		if p.Platform != c.platform {
			t.Errorf("%s: platform = %q, want %q", c.ua, p.Platform, c.platform)
		}
	}
}
