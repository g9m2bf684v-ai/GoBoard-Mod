package deviceua

import (
	"net/textproto"
	"net/url"
	"strings"
)

// deviceNameHeaders 设备名请求头，按优先级排列（只用于展示，不参与 device_id）。
var deviceNameHeaders = []string{
	"X-Device-Name",
	"Device-Name",
	"device_name",
	"X-Model-Name",
	"X-Device-Model",
	"X-Model",
	"X-Client-Name",
	"Installation-Name",
	"X-Installation-Name",
	"X-Hardware",
}

// platformHeaders 平台请求头，按优先级排列。
var platformHeaders = []string{
	"X-Device-Platform",
	"X-Platform",
	"X-OS",
	"Device-Platform",
}

// firstHeader 按顺序取第一个非空请求头 / 查询参数。
func firstHeader(header func(string) string, names []string) string {
	if header == nil {
		return ""
	}
	for _, name := range names {
		if v := cleanHeader(header, name); v != "" {
			return v
		}
	}
	return ""
}

// cleanHeader 读取并规范化一个请求头 / 查询参数（URL 解码、去空白、限长）。
func cleanHeader(header func(string) string, name string) string {
	raw := strings.TrimSpace(header(name))
	if raw == "" {
		return ""
	}
	if decoded, err := url.PathUnescape(raw); err == nil {
		raw = decoded
	}
	return strings.TrimSpace(clamp(raw, 128))
}

// clamp 按字符数截断。
func clamp(s string, n int) string {
	if n <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// HeaderCandidates 请求头别名（供兼容层使用）。
func HeaderCandidates(name string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, 4)
	add := func(v string) {
		if v == "" {
			return
		}
		if _, ok := seen[v]; ok {
			return
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	add(name)
	add(strings.ToLower(name))
	add(strings.ToUpper(name))
	add(textproto.CanonicalMIMEHeaderKey(name))
	return out
}
