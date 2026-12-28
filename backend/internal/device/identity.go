// Package device 管理用户设备名额。它只保存非浏览器设备；浏览器登录 Web 面板
// 不会占用配额，避免用户被挡在自己的设备管理页之外。
package device

import (
	"crypto/md5"
	"encoding/hex"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"goboard/internal/deviceua"
)

// Identity 是一次请求解析出的设备身份。浏览器仅用 UA 判定，不参与配额计算。
type Identity struct {
	ID       string
	Name     string
	Platform string
	// Explicit 表示 ID 来自 App/客户端显式上报，否则是稳定回退的 MD5。
	Explicit bool
	Browser  bool
}

var (
	browserRe = regexp.MustCompile(`(?i)(mozilla/|chrome/|safari/|firefox/|edg/|opr/|opera/|msie|trident/)`)
	// 这里沿用 youyiboard 的哈希原料顺序：只使用设备名请求头，不把展示模型混入
	// 设备 ID，否则同一台设备升级后会被误判成新设备。
	deviceNameHashHeaders = []string{"X-Device-Name", "Device-Name", "device_name"}
	identityHeaders       = []string{
		"X-Installation-ID", "Installation-UUID", "X-Device-Id", "UUID", "X-Installation-UUID",
		"X-HWID", "Device-Id", "X-Device-UUID", "Device-UUID", "X-Installation-Id", "Installation-Id", "X-UUID",
	}
	identityQueryNames = []string{"uuid", "device_id", "deviceid", "device-id", "hwid", "installation_uuid", "installation_id", "device_uuid", "x-device-id"}
)

func IsBrowserUA(ua string) bool { return browserRe.MatchString(strings.TrimSpace(ua)) }

// FromRequest 读取请求头/查询参数并解析当前设备。读取查询参数是为了兼容部分
// 客户端把设备 ID 放在订阅地址里的旧行为。
func FromRequest(c *gin.Context) Identity {
	if c == nil || c.Request == nil {
		return Identity{}
	}
	header := func(name string) string {
		for _, cand := range []string{name, strings.ToLower(name), strings.ToUpper(name)} {
			if v := strings.TrimSpace(c.GetHeader(cand)); v != "" {
				return v
			}
		}
		return ""
	}
	query := func(name string) string {
		for key, vals := range c.Request.URL.Query() {
			if strings.EqualFold(key, name) && len(vals) > 0 {
				return strings.TrimSpace(vals[0])
			}
		}
		return ""
	}
	return resolve(header, query, c.Request.UserAgent(), c.ClientIP())
}

// Resolve 供登录/订阅路径在没有完整 *gin.Context 时使用，兼容已有的展示字段。
func Resolve(ip, ua, headerID, headerName, headerPlatform string) Identity {
	header := func(name string) string {
		switch name {
		case "X-Device-Id", "Device-Id", "X-Device-ID":
			return headerID
		case "X-Device-Name", "Device-Name", "device_name":
			return headerName
		case "X-Device-Platform", "X-Platform":
			return headerPlatform
		}
		return ""
	}
	return resolve(header, func(string) string { return "" }, ua, ip)
}

func resolve(header, query func(string) string, ua, ip string) Identity {
	ua = strings.TrimSpace(ua)
	profile := deviceua.Parse(header, ua)
	id := explicitID(header, query)
	name := ""
	if id != "" {
		name = first(header, "X-Device-Name", "Device-Name", "device_name", "X-Model-Name", "X-Device-Model", "X-Model", "X-Client-Name")
	} else {
		name = first(header, deviceNameHashHeaders...)
	}
	out := Identity{
		ID: id, Name: profile.Name, Platform: profile.Platform,
		Explicit: id != "", Browser: browserRe.MatchString(ua),
	}
	if out.Name == "" {
		out.Name = truncate(firstNonEmpty(name, profile.Name, "未知设备"), 100)
	}
	if out.Platform == "" {
		out.Platform = truncate(firstNonEmpty(profile.Platform, "unknown"), 32)
	}
	if out.ID == "" {
		sum := md5.Sum([]byte(firstNonEmpty(name, "unknown") + "|" + ua + "|" + ip))
		out.ID = hex.EncodeToString(sum[:])
	}
	return out
}

func explicitID(header, query func(string) string) string {
	for _, name := range identityHeaders {
		if v := validID(header(name)); v != "" {
			return v
		}
	}
	for _, name := range identityQueryNames {
		if v := validID(query(name)); v != "" {
			return v
		}
	}
	return ""
}

func validID(raw string) string {
	raw = strings.TrimSpace(raw)
	if decoded, err := url.PathUnescape(raw); err == nil {
		raw = strings.TrimSpace(decoded)
	}
	n := utf8.RuneCountInString(raw)
	if n < 8 || n > 64 {
		return ""
	}
	for _, r := range raw {
		if r < 0x20 || r > 0x7e {
			return ""
		}
	}
	return raw
}

func first(header func(string) string, names ...string) string {
	for _, name := range names {
		if v := strings.TrimSpace(header(name)); v != "" {
			if decoded, err := url.PathUnescape(v); err == nil {
				v = strings.TrimSpace(decoded)
			}
			return v
		}
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
