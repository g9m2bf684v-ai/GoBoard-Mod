package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"goboard/internal/guard"
	"goboard/internal/node"
)

const (
	// proxySubscriptionTTL is how long a successfully parsed subscription is
	// reused before another HTTP fetch. The DDNS worker may run frequently, and
	// subscription providers commonly rate-limit repeated downloads.
	proxySubscriptionTTL = 25 * time.Minute
	// proxySubscriptionStaleFor keeps the last good node list usable for a few
	// hours after the TTL expires when a refresh fails.
	proxySubscriptionStaleFor = 4 * time.Hour
	proxySubscriptionTimeout  = 10 * time.Second
	proxySubscriptionMaxBody  = 4 << 20
	// proxyPoolMaxCandidates bounds work from a hostile or huge subscription.
	proxyPoolMaxCandidates = 1000
	proxyPoolMaxAttempts   = 5
	proxyCooldownFirst     = 3 * time.Minute
	proxyCooldownSecond    = 6 * time.Minute
	proxyCooldownMax       = 10 * time.Minute
	proxyTestMaxDetails    = 20
)

// subUserAgents are real client identities rotated for every subscription
// fetch/update. Some providers/WAFs block a fixed or Go default UA, so the
// selected UA falls back through the remaining two when the first attempt
// returns 403/404 or a body that cannot be parsed as a subscription.
var subUserAgents = []string{
	"ClashVerge/2.0.0",
	"Shadowrocket/2134 CFNetwork/1496.0.7 Darwin/23.5.0",
	"v2rayN/6.45",
}

// proxySubscriptionFetchFailure carries a concise, client-safe failure reason
// and whether another User-Agent is worth trying.
type proxySubscriptionFetchFailure struct {
	reason   string
	fallback bool
}

var (
	proxySubscriptionURLPattern    = regexp.MustCompile(`https?://[^\s"'<>()\[\]{}，；;]+`)
	proxySubscriptionSecretPattern = regexp.MustCompile(`(?i)\b(token|access_token|password|passwd|pwd|uuid)=([^&\s]+)`)
	proxySubscriptionUUIDPattern   = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
)

// ProxyPoolItemKind distinguishes a direct proxy/node URI from a subscription
// URL. The distinction is intentionally structural: a direct HTTP proxy has no
// path/query/fragment, while a subscription endpoint normally carries a path
// and/or token query. Legacy single proxy URLs keep working unchanged.
type ProxyPoolItemKind string

const (
	ProxyPoolDirect       ProxyPoolItemKind = "direct"
	ProxyPoolSubscription ProxyPoolItemKind = "subscription"
)

type ProxyPoolItem struct {
	Kind  ProxyPoolItemKind
	Value string
}

// ProxyPool is the normalized, deduplicated, ordered proxy pool stored in
// v2_server_external.proxy_url.
type ProxyPool struct {
	Items         []ProxyPoolItem
	Direct        []string
	Subscriptions []string
}

// proxyPoolCandidate is one concrete proxy to try. URI candidates are direct
// proxy URLs or node links; Input is set for node links and Clash YAML nodes so
// the existing local mihomo/sing-box bridge can be used.
type proxyPoolCandidate struct {
	Key         string
	Label       string
	Source      string
	SourceLabel string
	URI         string
	Input       *ExternalNodeInput
}

type proxySubscriptionCacheEntry struct {
	URL        string
	Nodes      []proxyPoolCandidate
	FetchedAt  time.Time
	Expires    time.Time
	StaleUntil time.Time
}

// poolState is the per-external-node round-robin and cooldown state. nextIdx is
// zero-based and always points at the candidate to try first on the next call.
type poolState struct {
	mu        sync.Mutex
	nextIdx   int
	cooldowns map[string]time.Time
	failures  map[string]int

	activeIndex int
	activeLabel string
	total       int
	healthy     int
}

type proxyPoolStatus struct {
	ActiveIndex int
	ActiveLabel string
	Total       int
	Healthy     int
}

type externalProxyEndpoint struct {
	URL               string
	AllowPrivateProxy bool
	Candidate         proxyPoolCandidate
}

func (s *ExternalNodes) proxyNow() time.Time {
	if s != nil && s.now != nil {
		return s.now()
	}
	return time.Now()
}

func proxyPoolLines(raw string) []string {
	raw = strings.TrimPrefix(raw, "\ufeff")
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	seen := map[string]struct{}{}
	out := []string{}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if _, ok := seen[line]; ok {
			continue
		}
		seen[line] = struct{}{}
		out = append(out, line)
	}
	return out
}

// ParseProxyPool parses a multi-line proxy pool. Empty lines, # comments and
// exact duplicates are dropped. Invalid or unsupported lines are skipped as
// long as at least one usable entry remains.
func ParseProxyPool(raw string) (*ProxyPool, error) {
	pool := &ProxyPool{}
	lines := proxyPoolLines(raw)
	if len(lines) == 0 {
		return pool, nil
	}
	for _, line := range lines {
		item, err := classifyProxyPoolLine(line)
		if err != nil {
			continue
		}
		pool.Items = append(pool.Items, item)
		switch item.Kind {
		case ProxyPoolSubscription:
			pool.Subscriptions = append(pool.Subscriptions, item.Value)
		default:
			pool.Direct = append(pool.Direct, item.Value)
		}
	}
	if len(pool.Items) == 0 {
		return nil, errors.New("代理池中没有有效条目")
	}
	return pool, nil
}

func classifyProxyPoolLine(line string) (ProxyPoolItem, error) {
	line = strings.TrimSpace(line)
	lower := strings.ToLower(line)
	if isNodeLinkProxy(line) {
		if _, err := parseExternalLink(line); err != nil {
			return ProxyPoolItem{}, err
		}
		return ProxyPoolItem{Kind: ProxyPoolDirect, Value: line}, nil
	}
	switch {
	case strings.HasPrefix(lower, "socks5://"), strings.HasPrefix(lower, "socks5h://"):
		if _, err := normalizeProxyAddress(line); err != nil {
			return ProxyPoolItem{}, err
		}
		return ProxyPoolItem{Kind: ProxyPoolDirect, Value: line}, nil
	case strings.HasPrefix(lower, "http://"), strings.HasPrefix(lower, "https://"):
		u, err := url.Parse(line)
		if err != nil || u.Hostname() == "" {
			return ProxyPoolItem{}, errors.New("代理地址格式无效")
		}
		if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
			return ProxyPoolItem{Kind: ProxyPoolSubscription, Value: line}, nil
		}
		if _, err := normalizeProxyAddress(line); err != nil {
			return ProxyPoolItem{}, err
		}
		return ProxyPoolItem{Kind: ProxyPoolDirect, Value: line}, nil
	default:
		return ProxyPoolItem{}, errors.New("不支持的代理地址")
	}
}

func hasProxyPoolControlChars(value string) bool {
	return strings.ContainsFunc(value, func(r rune) bool {
		return r != '\n' && r != '\r' && r != '\t' && unicode.IsControl(r)
	})
}

// normalizeProxyPoolText validates and canonicalizes the admin form value:
// comments, blanks, duplicates and invalid lines are removed. A legacy single
// proxy/node link is returned unchanged.
func normalizeProxyPoolText(raw string) (string, error) {
	value := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(raw, "\r\n", "\n"), "\r", "\n"))
	if value == "" {
		return "", nil
	}
	if len([]rune(value)) > maxExternalProxyAddressLen || len([]byte(value)) > maxExternalProxyAddressBytes {
		return "", fmt.Errorf("代理地址不能超过 %d 个字符", maxExternalProxyAddressLen)
	}
	if hasProxyPoolControlChars(value) {
		return "", errors.New("代理地址包含控制字符")
	}
	pool, err := ParseProxyPool(value)
	if err != nil {
		return "", err
	}
	if len(pool.Items) == 0 {
		return "", nil
	}
	lines := make([]string, 0, len(pool.Items))
	for _, item := range pool.Items {
		lines = append(lines, item.Value)
	}
	normalized := strings.Join(lines, "\n")
	if len([]byte(normalized)) > maxExternalProxyAddressBytes {
		return "", fmt.Errorf("代理地址不能超过 %d 个字符", maxExternalProxyAddressLen)
	}
	return normalized, nil
}

func normalizeProxySubscriptionURL(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", errors.New("订阅地址为空")
	}
	if len([]rune(value)) > 4096 {
		return "", errors.New("订阅地址不能超过 4096 个字符")
	}
	if hasControlChars(value) {
		return "", errors.New("订阅地址包含控制字符")
	}
	u, err := url.Parse(value)
	if err != nil || u.Hostname() == "" {
		return "", errors.New("订阅地址格式无效")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("订阅地址必须使用 HTTP 或 HTTPS")
	}
	return value, nil
}

// proxyCandidateFromURI builds a candidate for a direct proxy or node URI.
func proxyCandidateFromURI(uri, source string, input *ExternalNodeInput) proxyPoolCandidate {
	return proxyPoolCandidate{
		Key:         externalHashKey("uri", uri),
		Label:       maskProxyURI(uri),
		Source:      source,
		SourceLabel: maskProxySource(source),
		URI:         uri,
		Input:       input,
	}
}

func proxyCandidateFromInput(input *ExternalNodeInput, source string) proxyPoolCandidate {
	return proxyPoolCandidate{
		Key:         proxyCandidateInputKey(input),
		Label:       maskProxyInput(input),
		Source:      source,
		SourceLabel: maskProxySource(source),
		Input:       input,
	}
}

func proxyCandidateInputKey(input *ExternalNodeInput) string {
	if input == nil {
		return externalHashKey("config", "")
	}
	payload, err := json.Marshal(struct {
		Protocol string
		Host     string
		Port     int32
		Config   any
		Client   any
	}{string(input.Protocol), input.Host, input.Port, input.Config, input.Client})
	if err != nil {
		return externalHashKey("config", input.Host, strconv.Itoa(int(input.Port)))
	}
	return externalHashKey("config", string(payload))
}

func maskProxySource(source string) string {
	if strings.TrimSpace(source) == "" || source == "direct" {
		return "direct"
	}
	return maskProxyURI(source)
}

func maskProxyInput(input *ExternalNodeInput) string {
	if input == nil {
		return "***"
	}
	host := strings.TrimSpace(input.Host)
	if host == "" {
		return "***"
	}
	scheme := strings.ToLower(string(input.Protocol))
	if scheme == "" {
		scheme = "node"
	}
	return fmt.Sprintf("%s://***@%s", scheme, net.JoinHostPort(host, strconv.Itoa(int(input.Port))))
}

// maskProxyURI returns a label that is safe to log or return to the UI. It
// removes userinfo, subscription paths/tokens and node-link query strings. The
// raw credential is never part of the result.
func maskProxyURI(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	lower := strings.ToLower(value)
	if isNodeLinkProxy(value) {
		input, err := parseExternalLink(value)
		if err != nil {
			if idx := strings.Index(value, "://"); idx > 0 {
				return value[:idx+3] + "***"
			}
			return "***"
		}
		scheme := lower
		if idx := strings.Index(lower, "://"); idx > 0 {
			scheme = lower[:idx]
		}
		return fmt.Sprintf("%s://***@%s", scheme, net.JoinHostPort(input.Host, strconv.Itoa(int(input.Port))))
	}
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		u, err := url.Parse(value)
		if err != nil || u.Hostname() == "" {
			return "***"
		}
		host := u.Host
		if u.User != nil {
			host = "***@" + host
		}
		if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
			return u.Scheme + "://" + host + "/***"
		}
		return u.Scheme + "://" + host
	}
	u, err := url.Parse(value)
	if err == nil && u.Scheme != "" && u.Hostname() != "" {
		host := u.Host
		if u.User != nil {
			host = "***@" + host
		}
		if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
			return u.Scheme + "://" + host + "/***"
		}
		return u.Scheme + "://" + host
	}
	return "***"
}

func (s *ExternalNodes) resolveProxySubscription(ctx context.Context, subURL string, allowPrivate, force bool) ([]proxyPoolCandidate, error) {
	normalized, err := normalizeProxySubscriptionURL(subURL)
	if err != nil {
		return nil, err
	}
	key := externalHashKey(normalized, fmt.Sprint(allowPrivate))
	now := s.proxyNow()
	s.proxySubMu.RLock()
	entry, ok := s.proxySubCache[key]
	s.proxySubMu.RUnlock()
	if ok && !force && now.Before(entry.Expires) {
		return cloneProxyCandidates(entry.Nodes), nil
	}
	result, err, _ := s.proxySubFlight.Do(key, func() (any, error) {
		now := s.proxyNow()
		s.proxySubMu.RLock()
		cached, cachedOK := s.proxySubCache[key]
		s.proxySubMu.RUnlock()
		if cachedOK && !force && now.Before(cached.Expires) {
			return cloneProxyCandidates(cached.Nodes), nil
		}
		nodes, fetchErr := s.fetchProxySubscription(ctx, normalized, allowPrivate)
		if fetchErr != nil {
			if cachedOK && now.Before(cached.StaleUntil) {
				slog.WarnContext(ctx, "获取代理订阅失败，继续使用缓存", "sub", maskProxyURI(normalized), "err", proxySubscriptionErrorReason(fetchErr))
				return cloneProxyCandidates(cached.Nodes), nil
			}
			return nil, fetchErr
		}
		s.proxySubMu.Lock()
		if s.proxySubCache == nil {
			s.proxySubCache = map[string]proxySubscriptionCacheEntry{}
		}
		s.proxySubCache[key] = proxySubscriptionCacheEntry{
			URL: normalized, Nodes: nodes, FetchedAt: now,
			Expires: now.Add(proxySubscriptionTTL), StaleUntil: now.Add(proxySubscriptionTTL + proxySubscriptionStaleFor),
		}
		s.proxySubMu.Unlock()
		return cloneProxyCandidates(nodes), nil
	})
	if err != nil {
		return nil, err
	}
	nodes, _ := result.([]proxyPoolCandidate)
	return nodes, nil
}

func cloneProxyCandidates(nodes []proxyPoolCandidate) []proxyPoolCandidate {
	if len(nodes) == 0 {
		return nil
	}
	return append([]proxyPoolCandidate{}, nodes...)
}

func (s *ExternalNodes) fetchProxySubscription(ctx context.Context, subURL string, allowPrivate bool) ([]proxyPoolCandidate, error) {
	u, err := url.Parse(subURL)
	if err != nil || u.Hostname() == "" {
		return nil, errors.New("订阅地址格式无效")
	}
	if err := ensureExternalURLPublic(ctx, u, allowPrivate); err != nil {
		return nil, err
	}
	reasons := make([]string, 0, len(subUserAgents))
	start := s.nextSubUserAgentStart()
	for offset := 0; offset < len(subUserAgents); offset++ {
		userAgent := subUserAgents[(start+offset)%len(subUserAgents)]
		nodes, failure, err := s.fetchProxySubscriptionOnce(ctx, subURL, allowPrivate, userAgent)
		if err != nil {
			return nil, err
		}
		if failure == nil {
			sourceLabel := maskProxySource(subURL)
			for i := range nodes {
				nodes[i].Source = subURL
				nodes[i].SourceLabel = sourceLabel
			}
			if len(nodes) > proxyPoolMaxCandidates {
				nodes = nodes[:proxyPoolMaxCandidates]
			}
			return nodes, nil
		}
		reasons = appendProxySubscriptionReason(reasons, failure.reason)
		if !failure.fallback || ctx.Err() != nil {
			break
		}
	}
	if len(reasons) == 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return nil, errors.New("订阅请求失败")
	}
	return nil, errors.New(strings.Join(reasons, "；"))
}

func (s *ExternalNodes) nextSubUserAgentStart() int {
	if len(subUserAgents) == 0 {
		return 0
	}
	// Add(1) returns the new value, so the first fetch starts at index 0.
	return int((s.subUserAgent.Add(1) - 1) % uint64(len(subUserAgents)))
}

// fetchProxySubscriptionOnce performs one fetch with a specific client
// User-Agent. Each attempt gets its own 10s timeout, matching the per-request
// timeout contract, and the response body is capped at 4 MiB.
func (s *ExternalNodes) fetchProxySubscriptionOnce(ctx context.Context, subURL string, allowPrivate bool, userAgent string) ([]proxyPoolCandidate, *proxySubscriptionFetchFailure, error) {
	reqCtx, cancel := context.WithTimeout(ctx, proxySubscriptionTimeout)
	defer cancel()
	client, err := newExternalProxyHTTPClient(reqCtx, "", proxySubscriptionTimeout, allowPrivate, allowPrivate)
	if err != nil {
		return nil, nil, err
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, subURL, nil)
	if err != nil {
		return nil, nil, errors.New("订阅请求创建失败")
	}
	req.Header.Set("Accept", "*/*")
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, &proxySubscriptionFetchFailure{
			reason: proxySubscriptionNetworkErrorReason(err),
		}, nil
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return nil, &proxySubscriptionFetchFailure{
			reason:   fmt.Sprintf("HTTP %d", resp.StatusCode),
			fallback: resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusNotFound,
		}, nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, proxySubscriptionMaxBody+1))
	if err != nil {
		return nil, &proxySubscriptionFetchFailure{
			reason: "read body: " + proxySubscriptionNetworkErrorReason(err),
		}, nil
	}
	if len(body) > proxySubscriptionMaxBody {
		return nil, &proxySubscriptionFetchFailure{reason: "response body exceeds 4 MiB"}, nil
	}
	nodes, err := parseProxySubscription(body)
	if err != nil {
		return nil, &proxySubscriptionFetchFailure{
			reason:   proxySubscriptionErrorReason(err),
			fallback: true,
		}, nil
	}
	return nodes, nil, nil
}

func appendProxySubscriptionReason(reasons []string, reason string) []string {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return reasons
	}
	for _, existing := range reasons {
		if existing == reason {
			return reasons
		}
	}
	return append(reasons, reason)
}

// proxySubscriptionNetworkErrorReason reduces transport failures to a short,
// secret-free label while keeping the useful failure class for the UI.
func proxySubscriptionNetworkErrorReason(err error) string {
	if err == nil {
		return "unknown error"
	}
	err = sanitizeExternalHTTPError(err)
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		if strings.Contains(strings.ToLower(err.Error()), "tls handshake") {
			return "TLS handshake timeout"
		}
		return "timeout"
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
		return "no such host"
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return "EOF"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	if errors.Is(err, context.Canceled) {
		return "canceled"
	}
	return proxySubscriptionErrorReason(err)
}

// proxySubscriptionErrorReason returns an error detail that is safe to show to
// the client and write to logs: URLs are masked and token/password/UUID values
// are scrubbed.
func proxySubscriptionErrorReason(err error) string {
	if err == nil {
		return ""
	}
	text := truncateExternalError(sanitizeExternalHTTPError(err))
	if text == "" {
		return "unknown error"
	}
	text = proxySubscriptionURLPattern.ReplaceAllStringFunc(text, maskProxyURI)
	text = proxySubscriptionSecretPattern.ReplaceAllString(text, "***")
	text = proxySubscriptionUUIDPattern.ReplaceAllString(text, "***")
	if strings.TrimSpace(text) == "" {
		return "unknown error"
	}
	return text
}

func parseProxySubscription(body []byte) ([]proxyPoolCandidate, error) {
	text := strings.TrimSpace(strings.TrimPrefix(string(body), "\ufeff"))
	if text == "" {
		return nil, errors.New("parse failed: empty response")
	}
	if nodes, err := parseSubscriptionURIList(text); err == nil && len(nodes) > 0 {
		return nodes, nil
	}
	if decoded, err := decodeSubscriptionBase64(text); err == nil {
		decodedText := strings.TrimSpace(string(decoded))
		if nodes, err := parseSubscriptionURIList(decodedText); err == nil && len(nodes) > 0 {
			return nodes, nil
		}
		if nodes, err := parseSubscriptionClash(decoded); err == nil && len(nodes) > 0 {
			return nodes, nil
		}
	}
	if nodes, err := parseSubscriptionClash(body); err == nil && len(nodes) > 0 {
		return nodes, nil
	}
	return nil, errors.New("parse failed: unsupported format")
}

func parseSubscriptionURIList(text string) ([]proxyPoolCandidate, error) {
	out := []proxyPoolCandidate{}
	for _, line := range proxyPoolLines(text) {
		item, err := classifyProxyPoolLine(line)
		if err != nil || item.Kind != ProxyPoolDirect {
			continue
		}
		candidate, err := proxyCandidateFromPoolLine(item.Value)
		if err != nil {
			continue
		}
		out = append(out, candidate)
		if len(out) >= proxyPoolMaxCandidates {
			break
		}
	}
	if len(out) == 0 {
		return nil, errors.New("订阅中没有节点链接")
	}
	return out, nil
}

func parseSubscriptionClash(body []byte) ([]proxyPoolCandidate, error) {
	nodes, err := guard.ParseClash(body)
	if err != nil {
		return nil, err
	}
	out := make([]proxyPoolCandidate, 0, len(nodes))
	for i := range nodes {
		server := &nodes[i]
		// A plain Clash socks5 node can be used directly. TLS-wrapped socks5 and
		// every other protocol go through the mihomo/sing-box bridge.
		if server.Protocol == node.Socks && server.Config.TLSType == node.TLSNone {
			host := net.JoinHostPort(server.Host, strconv.Itoa(int(server.Port)))
			u := url.URL{Scheme: "socks5", Host: host}
			if server.Client.FixedUsername != "" || server.Client.FixedPassword != "" {
				u.User = url.UserPassword(server.Client.FixedUsername, server.Client.FixedPassword)
			}
			out = append(out, proxyCandidateFromURI(u.String(), "", nil))
		} else {
			input := externalInputFromServer(server)
			out = append(out, proxyCandidateFromInput(&input, ""))
		}
		if len(out) >= proxyPoolMaxCandidates {
			break
		}
	}
	if len(out) == 0 {
		return nil, errors.New("Clash 订阅中没有可用节点")
	}
	return out, nil
}

func decodeSubscriptionBase64(text string) ([]byte, error) {
	withoutSpace := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, text)
	return decodeBase64Any(withoutSpace)
}

func (s *ExternalNodes) proxyPoolCandidates(ctx context.Context, poolText string, allowPrivate, force bool) ([]proxyPoolCandidate, []string, error) {
	pool, err := ParseProxyPool(poolText)
	if err != nil {
		return nil, nil, err
	}
	out := []proxyPoolCandidate{}
	warnings := []string{}
	seen := map[string]struct{}{}
	add := func(candidates ...proxyPoolCandidate) {
		for _, candidate := range candidates {
			if len(out) >= proxyPoolMaxCandidates {
				return
			}
			if _, ok := seen[candidate.Key]; ok {
				continue
			}
			seen[candidate.Key] = struct{}{}
			out = append(out, candidate)
		}
	}
	for _, item := range pool.Items {
		if len(out) >= proxyPoolMaxCandidates {
			break
		}
		if item.Kind == ProxyPoolSubscription {
			nodes, err := s.resolveProxySubscription(ctx, item.Value, allowPrivate, force)
			if err != nil {
				warnings = append(warnings, "获取代理订阅失败："+maskProxyURI(item.Value)+"（"+proxySubscriptionErrorReason(err)+"）")
				continue
			}
			add(nodes...)
			continue
		}
		candidate, err := proxyCandidateFromPoolLine(item.Value)
		if err != nil {
			warnings = append(warnings, "跳过无效代理："+maskProxyURI(item.Value))
			continue
		}
		add(candidate)
	}
	return out, warnings, nil
}

func proxyCandidateFromPoolLine(line string) (proxyPoolCandidate, error) {
	if isNodeLinkProxy(line) {
		input, err := parseExternalLink(line)
		if err != nil {
			return proxyPoolCandidate{}, err
		}
		return proxyCandidateFromURI(line, "direct", &input), nil
	}
	if _, err := normalizeProxyAddress(line); err != nil {
		return proxyPoolCandidate{}, err
	}
	return proxyCandidateFromURI(line, "direct", nil), nil
}

func (s *ExternalNodes) invalidateProxySubscriptions(poolText string) {
	pool, err := ParseProxyPool(poolText)
	if err != nil || pool == nil {
		return
	}
	for _, item := range pool.Items {
		if item.Kind != ProxyPoolSubscription {
			continue
		}
		normalized, err := normalizeProxySubscriptionURL(item.Value)
		if err != nil {
			continue
		}
		s.proxySubMu.Lock()
		for key, entry := range s.proxySubCache {
			if entry.URL == normalized {
				delete(s.proxySubCache, key)
			}
		}
		s.proxySubMu.Unlock()
	}
}

func (s *ExternalNodes) proxyEndpoints(ctx context.Context, n *ExternalNode) ([]proxyPoolCandidate, []string, error) {
	return s.proxyPoolCandidates(ctx, n.ProxyURL, n.AllowPrivate, false)
}

func (s *ExternalNodes) withProxyPool(ctx context.Context, n *ExternalNode, fn func(context.Context, externalProxyEndpoint) error) error {
	if n == nil {
		return errors.New("外部节点不存在")
	}
	if strings.TrimSpace(n.ProxyURL) == "" {
		return fn(ctx, externalProxyEndpoint{AllowPrivateProxy: n.AllowPrivate})
	}
	candidates, warnings, err := s.proxyEndpoints(ctx, n)
	if err != nil {
		return err
	}
	if len(candidates) == 0 {
		if len(warnings) > 0 {
			return errors.New(strings.Join(warnings, "；"))
		}
		return errors.New("代理池为空或没有可用节点")
	}
	state := s.poolState(n.ID)
	tried := map[string]bool{}
	var lastErr error
	maxAttempts := min(len(candidates), proxyPoolMaxAttempts)
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if ctx.Err() != nil {
			lastErr = ctx.Err()
			break
		}
		now := s.proxyNow()
		idx, ok := state.chooseExcluding(candidates, now, tried)
		if !ok {
			break
		}
		candidate := candidates[idx]
		tried[candidate.Key] = true
		endpoint, acquireErr := s.acquireProxyCandidate(ctx, candidate, n.AllowPrivate)
		if acquireErr != nil {
			// Missing proxy cores make every node-link candidate fail. Avoid
			// burning all five attempts when no direct proxy could still work.
			if errors.Is(acquireErr, errNodeProxyCoreMissing) && !hasUntriedDirectCandidate(candidates, tried) {
				state.setActive(-1, "", len(candidates), state.healthyCount(candidates, s.proxyNow()))
				return acquireErr
			}
			if !errors.Is(acquireErr, errNodeProxyCoreMissing) && !isProxyRetryableError(acquireErr) {
				state.setActive(-1, "", len(candidates), state.healthyCount(candidates, s.proxyNow()))
				return sanitizeProxyPoolError(acquireErr, candidates)
			}
			state.markFailure(candidate.Key, now)
			lastErr = acquireErr
			continue
		}
		runErr := fn(ctx, endpoint)
		if runErr == nil {
			state.markSuccess(candidate.Key)
			state.setActive(idx, candidate.Label, len(candidates), state.healthyCount(candidates, s.proxyNow()))
			return nil
		}
		if !isProxyRetryableError(runErr) {
			state.setActive(-1, "", len(candidates), state.healthyCount(candidates, s.proxyNow()))
			return sanitizeProxyPoolError(runErr, candidates)
		}
		state.markFailure(candidate.Key, now)
		lastErr = runErr
	}
	if lastErr == nil {
		lastErr = errors.New("代理池中没有可用节点")
	}
	state.setActive(-1, "", len(candidates), state.healthyCount(candidates, s.proxyNow()))
	return sanitizeProxyPoolError(lastErr, candidates)
}

func (s *ExternalNodes) acquireProxyCandidate(ctx context.Context, candidate proxyPoolCandidate, allowPrivate bool) (externalProxyEndpoint, error) {
	if candidate.Input != nil {
		if err := ensureExternalHostPublic(ctx, candidate.Input.Host, allowPrivate); err != nil {
			return externalProxyEndpoint{}, err
		}
		local, err := defaultNodeProxyBridge.AcquireConfig(ctx, *candidate.Input)
		if err != nil {
			return externalProxyEndpoint{}, err
		}
		return externalProxyEndpoint{URL: local, AllowPrivateProxy: true, Candidate: candidate}, nil
	}
	if err := ensureProxyAddressAllowed(ctx, candidate.URI, allowPrivate); err != nil {
		return externalProxyEndpoint{}, err
	}
	return externalProxyEndpoint{URL: candidate.URI, AllowPrivateProxy: allowPrivate, Candidate: candidate}, nil
}

// isProxyRetryableError classifies errors that should move to the next node.
// Local proxy-core/config failures are deliberately not retried; everything
// else is treated as a network failure so a dead node never blocks the cycle.
func isProxyRetryableError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, errNodeProxyCoreMissing) || isExternalProbeConfigError(err) {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	return true
}

func sanitizeProxyPoolError(err error, candidates []proxyPoolCandidate) error {
	if err == nil {
		return nil
	}
	text := err.Error()
	replaced := false
	for _, candidate := range candidates {
		if candidate.URI != "" && candidate.URI != candidate.Label && strings.Contains(text, candidate.URI) {
			text = strings.ReplaceAll(text, candidate.URI, candidate.Label)
			replaced = true
		}
		if candidate.Source != "" && candidate.Source != "direct" && candidate.Source != candidate.SourceLabel &&
			strings.Contains(text, candidate.Source) {
			text = strings.ReplaceAll(text, candidate.Source, candidate.SourceLabel)
			replaced = true
		}
	}
	if !replaced {
		return err
	}
	return errors.New(text)
}

func (s *ExternalNodes) poolState(nodeID int64) *poolState {
	s.poolMu.Lock()
	defer s.poolMu.Unlock()
	if s.poolStates == nil {
		s.poolStates = map[int64]*poolState{}
	}
	state := s.poolStates[nodeID]
	if state == nil {
		state = &poolState{}
		s.poolStates[nodeID] = state
	}
	return state
}

func (s *ExternalNodes) forgetPoolState(nodeID int64) {
	s.poolMu.Lock()
	delete(s.poolStates, nodeID)
	s.poolMu.Unlock()
}

func (s *ExternalNodes) proxyStatus(nodeID int64) proxyPoolStatus {
	s.poolMu.Lock()
	state := s.poolStates[nodeID]
	s.poolMu.Unlock()
	if state == nil {
		return proxyPoolStatus{}
	}
	return state.status()
}

func (p *poolState) ensureLocked() {
	if p.cooldowns == nil {
		p.cooldowns = map[string]time.Time{}
	}
	if p.failures == nil {
		p.failures = map[string]int{}
	}
}

func (p *poolState) choose(candidates []proxyPoolCandidate, now time.Time) (int, bool) {
	return p.chooseExcluding(candidates, now, nil)
}

// chooseExcluding picks the next available candidate. When every candidate is
// cooling down it still picks the one whose cooldown ends first instead of
// leaving the pool stuck forever. Exclusive candidates already tried during the
// current operation are never picked twice.
func (p *poolState) chooseExcluding(candidates []proxyPoolCandidate, now time.Time, exclude map[string]bool) (int, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ensureLocked()
	n := len(candidates)
	if n == 0 {
		return -1, false
	}
	start := p.nextIdx % n
	if start < 0 {
		start = 0
	}
	for offset := 0; offset < n; offset++ {
		idx := (start + offset) % n
		candidate := candidates[idx]
		if exclude[candidate.Key] {
			continue
		}
		until, cooling := p.cooldowns[candidate.Key]
		if cooling && now.Before(until) {
			continue
		}
		if cooling {
			delete(p.cooldowns, candidate.Key)
		}
		p.nextIdx = (idx + 1) % n
		return idx, true
	}
	best := -1
	var earliest time.Time
	for offset := 0; offset < n; offset++ {
		idx := (start + offset) % n
		candidate := candidates[idx]
		if exclude[candidate.Key] {
			continue
		}
		until := p.cooldowns[candidate.Key]
		if best < 0 || until.Before(earliest) {
			best, earliest = idx, until
		}
	}
	if best < 0 {
		return -1, false
	}
	p.nextIdx = (best + 1) % n
	return best, true
}

func (p *poolState) markFailure(key string, now time.Time) time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ensureLocked()
	p.failures[key]++
	duration := proxyCooldownFirst
	switch {
	case p.failures[key] >= 3:
		duration = proxyCooldownMax
	case p.failures[key] >= 2:
		duration = proxyCooldownSecond
	}
	p.cooldowns[key] = now.Add(duration)
	return duration
}

func (p *poolState) markSuccess(key string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ensureLocked()
	delete(p.cooldowns, key)
	delete(p.failures, key)
}

func (p *poolState) healthyCount(candidates []proxyPoolCandidate, now time.Time) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ensureLocked()
	count := 0
	for _, candidate := range candidates {
		if until, ok := p.cooldowns[candidate.Key]; ok && now.Before(until) {
			continue
		}
		count++
	}
	return count
}

func (p *poolState) setActive(index int, label string, total, healthy int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.activeIndex = index
	p.activeLabel = label
	p.total = total
	p.healthy = healthy
}

func (p *poolState) status() proxyPoolStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	return proxyPoolStatus{
		ActiveIndex: p.activeIndex, ActiveLabel: p.activeLabel,
		Total: p.total, Healthy: p.healthy,
	}
}

// externalHTTPClientForProxy builds the DDNS/Cloudflare client for a selected
// pool endpoint. Redirects are not followed, matching the direct client used
// before the proxy pool existed.
func (s *ExternalNodes) externalHTTPClientForProxy(ctx context.Context, proxy externalProxyEndpoint, allowPrivateTarget bool) (*http.Client, error) {
	if strings.TrimSpace(proxy.URL) == "" {
		return externalHTTPClient(ctx, allowPrivateTarget), nil
	}
	client, err := newExternalProxyHTTPClient(ctx, proxy.URL, 10*time.Second, proxy.AllowPrivateProxy, allowPrivateTarget)
	if err != nil {
		return nil, err
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return client, nil
}

// MaskProxyURI is the exported form of maskProxyURI for callers outside this
// package. It removes credentials, subscription paths/tokens and node-link
// query strings.
func MaskProxyURI(raw string) string { return maskProxyURI(raw) }

// NormalizeProxyPool validates and canonicalizes a proxy pool string. Legacy
// single proxy/node links are returned unchanged.
func NormalizeProxyPool(raw string) (string, error) { return normalizeProxyPoolText(raw) }

func hasUntriedDirectCandidate(candidates []proxyPoolCandidate, tried map[string]bool) bool {
	for _, candidate := range candidates {
		if candidate.Input == nil && !tried[candidate.Key] {
			return true
		}
	}
	return false
}
