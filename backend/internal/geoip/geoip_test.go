package geoip

import "testing"

func TestFormatRegion(t *testing.T) {
	if got := Format("中国|0|广东省|深圳市|电信|CN"); got != "中国 广东省 深圳市 电信" {
		t.Fatalf("Format = %q", got)
	}
	if got := ShortFormat("中国|0|广东省|深圳市|电信|CN"); got != "中国 广东 深圳" {
		t.Fatalf("ShortFormat = %q", got)
	}
	if got := parseRegion("美国|0|加利福尼亚州|洛杉矶|Cloudflare|US").shortString(); got != "美国 加利福尼亚 洛杉矶" {
		t.Fatalf("short = %q", got)
	}
}

func TestEmbeddedLookup(t *testing.T) {
	l, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if got := l.LocateDisplay("127.0.0.1"); got != "内网 IP" {
		t.Fatalf("loopback = %q", got)
	}
	if got := l.LocateShort("8.8.8.8"); got == "" {
		t.Fatal("public IP has no region")
	}
}

func TestDisplayLocation(t *testing.T) {
	if got := DisplayLocation("中国 广东 深圳"); got != "中国 · 广东 · 深圳" {
		t.Fatalf("DisplayLocation = %q", got)
	}
	if got := DisplayLocation(""); got != "未知" {
		t.Fatalf("empty = %q", got)
	}
}
