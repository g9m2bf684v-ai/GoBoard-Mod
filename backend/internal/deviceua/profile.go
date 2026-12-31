package deviceua

import (
	"regexp"
	"strconv"
	"strings"
)

// =============================================================================
//  设备展示信息解析（设备名称 / 平台）—— 对齐 v3board.subweb 2.12.2026
// =============================================================================
//
// 本文件只负责“给人看”的 device_name / platform，**绝不参与 device_id 计算**。
// 这一点极其重要：老库里的 device_id 是 md5(设备名|UA|IP)，如果展示名参与哈希，
// 升级后所有老设备都会变成“新设备”，占满名额、把客户挡在门外。
//
// 识别顺序（与产品要求一致）：
//
//	1) App 上报的请求头 / 查询参数
//	     X-Device-Name、Device-Name、X-Model、X-Device-Model、X-Client-Name、
//	     X-Platform、X-Device-Platform、X-OS、?device_name=、?model=、?platform=
//	2) 智能解析 User-Agent（下一节）
//	3) 同一 UUID 的旧记录（由 metadata.go 的 sticky 逻辑负责，本文件只提供解析结果）
//
// UA 解析覆盖：
//
//	meta/nextin/1.4.2(242)                         -> NextIn（代理内核，标记 Sticky）
//	Nextin/242 CFNetwork/... Darwin/24.6.0          -> NextIn - iOS 18 / macos
//	youyivpn/1.45.10 (Windows; Windows 10 IoT ...)  -> YouyiVPN - Windows 10 IoT Enterprise
//	Shadowrocket / Quantumult X / Stash / Surge / Loon / Clash / Mihomo /
//	FlClash / v2rayN / v2rayNG / Hiddify / Sing-box … -> “客户端 - 系统 (机型)”

// Profile 一次请求能解析出的设备展示信息。
type Profile struct {
	// Name 展示名，例如 "YouyiVPN - Windows 10 IoT Enterprise"。
	// 解析不出任何信息时为空串（由调用方决定兜底文案）。
	Name string
	// Platform ios / macos / windows / android / linux / unknown（空串 = 未识别）。
	Platform string
	// Client 客户端规范名（NextIn / YouyiVPN / Shadowrocket…）。
	Client string
	// OS 系统展示名（iOS 18 / Windows 10 IoT Enterprise / Android 14…）。
	OS string
	// Model 机型（samsung SM-X820 / MacBookAir10,1 / iPhone15,2…）。
	Model string
	// Sticky 表示 UA 来自代理内核（mihomo / meta/nextin），本身不含真实机型。
	// 写库时必须优先保留 DB 中同一 UUID 已有的有效名称 / 平台。
	Sticky bool
	// FromHeader 展示名直接来自 App 上报的请求头 / 查询参数，必须原样保留。
	FromHeader bool
}

// clientRule 已知客户端：token 用于在 UA 里定位，name 是展示名，platform 是缺省平台
// （只在 UA 没有任何系统信息时使用）。
type clientRule struct {
	token    string
	name     string
	platform string
}

// clientRules 顺序非常重要：更长的 token 必须排在更短的前面
// （clash-verge 在 clash 前、v2rayn 在 v2ray 前、quantumult x 在 quantumult 前）。
var clientRules = []clientRule{
	{"quantumult x", "Quantumult X", "ios"},
	{"quantumult%20x", "Quantumult X", "ios"},
	{"quantumultx", "Quantumult X", "ios"},
	{"quantumult", "Quantumult", "ios"},
	{"shadowrocket", "Shadowrocket", "ios"},
	{"streisand", "Streisand", "ios"},
	{"loon", "Loon", "ios"},
	{"surge", "Surge", ""},
	{"stash", "Stash", ""},
	{"clash-verge", "Clash Verge", ""},
	{"clashforwindows", "Clash for Windows", "windows"},
	{"clash x", "ClashX", "macos"},
	{"clashx", "ClashX", "macos"},
	{"clash.meta", "Mihomo", ""},
	{"clash", "Clash", ""},
	{"mihomo", "Mihomo", ""},
	{"flclash", "FlClash", ""},
	{"hiddify", "Hiddify", ""},
	{"karing", "Karing", ""},
	{"sing-box", "Sing-box", ""},
	{"singbox", "Sing-box", ""},
	{"v2rayn", "v2rayN", "windows"},
	{"v2rayng", "v2rayNG", "android"},
	{"v2ray", "v2ray", ""},
	{"nekobox", "NekoBox", ""},
	{"nekoray", "NekoRay", ""},
	{"kitsunebi", "Kitsunebi", ""},
	{"pharos", "Pharos", ""},
	{"verge", "Verge", ""},
	{"nextin", "NextIn", ""},
	{"youyivpn", "YouyiVPN", ""},
	{"youyi", "YouyiVPN", ""},
}

var (
	profileParenRe   = regexp.MustCompile(`\(([^)]*)\)`)
	profileIOSVerRe  = regexp.MustCompile(`(?i)\b(?:iphone\s*os|ipad\s*os|ipados|ios)\s*([0-9]+(?:\.[0-9]+)*)`)
	profileAndRe     = regexp.MustCompile(`(?i)\bandroid\s*([0-9]+(?:\.[0-9]+)*)?`)
	profileWinNTRe   = regexp.MustCompile(`(?i)\bwindows\s+nt\s+([0-9.]+)`)
	profileMacOSXRe  = regexp.MustCompile(`(?i)\bmac\s*os\s*x\s*([0-9_]+)`)
	profileMacOSRe   = regexp.MustCompile(`(?i)\bmacos\s*([0-9.]+)`)
	profileDarwinRe  = regexp.MustCompile(`(?i)\bdarwin/([0-9]+)\.([0-9]+)`)
	profileVersionRe = regexp.MustCompile(`[0-9]+(?:\.[0-9]+)*`)
)

// ParseProfile 解析请求头 / 查询参数 + UA，得到最终展示信息。
//
// header 通常是 RequestHeaderFromGin(c)（同时覆盖请求头与查询参数）。
func Parse(header func(string) string, ua string) Profile {
	profile := ParseUserAgent(ua)

	// ---- 优先级 1a：平台请求头 / 查询参数（X-Platform / X-OS / ?platform=） ----
	platformNames := append(append([]string{}, platformHeaders...), "platform", "os", "device_platform", "devicePlatform")
	if plat := normalizedPlatform(firstHeader(header, platformNames)); plat != "" && plat != "unknown" {
		profile.Platform = plat
		if profile.OS == "" {
			profile.OS = defaultOSLabel(plat)
		}
	}

	// ---- 优先级 1b：设备名请求头 / 查询参数（X-Device-Name / X-Model / ?model=） ----
	nameNames := append(append([]string{}, deviceNameHeaders...), "device_name", "deviceName", "name", "model", "client_name", "clientName")
	if name := strings.TrimSpace(firstHeader(header, nameNames)); name != "" {
		profile.Name = clamp(name, 100)
		profile.FromHeader = true
		profile.Sticky = false
	}

	// ---- 兜底：永远不把“未知”写进设备名称 ----
	if profile.Name == "" {
		profile.Name = "App"
	}
	if profile.Platform == "" {
		profile.Platform = "unknown"
	}
	return profile
}

// ParseUserAgentProfile 只解析 UA（不读请求头），供迁移 / 测试复用。
//
// 解析不出任何信息时返回零值（Name / Platform 为空串），由调用方决定兜底。
func ParseUserAgent(ua string) Profile {
	ua = strings.TrimSpace(ua)
	if ua == "" {
		return Profile{}
	}
	lower := strings.ToLower(ua)

	profile := Profile{}
	profile.Sticky = isProxyCoreUA(lower)

	// ---- 客户端名：已知客户端优先，其次 "App/1.2.3" 形式 ----
	for _, rule := range clientRules {
		if uaHasToken(lower, rule.token) {
			profile.Client = rule.name
			profile.Platform = rule.platform
			break
		}
	}
	if profile.Client == "" {
		if app, _ := genericAppToken(ua); app != "" {
			profile.Client = app
		}
	}
	// meta/nextin 的首 token 是 "meta"，真正客户端是 nextin。
	if profile.Client == "" && strings.Contains(lower, "nextin") {
		profile.Client = "NextIn"
	}

	// ---- 系统 & 机型：优先解析第一个“像设备描述”的括号块 ----
	inner := firstHardwareInner(ua)
	if inner != "" {
		profile.Platform, profile.OS, profile.Model = parseHardwareInner(inner, lower)
	}
	// 括号块没有系统信息时，再从整串 UA 推断（Darwin / CFNetwork / Android…）。
	if profile.OS == "" {
		plat, osName, model := inferFromWholeUA(lower)
		if profile.Platform == "" || profile.Platform == "unknown" {
			profile.Platform = plat
		}
		profile.OS = osName
		if profile.Model == "" {
			profile.Model = model
		}
	}

	// 系统都没有时，用客户端的缺省平台（Shadowrocket→ios、v2rayN→windows…）。
	if profile.Platform == "" || profile.Platform == "unknown" {
		for _, rule := range clientRules {
			if profile.Client == rule.name && rule.platform != "" {
				profile.Platform = rule.platform
				break
			}
		}
	}

	// NextIn 的代理内核 UA（meta/nextin）没有任何系统信息：默认按 iOS 展示，
	// 但不覆盖同一 UUID 已记录的平台（由 sticky 逻辑保证）。
	if profile.Sticky && profile.Client == "NextIn" && (profile.Platform == "" || profile.Platform == "unknown") {
		profile.Platform = "ios"
	}

	if profile.Platform == "" {
		profile.Platform = "unknown"
	}
	profile.Name = buildProfileName(profile)
	if profile.Name == "App" && profile.Platform == "unknown" && profile.Client == "" && profile.OS == "" && profile.Model == "" {
		// 完全无法识别：返回零值，让调用方走“保留旧值 / App”的兜底。
		return Profile{Sticky: profile.Sticky}
	}
	return profile
}

// isProxyCoreUA 判断 UA 是否来自代理内核（mihomo / Clash.Meta / meta/nextin）。
// 这类请求的 UA 只说明“哪个内核”，不说明“哪台机器”，不能覆盖已有展示信息。
func isProxyCoreUA(lower string) bool {
	switch {
	case strings.Contains(lower, "meta/nextin"),
		strings.Contains(lower, "mihomo/"),
		strings.Contains(lower, "clash.meta"),
		strings.HasPrefix(strings.TrimSpace(lower), "meta/"),
		strings.HasPrefix(strings.TrimSpace(lower), "sing-box/"),
		strings.HasPrefix(strings.TrimSpace(lower), "clash/"):
		return true
	}
	return false
}

// uaHasToken 判断 token 是否作为独立单词出现在 UA 中（避免 clash 命中 clashx）。
func uaHasToken(lower, token string) bool {
	if token == "" {
		return false
	}
	if strings.ContainsAny(token, " .-_/") {
		return strings.Contains(lower, token)
	}
	from := 0
	for {
		idx := strings.Index(lower[from:], token)
		if idx < 0 {
			return false
		}
		start := from + idx
		end := start + len(token)
		if tokenBoundary(lower, start, len(token)) {
			return true
		}
		from = end
	}
}

// genericAppToken 解析 "App/1.2.3" 形式的首个非 HTTP 框架 token。
func genericAppToken(ua string) (name, version string) {
	for _, m := range uaAppTokenRe.FindAllStringSubmatch(ua, -1) {
		token := strings.ToLower(m[1])
		if frameworkToken(token) {
			continue
		}
		return canonicalClientName(m[1]), m[2]
	}
	return "", ""
}

var uaAppTokenRe = regexp.MustCompile(`([A-Za-z][A-Za-z0-9._-]{1,40})/(v?[0-9][0-9A-Za-z.+_-]*)`)

// frameworkToken 判断 token 是否只是 HTTP 框架 / 浏览器标识。
func frameworkToken(token string) bool {
	token = strings.ToLower(strings.TrimSpace(token))
	if token == "" {
		return true
	}
	for _, known := range frameworkTokens {
		if token == known || strings.HasPrefix(token, known) {
			return true
		}
	}
	return false
}

// frameworkTokens HTTP 框架 / 浏览器 token（永远不代表一台物理设备）。
var frameworkTokens = []string{
	"dart", "okhttp", "okhttp3", "cfnetwork", "darwin", "nsurlsession",
	"python-requests", "python-urllib", "python", "aiohttp", "httpx",
	"axios", "node-fetch", "undici", "curl", "wget", "go-http-client",
	"java", "apache-httpclient", "httpclient", "httpurlconnection",
	"libwww-perl", "postmanruntime", "insomnia", "unityplayer",
	"grpc", "grpc-java", "grpc-node", "reqwest", "scrapy", "dio",
	"flutter", "amplitude", "adjust", "ktor", "retrofit", "volley",
	"guzzlehttp", "symfony", "laravel", "httpie", "powershell", "ruby",
	"php", "golang", "python3", "electron", "user-agent",
	"mozilla", "applewebkit", "safari", "chrome", "chromium", "gecko",
	"edg", "edgios", "firefox", "opr", "opera", "brave",
}

// canonicalClientName 把 UA 里的原始大小写（clashx / v2rayn）规范成展示名。
func canonicalClientName(raw string) string {
	lower := strings.ToLower(strings.TrimSpace(raw))
	for _, rule := range clientRules {
		if lower == rule.token {
			return rule.name
		}
	}
	if raw == "" {
		return ""
	}
	return strings.ToUpper(raw[:1]) + raw[1:]
}

// firstHardwareInner 返回第一个“像设备描述”的括号内容。
func firstHardwareInner(ua string) string {
	for _, m := range profileParenRe.FindAllStringSubmatch(ua, -1) {
		if len(m) < 2 {
			continue
		}
		inner := strings.TrimSpace(m[1])
		if looksLikeDeviceBlock(inner) {
			return inner
		}
	}
	return ""
}

// looksLikeDeviceBlock 括号内容是否真的在描述设备（系统 / 机型）。
func looksLikeDeviceBlock(inner string) bool {
	inner = strings.ToLower(strings.TrimSpace(inner))
	if inner == "" || len(inner) > 190 {
		return false
	}
	if strings.Contains(inner, ";") {
		return true
	}
	for _, word := range deviceOSWords {
		if strings.Contains(inner, word) {
			return true
		}
	}
	return false
}

var deviceOSWords = []string{
	"android", "ios", "iphone", "ipad", "ipados", "macos", "mac os",
	"darwin", "windows", "linux", "harmony", "openharmony", "tvos",
	"watchos", "chromeos", "freebsd", "ubuntu", "debian",
}

// parseHardwareInner 解析括号块，返回 platform / 系统展示名 / 机型。
func parseHardwareInner(inner, wholeUA string) (platform, osName, model string) {
	inner = strings.TrimSpace(inner)
	lowerInner := strings.ToLower(inner)
	parts := splitDeviceParts(inner)

	switch {
	case strings.Contains(lowerInner, "windows"):
		platform = "windows"
		osName = windowsDisplayName(inner)
		model = pickModel(parts, func(p string) bool {
			lp := strings.ToLower(p)
			return strings.Contains(lp, "windows") || lp == "win64" || lp == "win32" ||
				lp == "x64" || lp == "x86" || lp == "x86_64" || lp == "amd64" || lp == "arm64"
		})
	case strings.Contains(lowerInner, "android"):
		platform = "android"
		osName = "Android" + versionSuffix(profileAndRe.FindStringSubmatch(inner))
		model = pickModel(parts, func(p string) bool {
			lp := strings.ToLower(p)
			return strings.Contains(lp, "android") || strings.HasPrefix(lp, "build/")
		})
	case strings.Contains(lowerInner, "iphone") || strings.Contains(lowerInner, "ipad") ||
		strings.Contains(lowerInner, "ipados") || strings.Contains(lowerInner, "ios"):
		platform = "ios"
		osName = iosDisplayName(inner, wholeUA)
		model = pickModel(parts, func(p string) bool {
			lp := strings.ToLower(p)
			return strings.Contains(lp, "ios") || strings.Contains(lp, "scale/") ||
				strings.Contains(lp, "mobile/") || lp == "khtml, like gecko" ||
				strings.HasPrefix(lp, "cpu ")
		})
	case strings.Contains(lowerInner, "macos") || strings.Contains(lowerInner, "mac os") ||
		strings.Contains(lowerInner, "macintosh") || strings.Contains(lowerInner, "macbook"):
		platform = "macos"
		osName = macDisplayName(inner, wholeUA)
		model = pickModel(parts, func(p string) bool {
			lp := strings.ToLower(p)
			return strings.Contains(lp, "mac os") || strings.Contains(lp, "macos") ||
				lp == "intel" || lp == "arm64" || lp == "x86_64"
		})
	case strings.Contains(lowerInner, "linux"):
		platform = "linux"
		osName = "Linux"
		model = pickModel(parts, func(p string) bool {
			lp := strings.ToLower(p)
			return strings.Contains(lp, "linux") || lp == "x86_64" || lp == "amd64"
		})
	default:
		plat, name, mdl := inferFromWholeUA(wholeUA)
		return plat, name, mdl
	}

	return platform, osName, model
}

// splitDeviceParts 把括号块按 ';' 拆成干净片段。
func splitDeviceParts(inner string) []string {
	raw := strings.FieldsFunc(inner, func(r rune) bool { return r == ';' })
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		if v := strings.TrimSpace(p); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// pickModel 从片段中挑选机型（最后一个不像系统 / 架构描述的片段）。
func pickModel(parts []string, reject func(string) bool) string {
	for i := len(parts) - 1; i >= 0; i-- {
		p := strings.TrimSpace(parts[i])
		if p == "" || reject(p) {
			continue
		}
		if len(p) > 60 {
			p = p[:60]
		}
		return p
	}
	return ""
}

// inferFromWholeUA 从整串 UA 推断平台 / 系统 / 机型（没有可用括号块时）。
func inferFromWholeUA(lower string) (platform, osName, model string) {
	if strings.Contains(lower, "iphone") {
		return "ios", iosDisplayName("", lower), ""
	}
	if strings.Contains(lower, "ipad") {
		return "ios", iosDisplayName("", lower), ""
	}
	if strings.Contains(lower, "android") {
		return "android", "Android" + versionSuffix(profileAndRe.FindStringSubmatch(lower)), ""
	}
	if strings.Contains(lower, "windows") || strings.Contains(lower, "win64") || strings.Contains(lower, "win32") {
		return "windows", windowsDisplayName(lower), ""
	}
	if strings.Contains(lower, "mac os x") || strings.Contains(lower, "macos") ||
		strings.Contains(lower, "macintosh") || strings.Contains(lower, "macbook") {
		return "macos", macDisplayName(lower, lower), ""
	}
	if m := profileDarwinRe.FindStringSubmatch(lower); len(m) == 3 {
		// Darwin 同时出现在 iOS 与 macOS 的 UA 中：
		//   - 有 CFNetwork（iOS 网络栈）-> iOS；
		//   - Darwin-only（原生 macOS App）-> macos，避免 MacBook 显示成 iPad。
		if strings.Contains(lower, "cfnetwork") {
			return "ios", iosDisplayName("", lower), ""
		}
		return "macos", macDisplayName(lower, lower), ""
	}
	if strings.Contains(lower, "cfnetwork") {
		return "ios", "iOS", ""
	}
	if strings.Contains(lower, "linux") {
		return "linux", "Linux", ""
	}
	return "", "", ""
}

// iosDisplayName 生成 iOS 展示名：优先显式 “iOS 17.2”，否则由 Darwin 版本换算。
func iosDisplayName(inner, wholeUA string) string {
	hay := inner + " " + wholeUA
	if m := profileIOSVerRe.FindStringSubmatch(hay); len(m) == 2 {
		ver := strings.TrimSpace(m[1])
		if ver != "" {
			return "iOS " + ver
		}
	}
	if m := profileDarwinRe.FindStringSubmatch(hay); len(m) == 3 {
		if major, err := atoiSafe(m[1]); err == nil {
			return darwinToIOS(major)
		}
	}
	return "iOS"
}

// darwinToIOS 把 Darwin 主版本映射为 iOS 展示名（与 v3board osLabel 一致）。
func darwinToIOS(major int) string {
	switch major {
	case 25:
		return "iOS 19"
	case 24:
		return "iOS 18"
	case 23:
		return "iOS 17"
	case 22:
		return "iOS 16"
	case 21:
		return "iOS 15"
	case 20:
		return "iOS 14"
	case 19:
		return "iOS 13"
	}
	return "iOS"
}

// macDisplayName 生成 macOS 展示名。
func macDisplayName(inner, wholeUA string) string {
	hay := inner + " " + wholeUA
	if m := profileMacOSXRe.FindStringSubmatch(hay); len(m) == 2 {
		ver := strings.ReplaceAll(strings.TrimSpace(m[1]), "_", ".")
		if ver != "" {
			return "macOS " + ver
		}
	}
	if m := profileMacOSRe.FindStringSubmatch(hay); len(m) == 2 {
		if ver := strings.TrimSpace(m[1]); ver != "" {
			return "macOS " + ver
		}
	}
	return "macOS"
}

// windowsDisplayName 生成 Windows 展示名：
//
//	"Windows 10 IoT Enterprise LTSC 2021" -> "Windows 10 IoT Enterprise"
//	"Windows NT 10.0"                     -> "Windows 10/11"
//	"Windows 11 Home"                     -> "Windows 11"
func windowsDisplayName(s string) string {
	l := strings.ToLower(s)
	iot := strings.Contains(l, "iot")
	base := "Windows"
	switch {
	case strings.Contains(l, "windows server 2025"):
		base = "Windows Server 2025"
	case strings.Contains(l, "windows server 2022"):
		base = "Windows Server 2022"
	case strings.Contains(l, "windows server 2019"):
		base = "Windows Server 2019"
	case strings.Contains(l, "windows server 2016"):
		base = "Windows Server 2016"
	case strings.Contains(l, "windows 11"):
		base = "Windows 11"
	case strings.Contains(l, "windows 10"):
		base = "Windows 10"
	case strings.Contains(l, "windows nt 10.0"):
		base = "Windows 10/11"
	case strings.Contains(l, "windows nt 6.3"):
		base = "Windows 8.1"
	case strings.Contains(l, "windows 8.1"):
		base = "Windows 8.1"
	case strings.Contains(l, "windows nt 6.2"), strings.Contains(l, "windows 8"):
		base = "Windows 8"
	case strings.Contains(l, "windows nt 6.1"), strings.Contains(l, "windows 7"):
		base = "Windows 7"
	}
	if iot && (base == "Windows 10" || base == "Windows 11") {
		base += " IoT Enterprise"
	}
	return base
}

// defaultOSLabel 仅用于请求头只给平台、没给系统版本时的展示。
func defaultOSLabel(platform string) string {
	switch platform {
	case "ios":
		return "iOS"
	case "macos":
		return "macOS"
	case "windows":
		return "Windows"
	case "android":
		return "Android"
	case "linux":
		return "Linux"
	}
	return ""
}

// buildProfileName 生成 "客户端 - 系统 (机型)" 形式的展示名。
func buildProfileName(p Profile) string {
	name := strings.TrimSpace(p.Client)
	osName := strings.TrimSpace(p.OS)
	model := strings.TrimSpace(p.Model)

	if name == "" {
		if osName != "" && osName != "Unknown" {
			name = "App - " + osName
		} else {
			name = "App"
		}
	} else if osName != "" && osName != "Unknown" {
		name += " - " + osName
	}
	if model != "" && !strings.Contains(strings.ToLower(name), strings.ToLower(model)) {
		name += " (" + model + ")"
	}
	return clamp(name, 100)
}

// versionSuffix 把正则捕获组变成 " 14" 形式。
func versionSuffix(m []string) string {
	if len(m) >= 2 && strings.TrimSpace(m[1]) != "" {
		return " " + strings.TrimSpace(m[1])
	}
	return ""
}

func atoiSafe(s string) (int, error) { return strconv.Atoi(strings.TrimSpace(s)) }

// tokenBoundary 判断 token 是否出现在单词边界（避免 clash 命中 clashx）。
func tokenBoundary(s string, start, length int) bool {
	if start > 0 {
		prev := rune(s[start-1])
		if isAlnumRune(prev) {
			return false
		}
	}
	end := start + length
	if end < len(s) {
		next := rune(s[end])
		if isAlnumRune(next) {
			return false
		}
	}
	return true
}

func isAlnumRune(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

// normalizedPlatform 把各种平台写法归一为 ios / macos / windows / android / linux。
// 返回空串表示无法识别（调用方会再从 UA 推断）。
func normalizedPlatform(v string) string {
	p := strings.ToLower(strings.TrimSpace(v))
	switch p {
	case "":
		return ""
	case "ios", "iphone", "ipad", "ipados", "iphone os", "ipad os", "apple":
		return "ios"
	case "macos", "mac os", "mac os x", "macosx", "darwin", "mac", "macintosh", "osx":
		return "macos"
	case "windows", "win", "win32", "win64", "windows nt":
		return "windows"
	case "android", "harmonyos", "openharmony":
		return "android"
	case "linux", "ubuntu", "debian", "centos", "alpine":
		return "linux"
	}
	return "unknown"
}
