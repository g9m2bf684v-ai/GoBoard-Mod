package service

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"golang.org/x/net/dns/dnsmessage"
	xproxy "golang.org/x/net/proxy"

	"goboard/internal/publicnet"
)

const (
	// proxy_url is stored in a MySQL TEXT column now. Keep a margin below the
	// 65,535-byte TEXT limit and count bytes as well as runes.
	maxExternalProxyAddressLen   = 60_000
	maxExternalProxyAddressBytes = 65_535
	externalProxyDialTimeout     = 8 * time.Second
	externalProxyTestTimeout     = 10 * time.Second
	externalProxyTestWorkers     = 4
	externalProxyTestMaxPoolWait = 45 * time.Second
	externalProxyControlTarget   = "www.cloudflare.com:443"
)

var externalNodeLinkSchemes = []string{
	"vless://", "vmess://", "ss://", "ssr://", "trojan://",
	"hysteria2://", "hy2://", "hysteria://", "tuic://", "anytls://",
	"naive+https://", "naive+quic://", "mierus://", "wireguard://",
}

// Replaceable in tests so a whole-pool test can exercise aggregation without
// starting real proxy cores or making network connections.
var externalProxyTestProbe func(*ExternalNodes, context.Context, proxyPoolCandidate, ExternalProxyTestInput, string, string) (string, int64, error)

func isNodeLinkProxy(raw string) bool {
	value := strings.ToLower(strings.TrimSpace(raw))
	for _, scheme := range externalNodeLinkSchemes {
		if strings.HasPrefix(value, scheme) {
			return true
		}
	}
	return false
}

func hasControlChars(value string) bool {
	return strings.ContainsFunc(value, unicode.IsControl)
}

func normalizeProxyAddress(raw string) (string, error) {
	// A legacy single proxy/node link stays a single endpoint. When the field
	// contains multiple lines it is a proxy pool, so reuse the pool normalizer.
	if strings.ContainsAny(raw, "\r\n") {
		return normalizeProxyPoolText(raw)
	}
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", nil
	}
	if len([]rune(value)) > maxExternalProxyAddressLen {
		return "", fmt.Errorf("代理地址不能超过 %d 个字符", maxExternalProxyAddressLen)
	}
	if hasControlChars(value) {
		return "", errors.New("代理地址包含控制字符")
	}
	lower := strings.ToLower(value)
	switch {
	case strings.HasPrefix(lower, "socks5://"), strings.HasPrefix(lower, "socks5h://"):
		u, err := url.Parse(value)
		if err != nil || u.Hostname() == "" {
			return "", errors.New("SOCKS5 代理地址格式无效")
		}
		if u.Port() == "" {
			return "", errors.New("SOCKS5 代理必须指定端口")
		}
		if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
			return "", errors.New("SOCKS5 代理不能包含 path/query/fragment")
		}
		return value, nil
	case strings.HasPrefix(lower, "http://"), strings.HasPrefix(lower, "https://"):
		u, err := url.Parse(value)
		if err != nil || u.Hostname() == "" {
			return "", errors.New("HTTP 代理地址格式无效")
		}
		if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
			return "", errors.New("HTTP 代理不能包含 path/query/fragment")
		}
		return value, nil
	case isNodeLinkProxy(value):
		if _, err := parseExternalLink(value); err != nil {
			return "", fmt.Errorf("节点链接无效：%w", err)
		}
		return value, nil
	default:
		return "", errors.New("代理地址必须使用 socks5://、socks5h://、http://、https://，或受支持的节点链接")
	}
}

func normalizeDoHURL(raw string, allowPrivate bool) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", nil
	}
	if len([]rune(value)) > 512 {
		return "", errors.New("DoH 地址不能超过 512 个字符")
	}
	if hasControlChars(value) {
		return "", errors.New("DoH 地址包含控制字符")
	}
	u, err := url.Parse(value)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return "", errors.New("DoH 地址格式无效")
	}
	if u.Scheme != "https" && !(allowPrivate && u.Scheme == "http") {
		return "", errors.New("DoH 地址必须使用 HTTPS（或显式允许内网 HTTP）")
	}
	return value, nil
}

func ensureExternalURLPublic(ctx context.Context, target *url.URL, allowPrivate bool) error {
	if allowPrivate || target == nil || target.Hostname() == "" {
		return nil
	}
	host := target.Hostname()
	if ip := net.ParseIP(strings.Trim(host, "[]")); ip != nil {
		addr, ok := netip.AddrFromSlice(ip)
		if !ok || !publicnet.Allowed(addr.Unmap()) {
			return publicnet.ErrPrivate
		}
		return nil
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return fmt.Errorf("无法解析目标域名 %s: %w", host, err)
	}
	if len(addrs) == 0 {
		return fmt.Errorf("无法解析目标域名 %s", host)
	}
	for _, item := range addrs {
		addr, ok := netip.AddrFromSlice(item.IP)
		if !ok || !publicnet.Allowed(addr.Unmap()) {
			return publicnet.ErrPrivate
		}
	}
	return nil
}

func newExternalProxyHTTPClient(ctx context.Context, proxyURL string, timeout time.Duration, allowPrivateProxy, allowPrivateTarget bool) (*http.Client, error) {
	transport, err := getExternalProxyTransport(ctx, proxyURL, timeout, allowPrivateProxy, allowPrivateTarget)
	if err != nil {
		return nil, err
	}
	client := &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 6 {
				return errors.New("重定向次数过多")
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return errors.New("不支持的重定向协议")
			}
			if req.URL.User != nil {
				return errors.New("不支持的重定向认证")
			}
			return ensureExternalURLPublic(req.Context(), req.URL, allowPrivateTarget)
		},
	}
	return client, nil
}

// externalProxyTransportCache reuses transports for the same proxy and policy.
// Node-link proxies are not cached because their local SOCKS bridge can be
// restarted on a new port when it becomes idle.
const maxCachedProxyTransports = 32

type externalProxyTransportKey struct {
	proxy              string
	timeout            time.Duration
	allowPrivateProxy  bool
	allowPrivateTarget bool
}

type externalProxyTransportEntry struct {
	transport *http.Transport
	lastUsed  time.Time
}

var externalProxyTransports = struct {
	mu      sync.Mutex
	entries map[externalProxyTransportKey]*externalProxyTransportEntry
}{entries: map[externalProxyTransportKey]*externalProxyTransportEntry{}}

func getExternalProxyTransport(ctx context.Context, proxyURL string, timeout time.Duration, allowPrivateProxy, allowPrivateTarget bool) (*http.Transport, error) {
	normalized, err := normalizeProxyAddress(proxyURL)
	if err != nil {
		return nil, err
	}
	if isNodeLinkProxy(normalized) {
		return newExternalProxyTransport(ctx, normalized, timeout, allowPrivateProxy, allowPrivateTarget)
	}
	key := externalProxyTransportKey{proxy: normalized, timeout: timeout, allowPrivateProxy: allowPrivateProxy, allowPrivateTarget: allowPrivateTarget}
	now := time.Now()
	externalProxyTransports.mu.Lock()
	if entry := externalProxyTransports.entries[key]; entry != nil {
		entry.lastUsed = now
		transport := entry.transport
		externalProxyTransports.mu.Unlock()
		return transport, nil
	}
	externalProxyTransports.mu.Unlock()
	transport, err := newExternalProxyTransport(ctx, normalized, timeout, allowPrivateProxy, allowPrivateTarget)
	if err != nil {
		return nil, err
	}
	externalProxyTransports.mu.Lock()
	defer externalProxyTransports.mu.Unlock()
	if entry := externalProxyTransports.entries[key]; entry != nil {
		transport.CloseIdleConnections()
		entry.lastUsed = now
		return entry.transport, nil
	}
	for len(externalProxyTransports.entries) >= maxCachedProxyTransports {
		var oldestKey externalProxyTransportKey
		var oldest *externalProxyTransportEntry
		for k, entry := range externalProxyTransports.entries {
			if oldest == nil || entry.lastUsed.Before(oldest.lastUsed) {
				oldestKey, oldest = k, entry
			}
		}
		if oldest == nil {
			break
		}
		oldest.transport.CloseIdleConnections()
		delete(externalProxyTransports.entries, oldestKey)
	}
	externalProxyTransports.entries[key] = &externalProxyTransportEntry{transport: transport, lastUsed: now}
	return transport, nil
}

func newExternalDialer(timeout time.Duration, allowPrivate bool) *net.Dialer {
	dialer := &net.Dialer{Timeout: timeout}
	if allowPrivate {
		return dialer
	}
	dialer.Control = func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		addr, err := netip.ParseAddr(host)
		if err != nil || !publicnet.Allowed(addr.Unmap()) {
			return publicnet.ErrPrivate
		}
		return nil
	}
	return dialer
}

// ensureProxyAddressAllowed rejects a private HTTP/SOCKS proxy host or node-link
// target unless the caller explicitly enables private access.
func ensureProxyAddressAllowed(ctx context.Context, proxyURL string, allowPrivate bool) error {
	if allowPrivate || strings.TrimSpace(proxyURL) == "" {
		return nil
	}
	if isNodeLinkProxy(proxyURL) {
		input, err := parseExternalLink(proxyURL)
		if err != nil {
			return err
		}
		return ensureExternalHostPublic(ctx, input.Host, false)
	}
	u, err := url.Parse(proxyURL)
	if err != nil || u.Hostname() == "" {
		return errors.New("代理地址格式无效")
	}
	return ensureExternalHostPublic(ctx, u.Hostname(), false)
}

func newExternalProxyTransport(ctx context.Context, proxyURL string, timeout time.Duration, allowPrivateProxy, allowPrivateTarget bool) (*http.Transport, error) {
	if strings.TrimSpace(proxyURL) == "" {
		if allowPrivateTarget {
			base, ok := http.DefaultTransport.(*http.Transport)
			if !ok {
				base = &http.Transport{}
			} else {
				base = base.Clone()
			}
			base.Proxy = nil
			base.DialContext = newExternalDialer(timeout, true).DialContext
			return base, nil
		}
		return publicnet.NewTransport(), nil
	}
	normalized, err := normalizeProxyAddress(proxyURL)
	if err != nil {
		return nil, err
	}
	if err := ensureProxyAddressAllowed(ctx, normalized, allowPrivateProxy); err != nil {
		return nil, err
	}
	if isNodeLinkProxy(normalized) {
		local, err := acquireNodeLinkProxy(ctx, normalized)
		if err != nil {
			return nil, err
		}
		normalized = local
		// The local bridge always listens on loopback; the original node host
		// was already checked above and the target still obeys allowPrivateTarget.
		allowPrivateProxy = true
	}
	u, err := url.Parse(normalized)
	if err != nil || u.Hostname() == "" {
		return nil, errors.New("代理地址格式无效")
	}
	proxyDialer := newExternalDialer(timeout, allowPrivateProxy)
	if strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "https") {
		transport := &http.Transport{
			Proxy:                 http.ProxyURL(u),
			DialContext:           proxyDialer.DialContext,
			ForceAttemptHTTP2:     true,
			TLSHandshakeTimeout:   timeout,
			ResponseHeaderTimeout: time.Minute,
			IdleConnTimeout:       time.Minute,
		}
		return transport, nil
	}
	if strings.EqualFold(u.Scheme, "socks5") || strings.EqualFold(u.Scheme, "socks5h") {
		d, err := xproxy.FromURL(u, proxyDialer)
		if err != nil {
			return nil, fmt.Errorf("无法创建 SOCKS5 dialer：%w", err)
		}
		transport := &http.Transport{
			Proxy:               nil,
			ForceAttemptHTTP2:   true,
			TLSHandshakeTimeout: timeout,
			IdleConnTimeout:     time.Minute,
		}
		transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			if !allowPrivateTarget {
				host, _, err := net.SplitHostPort(addr)
				if err != nil {
					return nil, err
				}
				if err := ensureExternalHostPublic(ctx, host, false); err != nil {
					return nil, err
				}
			}
			if cd, ok := d.(xproxy.ContextDialer); ok {
				return cd.DialContext(ctx, network, addr)
			}
			return d.Dial(network, addr)
		}
		return transport, nil
	}
	return nil, errors.New("不支持的代理协议")
}

func ensureExternalHostPublic(ctx context.Context, host string, allowPrivate bool) error {
	if allowPrivate {
		return nil
	}
	if ip := net.ParseIP(strings.Trim(host, "[]")); ip != nil {
		addr, ok := netip.AddrFromSlice(ip)
		if !ok || !publicnet.Allowed(addr.Unmap()) {
			return publicnet.ErrPrivate
		}
		return nil
	}
	// Do not give up on the host's system resolver alone. VPS hosts commonly
	// have a missing or broken /etc/resolv.conf while mihomo/sing-box (and the
	// public DNS/DoH fallbacks below) can resolve the node domain just fine.
	resolveCtx, cancel := context.WithTimeout(ctx, externalHostResolveTimeout)
	defer cancel()
	if _, err := lookupExternalHostPublicAddresses(resolveCtx, host); err != nil {
		if errors.Is(err, publicnet.ErrPrivate) {
			return err
		}
		return fmt.Errorf("%w %s", errExternalHostUnresolved, host)
	}
	return nil
}

func lookupExternalDoH(ctx context.Context, endpoint, proxyURL, host string, qtype uint16, allowPrivate bool) ([]string, error) {
	return lookupExternalDoHWithPolicy(ctx, endpoint, proxyURL, host, qtype, allowPrivate, allowPrivate)
}

// lookupExternalDoHWithPolicy keeps the DoH endpoint's privacy policy separate
// from the proxy host's policy. A locally bridged node link always listens on
// loopback while the DoH target still has to obey allow_private.
func lookupExternalDoHWithPolicy(ctx context.Context, endpoint, proxyURL, host string, qtype uint16, allowPrivateProxy, allowPrivateTarget bool) ([]string, error) {
	normalized, err := normalizeDoHURL(endpoint, allowPrivateTarget)
	if err != nil {
		return nil, err
	}
	if normalized == "" {
		return nil, errors.New("DoH 地址为空")
	}
	base, err := url.Parse(normalized)
	if err != nil {
		return nil, errors.New("DoH 地址格式无效")
	}
	if err := ensureExternalURLPublic(ctx, base, allowPrivateTarget); err != nil {
		return nil, err
	}
	reqCtx, cancel := context.WithTimeout(ctx, externalDoHTimeout)
	defer cancel()
	client, err := newExternalProxyHTTPClient(reqCtx, proxyURL, externalDoHTimeout, allowPrivateProxy, allowPrivateTarget)
	if err != nil {
		return nil, err
	}

	var failures []string
	if ips, err := lookupExternalDoHJSON(reqCtx, client, base, host, qtype); err == nil && len(ips) > 0 {
		return ips, nil
	} else if err != nil {
		failures = append(failures, "JSON: "+err.Error())
	}
	if ips, err := lookupExternalDoHWire(reqCtx, client, base, host, qtype); err == nil && len(ips) > 0 {
		return ips, nil
	} else if err != nil {
		failures = append(failures, "Wire: "+err.Error())
	}
	if len(failures) == 0 {
		return nil, errors.New("DoH 没有返回地址")
	}
	return nil, errors.New(strings.Join(failures, "；"))
}

func readExternalBody(resp *http.Response, max int) ([]byte, error) {
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, int64(max)+1))
	if err != nil {
		return nil, err
	}
	if len(body) > max {
		return nil, errors.New("响应过大")
	}
	return body, nil
}

func lookupExternalDoHJSON(ctx context.Context, client *http.Client, base *url.URL, host string, qtype uint16) ([]string, error) {
	u := *base
	q := u.Query()
	q.Set("name", host)
	if qtype == 28 {
		q.Set("type", "AAAA")
	} else {
		q.Set("type", "A")
	}
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errors.New("请求创建失败")
	}
	req.Header.Set("Accept", "application/dns-json")
	req.Header.Set("User-Agent", "GoBoard-DoH/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return nil, sanitizeExternalHTTPError(err)
	}
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		resp.Body.Close()
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := readExternalBody(resp, externalDoHMaxBody)
	if err != nil {
		return nil, err
	}
	var out struct {
		Status int `json:"Status"`
		Answer []struct {
			Type int    `json:"type"`
			Data string `json:"data"`
		} `json:"Answer"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, errors.New("响应不是有效 JSON")
	}
	if out.Status != 0 {
		return nil, fmt.Errorf("DNS 状态 %d", out.Status)
	}
	wantType := 1
	if qtype == 28 {
		wantType = 28
	}
	var ips []string
	for _, answer := range out.Answer {
		if answer.Type != wantType {
			continue
		}
		ip := net.ParseIP(strings.TrimSpace(answer.Data))
		if ip == nil {
			continue
		}
		if wantType == 1 && ip.To4() == nil {
			continue
		}
		if wantType == 28 && ip.To4() != nil {
			continue
		}
		ips = append(ips, ip.String())
	}
	if len(ips) == 0 {
		return nil, errors.New("没有匹配的记录")
	}
	return ips, nil
}

func lookupExternalDoHWire(ctx context.Context, client *http.Client, base *url.URL, host string, qtype uint16) ([]string, error) {
	name, err := dnsmessage.NewName(strings.TrimSuffix(host, ".") + ".")
	if err != nil {
		return nil, errors.New("域名无效")
	}
	var msg dnsmessage.Message
	msg.Header.RecursionDesired = true
	recordType := dnsmessage.TypeA
	if qtype == 28 {
		recordType = dnsmessage.TypeAAAA
	}
	msg.Questions = []dnsmessage.Question{{Name: name, Type: recordType, Class: dnsmessage.ClassINET}}
	query, err := msg.Pack()
	if err != nil {
		return nil, errors.New("DNS 查询构造失败")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base.String(), bytes.NewReader(query))
	if err != nil {
		return nil, errors.New("请求创建失败")
	}
	req.Header.Set("Content-Type", "application/dns-message")
	req.Header.Set("Accept", "application/dns-message")
	req.Header.Set("User-Agent", "GoBoard-DoH/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return nil, sanitizeExternalHTTPError(err)
	}
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		resp.Body.Close()
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := readExternalBody(resp, externalDoHMaxBody)
	if err != nil {
		return nil, err
	}
	var out dnsmessage.Message
	if err := out.Unpack(body); err != nil {
		return nil, errors.New("DNS 响应解析失败")
	}
	var ips []string
	for _, answer := range out.Answers {
		switch record := answer.Body.(type) {
		case *dnsmessage.AResource:
			if qtype == 1 {
				ips = append(ips, netip.AddrFrom4(record.A).String())
			}
		case *dnsmessage.AAAAResource:
			if qtype == 28 {
				ips = append(ips, netip.AddrFrom16(record.AAAA).String())
			}
		}
	}
	if len(ips) == 0 {
		return nil, errors.New("没有匹配的记录")
	}
	return ips, nil
}

type ExternalProxyTestDetail struct {
	Label     string `json:"label"`
	Source    string `json:"source"`
	OK        bool   `json:"ok"`
	LatencyMS int64  `json:"latency_ms"`
	Error     string `json:"error,omitempty"`
}

type ExternalProxyTestResult struct {
	OK          bool                      `json:"ok"`
	LatencyMS   int64                     `json:"latency_ms"`
	IP          string                    `json:"ip,omitempty"`
	Error       string                    `json:"error,omitempty"`
	Total       int                       `json:"total"`
	Healthy     int                       `json:"healthy"`
	Failed      int                       `json:"failed"`
	DNSFailed   int                       `json:"dns_failed"`
	TimedOut    int                       `json:"timed_out"`
	ActiveLabel string                    `json:"active_label,omitempty"`
	Details     []ExternalProxyTestDetail `json:"details,omitempty"`
}

type ExternalProxyTestInput struct {
	ProxyURL         string `json:"proxy_url"`
	ProxyDNSURL      string `json:"proxy_dns_url"`
	DDNSSourceDomain string `json:"ddns_source_domain"`
	AllowPrivate     bool   `json:"allow_private"`
}

type proxyProbeOutcome struct {
	candidate proxyPoolCandidate
	ip        string
	latency   int64
	err       error
}

// TestProxy validates every node in the proxy pool. Each candidate is probed
// through the configured DoH endpoint when present, otherwise through a stable
// public control target. The response is intentionally bounded: only 20
// per-node details are returned, and every label/error is stripped of
// credentials before it leaves the process.
func (s *ExternalNodes) TestProxy(ctx context.Context, input ExternalProxyTestInput) (*ExternalProxyTestResult, error) {
	rawPool := strings.TrimSpace(input.ProxyURL)
	if len(proxyPoolLines(rawPool)) == 0 {
		rawPool = ""
	}
	dohURL := strings.TrimSpace(input.ProxyDNSURL)
	if dohURL != "" {
		if _, err := normalizeDoHURL(dohURL, input.AllowPrivate); err != nil {
			return nil, err
		}
	}
	if rawPool == "" {
		if dohURL == "" {
			return nil, errors.New("请填写代理地址或 Proxy DNS (DoH)")
		}
		return s.testDirectProxy(ctx, input, dohURL)
	}
	if _, err := ParseProxyPool(rawPool); err != nil {
		return nil, err
	}
	// An explicit test must not reuse a subscription fetched before the admin
	// edited the pool.
	s.invalidateProxySubscriptions(rawPool)
	candidates, warnings, err := s.proxyPoolCandidates(ctx, rawPool, input.AllowPrivate, true)
	if err != nil {
		return nil, err
	}
	if len(candidates) == 0 {
		errorText := strings.Join(warnings, "；")
		if errorText == "" {
			errorText = "代理池为空或没有可用节点"
		}
		return &ExternalProxyTestResult{OK: false, Error: errorText}, nil
	}
	host := strings.TrimSpace(input.DDNSSourceDomain)
	if host == "" || net.ParseIP(strings.Trim(host, "[]")) != nil {
		host = "www.cloudflare.com"
	}
	// Keep the existing explicit rejection for a single private/invalid
	// candidate, but never stop because a node hostname cannot be resolved:
	// that node must be measured and counted in the aggregate result.
	if len(candidates) == 1 {
		if err := s.validateTestCandidate(ctx, candidates[0], input.AllowPrivate); err != nil &&
			!errors.Is(err, errExternalHostUnresolved) {
			return nil, err
		}
	}
	// A subscription pool can contain many nodes. Measure every candidate
	// instead of letting one slow/DNS-broken node consume the whole test budget:
	// allow one per-probe timeout per worker batch, capped below the HTTP write
	// timeout so the aggregated result can still reach the browser.
	poolWait := time.Duration((len(candidates)+externalProxyTestWorkers-1)/externalProxyTestWorkers) * externalProxyTestTimeout
	if poolWait > externalProxyTestMaxPoolWait {
		poolWait = externalProxyTestMaxPoolWait
	}
	probeCtx, cancel := context.WithTimeout(ctx, poolWait)
	defer cancel()
	outcomes := make([]proxyProbeOutcome, len(candidates))
	sem := make(chan struct{}, externalProxyTestWorkers)
	probe := externalProxyTestProbe
	if probe == nil {
		probe = (*ExternalNodes).probeProxyCandidate
	}
	var wg sync.WaitGroup
	for i := range candidates {
		i := i
		if probeCtx.Err() != nil {
			outcomes[i] = proxyProbeOutcome{candidate: candidates[i], err: probeCtx.Err()}
			continue
		}
		select {
		case sem <- struct{}{}:
		case <-probeCtx.Done():
			outcomes[i] = proxyProbeOutcome{candidate: candidates[i], err: probeCtx.Err()}
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			candidate := candidates[i]
			child, childCancel := context.WithTimeout(probeCtx, externalProxyTestTimeout)
			defer childCancel()
			ip, latency, probeErr := probe(s, child, candidate, input, dohURL, host)
			if probeErr != nil {
				probeErr = sanitizeProxyPoolError(probeErr, candidates)
			}
			outcomes[i] = proxyProbeOutcome{candidate: candidate, ip: ip, latency: latency, err: probeErr}
		}()
	}
	wg.Wait()

	result := &ExternalProxyTestResult{Total: len(candidates)}
	bestIdx := -1
	var bestLatency int64
	lastError := ""
	for i := range outcomes {
		outcome := outcomes[i]
		if outcome.err == nil {
			result.Healthy++
			if bestIdx < 0 || outcome.latency < bestLatency {
				bestIdx, bestLatency = i, outcome.latency
			}
		} else {
			result.Failed++
			switch {
			case isExternalProxyTestDNSError(outcome.err):
				result.DNSFailed++
			case isExternalProxyTestTimeout(outcome.err):
				result.TimedOut++
			}
			lastError = outcome.err.Error()
		}
	}
	result.OK = result.Healthy > 0
	if bestIdx >= 0 {
		best := outcomes[bestIdx]
		result.LatencyMS = best.latency
		result.IP = best.ip
		result.ActiveLabel = best.candidate.Label
	} else {
		result.Error = lastError
		if len(warnings) > 0 {
			warningText := strings.Join(warnings, "；")
			if result.Error != "" {
				result.Error = warningText + "；" + result.Error
			} else {
				result.Error = warningText
			}
		}
		if result.Error == "" {
			result.Error = "没有可用节点"
		}
	}
	details := len(outcomes)
	if details > proxyTestMaxDetails {
		details = proxyTestMaxDetails
	}
	result.Details = make([]ExternalProxyTestDetail, 0, details)
	for i := 0; i < details; i++ {
		outcome := outcomes[i]
		detail := ExternalProxyTestDetail{
			Label: outcome.candidate.Label, Source: outcome.candidate.SourceLabel,
			OK: outcome.err == nil, LatencyMS: outcome.latency,
		}
		if detail.Source == "" {
			detail.Source = "direct"
		}
		if outcome.err != nil {
			detail.Error = outcome.err.Error()
		}
		result.Details = append(result.Details, detail)
	}
	return result, nil
}

func (s *ExternalNodes) validateTestCandidate(ctx context.Context, candidate proxyPoolCandidate, allowPrivate bool) error {
	if candidate.Input != nil {
		return ensureExternalHostPublic(ctx, candidate.Input.Host, allowPrivate)
	}
	return ensureProxyAddressAllowed(ctx, candidate.URI, allowPrivate)
}

func isExternalProxyTestDNSError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, errExternalHostUnresolved) {
		return true
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return true
	}
	text := strings.ToLower(err.Error())
	for _, needle := range []string{
		"无法解析目标域名", "no such host", "nodename nor servname provided",
		"temporary failure in name resolution", "server misbehaving", "lookup ",
	} {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}

func isExternalProxyTestTimeout(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	text := strings.ToLower(err.Error())
	for _, needle := range []string{"timeout", "timed out", "超时", "deadline exceeded"} {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}

func (s *ExternalNodes) probeProxyCandidate(ctx context.Context, candidate proxyPoolCandidate, input ExternalProxyTestInput, dohURL, host string) (string, int64, error) {
	endpoint, err := s.acquireProxyCandidate(ctx, candidate, input.AllowPrivate)
	if err != nil {
		return "", 0, err
	}
	start := time.Now()
	if dohURL != "" {
		ips, probeErr := lookupExternalDoHWithPolicy(ctx, dohURL, endpoint.URL, host, 1, endpoint.AllowPrivateProxy, input.AllowPrivate)
		latency := time.Since(start).Milliseconds()
		if probeErr != nil {
			return "", latency, probeErr
		}
		ip := ""
		if len(ips) > 0 {
			ip = ips[0]
		}
		return ip, latency, nil
	}
	conn, proxyErr, dialErr := dialExternalTargetViaProxyPolicy(ctx, endpoint.URL, externalProxyControlTarget, externalProxyDialTimeout, endpoint.AllowPrivateProxy)
	latency := time.Since(start).Milliseconds()
	if conn != nil {
		_ = conn.Close()
	}
	if dialErr != nil {
		errText := dialErr.Error()
		if proxyErr {
			errText = "代理链路不可用：" + errText
		}
		return "", latency, errors.New(errText)
	}
	return "", latency, nil
}

func (s *ExternalNodes) testDirectProxy(ctx context.Context, input ExternalProxyTestInput, dohURL string) (*ExternalProxyTestResult, error) {
	probeCtx, cancel := context.WithTimeout(ctx, externalProxyTestTimeout)
	defer cancel()
	start := time.Now()
	if dohURL != "" {
		host := strings.TrimSpace(input.DDNSSourceDomain)
		if host == "" || net.ParseIP(strings.Trim(host, "[]")) != nil {
			host = "www.cloudflare.com"
		}
		ips, probeErr := lookupExternalDoHWithPolicy(probeCtx, dohURL, "", host, 1, input.AllowPrivate, input.AllowPrivate)
		latency := time.Since(start).Milliseconds()
		if probeErr != nil {
			return &ExternalProxyTestResult{OK: false, LatencyMS: latency, Error: probeErr.Error()}, nil
		}
		ip := ""
		if len(ips) > 0 {
			ip = ips[0]
		}
		return &ExternalProxyTestResult{OK: true, LatencyMS: latency, IP: ip}, nil
	}
	conn, proxyErr, dialErr := dialExternalTargetViaProxyPolicy(probeCtx, "", externalProxyControlTarget, externalProxyDialTimeout, input.AllowPrivate)
	latency := time.Since(start).Milliseconds()
	if conn != nil {
		_ = conn.Close()
	}
	if dialErr != nil {
		errText := dialErr.Error()
		if proxyErr {
			errText = "代理链路不可用：" + errText
		}
		return &ExternalProxyTestResult{OK: false, LatencyMS: latency, Error: errText}, nil
	}
	return &ExternalProxyTestResult{OK: true, LatencyMS: latency}, nil
}

func dialExternalTargetViaProxy(ctx context.Context, proxyURL, target string, timeout time.Duration, allowPrivate bool) (net.Conn, bool, error) {
	return dialExternalTargetViaProxyPolicy(ctx, proxyURL, target, timeout, allowPrivate)
}

// dialExternalTargetViaProxyPolicy separates the proxy-host privacy policy
// from the local bridge policy. A node-link bridge is loopback after the
// original node host has been validated by the caller.
func dialExternalTargetViaProxyPolicy(ctx context.Context, proxyURL, target string, timeout time.Duration, allowPrivateProxy bool) (net.Conn, bool, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	proxyURL = strings.TrimSpace(proxyURL)
	if proxyURL == "" {
		conn, err := (&net.Dialer{Timeout: timeout}).DialContext(ctx, "tcp", target)
		return conn, false, err
	}
	normalized, err := normalizeProxyAddress(proxyURL)
	if err != nil {
		return nil, true, err
	}
	if err := ensureProxyAddressAllowed(ctx, normalized, allowPrivateProxy); err != nil {
		return nil, true, err
	}
	if isNodeLinkProxy(normalized) {
		local, err := acquireNodeLinkProxy(ctx, normalized)
		if err != nil {
			return nil, true, err
		}
		conn, err := dialExternalSOCKS5(ctx, local, target, timeout, true)
		return conn, err != nil, err
	}
	u, err := url.Parse(normalized)
	if err != nil || u.Hostname() == "" {
		return nil, true, errors.New("代理地址格式无效")
	}
	switch strings.ToLower(u.Scheme) {
	case "socks5", "socks5h":
		conn, err := dialExternalSOCKS5(ctx, u, target, timeout, allowPrivateProxy)
		return conn, err != nil, err
	case "http", "https":
		return dialExternalHTTPProxy(ctx, u, target, timeout, allowPrivateProxy)
	default:
		return nil, true, errors.New("不支持的代理协议")
	}
}

func dialExternalSOCKS5(ctx context.Context, proxyURL any, target string, timeout time.Duration, allowPrivate bool) (net.Conn, error) {
	var u *url.URL
	switch value := proxyURL.(type) {
	case string:
		parsed, err := url.Parse(value)
		if err != nil || parsed.Hostname() == "" {
			return nil, errors.New("SOCKS5 代理地址格式无效")
		}
		u = parsed
	case *url.URL:
		u = value
	default:
		return nil, errors.New("SOCKS5 代理地址格式无效")
	}
	d, err := xproxy.FromURL(u, newExternalDialer(timeout, allowPrivate))
	if err != nil {
		return nil, fmt.Errorf("无法创建 SOCKS5 dialer：%w", err)
	}
	pctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if cd, ok := d.(xproxy.ContextDialer); ok {
		return cd.DialContext(pctx, "tcp", target)
	}
	return d.Dial("tcp", target)
}

func dialExternalHTTPProxy(ctx context.Context, u *url.URL, target string, timeout time.Duration, allowPrivate bool) (net.Conn, bool, error) {
	proxyAddr := u.Host
	if u.Port() == "" {
		if strings.EqualFold(u.Scheme, "https") {
			proxyAddr = net.JoinHostPort(u.Hostname(), "443")
		} else {
			proxyAddr = net.JoinHostPort(u.Hostname(), "80")
		}
	}
	pctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var conn net.Conn
	var err error
	dialer := newExternalDialer(timeout, allowPrivate)
	if strings.EqualFold(u.Scheme, "https") {
		d := tls.Dialer{NetDialer: dialer, Config: &tls.Config{ServerName: u.Hostname()}}
		conn, err = d.DialContext(pctx, "tcp", proxyAddr)
	} else {
		conn, err = dialer.DialContext(pctx, "tcp", proxyAddr)
	}
	if err != nil {
		return nil, true, fmt.Errorf("无法连接 HTTP 代理：%w", err)
	}
	_ = conn.SetDeadline(time.Now().Add(timeout))
	var req strings.Builder
	fmt.Fprintf(&req, "CONNECT %s HTTP/1.1\r\nHost: %s\r\nProxy-Connection: keep-alive\r\n", target, target)
	if u.User != nil {
		username := u.User.Username()
		password, _ := u.User.Password()
		cred := base64.StdEncoding.EncodeToString([]byte(username + ":" + password))
		fmt.Fprintf(&req, "Proxy-Authorization: Basic %s\r\n", cred)
	}
	req.WriteString("\r\n")
	if _, err := io.WriteString(conn, req.String()); err != nil {
		_ = conn.Close()
		return nil, true, fmt.Errorf("发送 HTTP CONNECT 失败：%w", err)
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
	if err != nil {
		_ = conn.Close()
		return nil, true, fmt.Errorf("读取 HTTP CONNECT 响应失败：%w", err)
	}
	if resp.StatusCode == http.StatusOK {
		_ = conn.SetDeadline(time.Time{})
		return conn, false, nil
	}
	_ = conn.Close()
	if resp.StatusCode == http.StatusProxyAuthRequired {
		return nil, true, errors.New("HTTP 代理认证失败 (407)")
	}
	return nil, true, fmt.Errorf("HTTP 代理返回 %d", resp.StatusCode)
}
