package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"

	"goboard/internal/publicnet"
)

const (
	externalDoHConfTimeout = 8 * time.Second
	externalDoHConfMaxBody = 512 << 10
	externalDoHConfTTL     = 10 * time.Minute
	externalZoneCacheTTL   = 10 * time.Minute
	externalZoneTimeout    = 10 * time.Second
	externalDoHTimeout     = 5 * time.Second
	externalDoHMaxBody     = 1 << 20
)

type dohConfCacheEntry struct {
	endpoint string
	expires  time.Time
}

type zoneCacheEntry struct {
	zone    string
	expires time.Time
}

var (
	proxyDNSServerLineRe = regexp.MustCompile(`(?i)^\s*proxy[-_]dns[-_]server\s*[:=]\s*(.+?)\s*$`)
	doHURLInConfRe       = regexp.MustCompile(`https?://[^\s"'<>]+`)
)

func externalHashKey(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(sum[:])
}

func externalNeedsV4(recordType string) bool {
	return recordType == "" || recordType == "v4" || recordType == "both"
}

func externalNeedsV6(recordType string) bool {
	return recordType == "v6" || recordType == "both"
}

func cleanExternalConfValue(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if quote := value[0]; quote == '"' || quote == '\'' {
		if end := strings.IndexByte(value[1:], quote); end >= 0 {
			value = strings.TrimSpace(value[1 : 1+end])
		}
	} else if fields := strings.Fields(value); len(fields) > 0 {
		value = fields[0]
	}
	return strings.Trim(value, `"'`)
}

// extractExternalDoHURL extracts the newest proxy-dns-server entry from a
// .conf file, or falls back to the last valid DoH-looking URL in the file.
func extractExternalDoHURL(text string, allowPrivate bool) (string, error) {
	found := ""
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		matches := proxyDNSServerLineRe.FindStringSubmatch(line)
		if len(matches) != 2 {
			continue
		}
		value, err := normalizeDoHURL(cleanExternalConfValue(matches[1]), allowPrivate)
		if err == nil && value != "" {
			found = value
		}
	}
	if found != "" {
		return found, nil
	}
	fallback := ""
	lowerText := strings.ToLower(text)
	for _, raw := range doHURLInConfRe.FindAllString(text, -1) {
		value := strings.TrimRight(raw, ".,;)")
		value, err := normalizeDoHURL(value, allowPrivate)
		if err != nil || value == "" {
			continue
		}
		lower := strings.ToLower(value)
		if strings.Contains(lower, "dns-query") || strings.Contains(lower, "doh") || strings.Contains(lowerText, "doh") {
			return value, nil
		}
		fallback = value
	}
	if fallback != "" {
		return fallback, nil
	}
	return "", errors.New("未在 .conf 文件中找到有效的 DoH 地址")
}

func (s *ExternalNodes) resolveDDNSDoHConf(ctx context.Context, n *ExternalNode) (string, error) {
	var endpoint string
	err := s.withProxyPool(ctx, n, func(_ context.Context, proxy externalProxyEndpoint) error {
		var fetchErr error
		endpoint, fetchErr = s.resolveDDNSDoHConfWithProxy(ctx, n, proxy)
		return fetchErr
	})
	return endpoint, err
}

func (s *ExternalNodes) resolveDDNSDoHConfWithProxy(ctx context.Context, n *ExternalNode, proxy externalProxyEndpoint) (string, error) {
	if strings.TrimSpace(n.ProxyDNSURL) != "" {
		return strings.TrimSpace(n.ProxyDNSURL), nil
	}
	confURL := strings.TrimSpace(n.DohConfURL)
	if confURL == "" {
		return "", nil
	}
	normalizedURL, err := normalizeDoHConfURL(confURL, n.AllowPrivate)
	if err != nil {
		return "", fmt.Errorf("自动获取 DoH 的 .conf 链接无效：%w", err)
	}
	key := externalHashKey(normalizedURL, n.ProxyURL, fmt.Sprint(n.AllowPrivate))
	now := s.now()
	s.dohConfMu.Lock()
	entry, ok := s.dohConfCache[key]
	if ok && now.Before(entry.expires) {
		endpoint := entry.endpoint
		s.dohConfMu.Unlock()
		return endpoint, nil
	}
	s.dohConfMu.Unlock()

	loadCtx, cancel := context.WithTimeout(ctx, externalDoHConfTimeout)
	defer cancel()
	endpoint, fetchErr := fetchExternalDoHConfWithPolicy(loadCtx, normalizedURL, proxy.URL, proxy.AllowPrivateProxy, n.AllowPrivate)
	if fetchErr != nil {
		if ok && entry.endpoint != "" {
			slog.WarnContext(ctx, "下载 .conf 获取 DoH 失败，继续使用缓存", "node", n.ID, "err", fetchErr)
			return entry.endpoint, nil
		}
		return "", fmt.Errorf("无法获取 DoH 的 .conf：%w", fetchErr)
	}
	s.dohConfMu.Lock()
	if s.dohConfCache == nil {
		s.dohConfCache = map[string]dohConfCacheEntry{}
	}
	s.dohConfCache[key] = dohConfCacheEntry{endpoint: endpoint, expires: s.now().Add(externalDoHConfTTL)}
	s.dohConfMu.Unlock()
	return endpoint, nil
}

func fetchExternalDoHConf(ctx context.Context, confURL, proxyURL string, allowPrivate bool) (string, error) {
	return fetchExternalDoHConfWithPolicy(ctx, confURL, proxyURL, allowPrivate, allowPrivate)
}

func fetchExternalDoHConfWithPolicy(ctx context.Context, confURL, proxyURL string, allowPrivateProxy, allowPrivateTarget bool) (string, error) {
	parsed, err := url.Parse(confURL)
	if err != nil || parsed.Hostname() == "" {
		return "", errors.New(".conf 地址无效")
	}
	if err := ensureExternalURLPublic(ctx, parsed, allowPrivateTarget); err != nil {
		return "", err
	}
	client, err := newExternalProxyHTTPClient(ctx, proxyURL, externalDoHConfTimeout, allowPrivateProxy, allowPrivateTarget)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, confURL, nil)
	if err != nil {
		return "", errors.New("请求创建失败")
	}
	req.Header.Set("Accept", "text/plain, */*")
	req.Header.Set("User-Agent", "GoBoard-DDNS/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return "", sanitizeExternalHTTPError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, externalDoHConfMaxBody+1))
	if err != nil {
		return "", errors.New("读取 .conf 失败")
	}
	if len(body) > externalDoHConfMaxBody {
		return "", errors.New(".conf 文件过大")
	}
	return extractExternalDoHURL(string(body), allowPrivateTarget)
}

func (s *ExternalNodes) resolveDDNSSourceIPs(ctx context.Context, n *ExternalNode) (string, string, error) {
	var v4, v6 string
	err := s.withProxyPool(ctx, n, func(_ context.Context, proxy externalProxyEndpoint) error {
		var resolveErr error
		v4, v6, resolveErr = s.resolveDDNSSourceIPsWithProxy(ctx, n, proxy)
		return resolveErr
	})
	return v4, v6, err
}

func (s *ExternalNodes) resolveDDNSSourceIPsWithProxy(ctx context.Context, n *ExternalNode, proxy externalProxyEndpoint) (string, string, error) {
	dohURL, err := s.resolveDDNSDoHConfWithProxy(ctx, n, proxy)
	if err != nil {
		return "", "", err
	}
	if dohURL == "" {
		return resolveExternalSourceIPs(ctx, n.DDNSSourceDomain, n.AllowPrivate)
	}
	return resolveExternalSourceIPsViaDoHWithPolicy(ctx, dohURL, proxy.URL, n.DDNSSourceDomain, proxy.AllowPrivateProxy, n.AllowPrivate, n.DDNSRecordType)
}

func resolveExternalSourceIPsViaDoH(ctx context.Context, endpoint, proxyURL, domain string, allowPrivate bool, recordType string) (string, string, error) {
	return resolveExternalSourceIPsViaDoHWithPolicy(ctx, endpoint, proxyURL, domain, allowPrivate, allowPrivate, recordType)
}

func resolveExternalSourceIPsViaDoHWithPolicy(ctx context.Context, endpoint, proxyURL, domain string, allowPrivateProxy, allowPrivateTarget bool, recordType string) (string, string, error) {
	var v4, v6 string
	if externalNeedsV4(recordType) {
		ips, err := lookupExternalDoHWithPolicy(ctx, endpoint, proxyURL, domain, 1, allowPrivateProxy, allowPrivateTarget)
		if err != nil {
			return "", "", fmt.Errorf("DoH 解析 IPv4 失败：%w", err)
		}
		v4 = firstExternalPublicIP(ips, allowPrivateTarget, false)
		if v4 == "" {
			return "", "", errors.New("DDNS 来源域名没有公网 IPv4 地址")
		}
	}
	if externalNeedsV6(recordType) {
		ips, err := lookupExternalDoHWithPolicy(ctx, endpoint, proxyURL, domain, 28, allowPrivateProxy, allowPrivateTarget)
		if err != nil {
			return "", "", fmt.Errorf("DoH 解析 IPv6 失败：%w", err)
		}
		v6 = firstExternalPublicIP(ips, allowPrivateTarget, true)
		if v6 == "" {
			return "", "", errors.New("DDNS 来源域名没有公网 IPv6 地址")
		}
	}
	return v4, v6, nil
}

func firstExternalPublicIP(ips []string, allowPrivate, wantV6 bool) string {
	for _, raw := range ips {
		addr, err := netip.ParseAddr(strings.TrimSpace(strings.Trim(raw, "[]")))
		if err != nil {
			continue
		}
		addr = addr.Unmap().WithZone("")
		if wantV6 != addr.Is6() || (wantV6 && addr.Is4()) {
			continue
		}
		if !allowPrivate && !publicnet.Allowed(addr) {
			continue
		}
		return addr.String()
	}
	return ""
}

func normalizeDoHConfURL(raw string, allowPrivate bool) (string, error) {
	return normalizeExternalURLField("自动获取 DoH 的 .conf 链接", raw, allowPrivate, 512)
}

func (s *ExternalNodes) lookupCloudflareZoneID(ctx context.Context, token, domain string) (string, error) {
	return s.lookupCloudflareZoneIDWithProxy(ctx, token, domain, externalProxyEndpoint{})
}

func (s *ExternalNodes) lookupCloudflareZoneIDWithProxy(ctx context.Context, token, domain string, proxy externalProxyEndpoint) (string, error) {
	token = strings.TrimSpace(token)
	domain = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(domain), "."))
	if token == "" || domain == "" {
		return "", errors.New("缺少 Cloudflare Token 或域名")
	}
	key := externalHashKey(token, domain)
	now := s.now()
	s.zoneMu.Lock()
	if entry, ok := s.zoneCache[key]; ok && now.Before(entry.expires) {
		zone := entry.zone
		s.zoneMu.Unlock()
		return zone, nil
	}
	s.zoneMu.Unlock()

	lookupCtx, cancel := context.WithTimeout(ctx, externalZoneTimeout)
	defer cancel()
	labels := strings.Split(domain, ".")
	lastErr := errors.New("Cloudflare 中没有匹配的 Zone")
	for i := 0; i < len(labels)-1 && i < 5; i++ {
		candidate := strings.Join(labels[i:], ".")
		query := url.Values{"name": {candidate}, "status": {"active"}, "per_page": {"1"}}
		var out struct {
			Success bool `json:"success"`
			Result  []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"result"`
			Errors []struct {
				Message string `json:"message"`
			} `json:"errors"`
		}
		if err := s.cloudflareRequestWithProxy(lookupCtx, "GET", "/zones?"+query.Encode(), token, nil, &out, proxy); err != nil {
			lastErr = err
			continue
		}
		if !out.Success {
			if len(out.Errors) > 0 {
				lastErr = errors.New(out.Errors[0].Message)
			} else {
				lastErr = errors.New("Cloudflare 查询 Zone 失败")
			}
			continue
		}
		if len(out.Result) > 0 && out.Result[0].ID != "" {
			s.zoneMu.Lock()
			if s.zoneCache == nil {
				s.zoneCache = map[string]zoneCacheEntry{}
			}
			s.zoneCache[key] = zoneCacheEntry{zone: out.Result[0].ID, expires: s.now().Add(externalZoneCacheTTL)}
			s.zoneMu.Unlock()
			return out.Result[0].ID, nil
		}
	}
	return "", lastErr
}
