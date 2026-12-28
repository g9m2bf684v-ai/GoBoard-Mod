// Package geoip 提供离线 IP 归属地查询。数据来自 ip2region v2 的 IPv4/IPv6 xdb
// （Apache-2.0），首次查询时才解压内嵌 gzip，不访问外部网络。
package geoip

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"io"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/lionsoul2014/ip2region/binding/golang/xdb"
)

// Locator 查询 IP 归属地，查不到时返回空串。
type Locator interface {
	Locate(ip string) string
	LocateShort(ip string) string
	LocateDisplay(ip string) string
	Close()
}

// None 在测试或不启用归属地时使用。
type None struct{}

func (None) Locate(string) string        { return "" }
func (None) LocateShort(string) string   { return "" }
func (None) LocateDisplay(string) string { return "未知" }
func (None) Close()                      {}

// Open 加载内嵌离线库。查询在首次使用时进行，因此启动时不需要解压大文件。
func Open() (Locator, error) {
	return &Embedded{cache: newLocCache(20000, 24*time.Hour), enableIPv6: true}, nil
}

//go:embed data/ip2region_v4.xdb.gz
var v4GZ []byte

//go:embed data/ip2region_v6.xdb.gz
var v6GZ []byte

// Embedded 内嵌 xdb。每个版本使用 sync.Pool 复用 Searcher（Searcher 不是并发安全的）。
type Embedded struct {
	once4, once6 sync.Once
	pool4, pool6 *sync.Pool
	err4, err6   error
	cache        *locCache
	enableIPv6   bool
}

func (e *Embedded) init(version *xdb.Version, gz []byte, once *sync.Once, pool **sync.Pool, errp *error) {
	once.Do(func() {
		buf, err := gunzip(gz)
		if err != nil {
			*errp = err
			return
		}
		if _, err := xdb.LoadHeaderFromBuff(buf); err != nil {
			*errp = err
			return
		}
		p := &sync.Pool{New: func() any {
			s, err := xdb.NewWithBuffer(version, buf)
			if err != nil {
				return nil
			}
			return s
		}}
		*pool = p
	})
}

func (e *Embedded) region(ip string) string {
	addr, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil {
		return ""
	}
	addr = addr.Unmap()
	if isLocalAddr(addr) {
		return "内网IP"
	}
	key := addr.String()
	if v, ok := e.cache.get(key); ok {
		return v
	}
	var pool *sync.Pool
	if addr.Is4() {
		e.init(xdb.IPv4, v4GZ, &e.once4, &e.pool4, &e.err4)
		pool, err = e.pool4, e.err4
	} else {
		if !e.enableIPv6 {
			return ""
		}
		e.init(xdb.IPv6, v6GZ, &e.once6, &e.pool6, &e.err6)
		pool, err = e.pool6, e.err6
	}
	if err != nil || pool == nil {
		return ""
	}
	s, _ := pool.Get().(*xdb.Searcher)
	if s == nil {
		return ""
	}
	region, serr := s.Search(key)
	pool.Put(s)
	if serr != nil {
		return ""
	}
	e.cache.set(key, region)
	return region
}

func (e *Embedded) Locate(ip string) string        { return parseRegion(e.region(ip)).fullString() }
func (e *Embedded) LocateShort(ip string) string   { return parseRegion(e.region(ip)).shortString() }
func (e *Embedded) LocateDisplay(ip string) string { return parseRegion(e.region(ip)).displayString() }
func (e *Embedded) Close()                         {}

// Format 把 ip2region 原始 region 整理为空格分隔的文字，去掉占位与重复项。
func Format(region string) string {
	parts := splitRegion(region)
	return strings.Join(parts, " ")
}

// regionInfo 是解析后的归属地。
type regionInfo struct {
	Country     string
	Province    string
	City        string
	ISP         string
	CountryCode string
	Local       bool
}

// parseRegion 兼容 ip2region 的 3/4/5/6 段字段布局。
func parseRegion(region string) regionInfo {
	raw := strings.TrimSpace(region)
	if raw == "" {
		return regionInfo{}
	}
	if raw == "内网IP" || strings.Contains(raw, "|内网IP|") || strings.HasSuffix(raw, "|内网IP") {
		return regionInfo{Local: true}
	}
	fields := strings.Split(raw, "|")
	if n := len(fields); n >= 5 && isCountryCode(strings.TrimSpace(fields[n-1])) {
		fields = fields[:n-1]
	}
	clean := func(i int) string {
		if i < 0 || i >= len(fields) {
			return ""
		}
		v := strings.TrimSpace(fields[i])
		if v == "0" {
			return ""
		}
		return v
	}
	info := regionInfo{Country: clean(0), CountryCode: countryCodeFromRegion(raw)}
	switch {
	case len(fields) >= 5:
		info.Province, info.City, info.ISP = clean(2), clean(3), clean(4)
	case len(fields) == 4:
		info.Province, info.City, info.ISP = clean(1), clean(2), clean(3)
	case len(fields) == 3:
		info.Province, info.City = clean(1), clean(2)
	case len(fields) == 2:
		info.Province = clean(1)
	}
	info.Province = trimAdminSuffix(cleanSegment(info.Province))
	info.City = trimAdminSuffix(cleanSegment(info.City))
	if info.Province != "" && info.City != "" {
		if strings.Contains(info.Province, info.City) {
			info.City = ""
		} else if strings.Contains(info.City, info.Province) {
			info.Province = ""
		}
	}
	return info
}

func (r regionInfo) shortParts() []string {
	if r.Local {
		return []string{"内网IP"}
	}
	parts := []string{r.Country, r.Province, r.City}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" && (len(out) == 0 || out[len(out)-1] != p) {
			out = append(out, p)
		}
	}
	return out
}

func (r regionInfo) shortString() string { return strings.Join(r.shortParts(), " ") }

func (r regionInfo) displayString() string {
	parts := r.shortParts()
	if len(parts) == 0 {
		return "未知"
	}
	if len(parts) == 1 && parts[0] == "内网IP" {
		return "内网 IP"
	}
	return strings.Join(parts, " · ")
}

func (r regionInfo) fullString() string {
	if r.Local {
		return "内网IP"
	}
	parts := r.shortParts()
	if r.ISP != "" {
		parts = append(parts, r.ISP)
	}
	return strings.Join(parts, " ")
}

func countryCodeFromRegion(region string) string {
	region = strings.TrimSpace(region)
	if region == "" || region == "内网IP" || strings.EqualFold(region, "Reserved") {
		return ""
	}
	parts := strings.Split(region, "|")
	if n := len(parts); n >= 5 && isCountryCode(strings.TrimSpace(parts[n-1])) {
		return strings.ToUpper(strings.TrimSpace(parts[n-1]))
	}
	return ""
}

func isLocalAddr(a netip.Addr) bool {
	return !a.IsValid() || a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() ||
		a.IsLinkLocalMulticast() || a.IsUnspecified()
}

func cleanSegment(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	for _, pair := range [][2]string{{"(", ")"}, {"（", "）"}} {
		if i := strings.Index(s, pair[0]); i > 0 {
			if j := strings.Index(s[i:], pair[1]); j > 0 {
				s = strings.TrimSpace(s[:i] + s[i+j+len(pair[1]):])
			}
		}
	}
	return s
}

func isCountryCode(s string) bool {
	s = strings.TrimSpace(s)
	return len(s) == 2 && strings.ToUpper(s) == s && s[0] >= 'A' && s[0] <= 'Z' && s[1] >= 'A' && s[1] <= 'Z'
}

func splitRegion(region string) []string {
	parts := strings.Split(strings.TrimSpace(region), "|")
	if n := len(parts); n >= 5 && len(parts[n-1]) == 2 && strings.ToUpper(parts[n-1]) == parts[n-1] {
		parts = parts[:n-1]
	}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || p == "0" || (len(out) > 0 && out[len(out)-1] == p) {
			continue
		}
		out = append(out, p)
	}
	return out
}

var adminSuffixes = []string{"维吾尔自治区", "壮族自治区", "回族自治区", "特别行政区", "自治区", "自治州", "省", "市", "州", " City"}

func trimAdminSuffix(s string) string {
	runes := []rune(s)
	for _, suf := range adminSuffixes {
		sr := []rune(suf)
		if strings.HasSuffix(s, suf) && len(runes)-len(sr) >= 2 {
			return strings.TrimSuffix(s, suf)
		}
	}
	return s
}

func gunzip(b []byte) ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

// locCache 小型 TTL 缓存，避免热点 IP 重复二分查找。
type locCache struct {
	mu  sync.RWMutex
	m   map[string]locEntry
	max int
	ttl time.Duration
}

type locEntry struct {
	region string
	exp    int64
}

func newLocCache(max int, ttl time.Duration) *locCache {
	return &locCache{m: make(map[string]locEntry, 256), max: max, ttl: ttl}
}

func (c *locCache) get(ip string) (string, bool) {
	c.mu.RLock()
	e, ok := c.m[ip]
	c.mu.RUnlock()
	if !ok {
		return "", false
	}
	if e.exp < time.Now().Unix() {
		c.mu.Lock()
		delete(c.m, ip)
		c.mu.Unlock()
		return "", false
	}
	return e.region, true
}

func (c *locCache) set(ip, region string) {
	if region == "" {
		return
	}
	c.mu.Lock()
	if len(c.m) >= c.max {
		n := 0
		limit := c.max / 8
		for k := range c.m {
			delete(c.m, k)
			n++
			if n >= limit {
				break
			}
		}
	}
	c.m[ip] = locEntry{region: region, exp: time.Now().Add(c.ttl).Unix()}
	c.mu.Unlock()
}

// DisplayLocation 把短归属地转为界面展示格式。
func DisplayLocation(short string) string {
	s := strings.TrimSpace(short)
	if s == "" || strings.EqualFold(s, "reserved") {
		return "未知"
	}
	if s == "内网IP" || s == "内网 IP" {
		return "内网 IP"
	}
	return strings.Join(strings.Fields(s), " · ")
}

// CountryCode 返回 locator 解析的两字母国家代码；未知时返回空串。
func CountryCode(l Locator, ip string) string {
	if l == nil {
		return ""
	}
	if locator, ok := l.(interface{ LocateCountryCode(string) string }); ok {
		return strings.ToUpper(strings.TrimSpace(locator.LocateCountryCode(ip)))
	}
	return ""
}

// ShortFormat 精简归属地：国家 + 省 + 市，空格连接。
func ShortFormat(region string) string {
	return parseRegion(region).shortString()
}
