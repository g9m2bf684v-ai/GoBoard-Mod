package guard

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sync/singleflight"

	"goboard/internal/publicnet"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

const (
	defaultFetchUA         = "ClashforWindows/0.20.39 clash.meta/v1.18.0"
	maxFetchBytes          = 5 << 20
	maxCacheItems          = 64
	maxExternalClashNodes  = 500
	maxExternalClashCached = 5000
	fetchFailureBase       = 30 * time.Second
	fetchFailureMax        = 2 * time.Minute
)

// Service owns the in-memory external Clash cache and merges/filters nodes per
// subscription request. No Redis is used.
type Service struct {
	store *store.Store
	now   func() time.Time

	mu       sync.Mutex
	cache    map[string]cacheEntry
	failures map[string]cacheFailure
	fetch    singleflight.Group

	client  *http.Client
	resolve func(context.Context, string) ([]netip.Addr, error)

	dohMu       sync.Mutex
	dohCache    map[string]dohCacheEntry
	dohFailures map[string]time.Time
	dohPending  map[string]bool
	dohSem      chan struct{}
}

type cacheEntry struct {
	nodes  []db.Server
	expiry time.Time
	stored time.Time
}

type cacheFailure struct {
	attempts int
	until    time.Time
}

func New(s *store.Store) *Service {
	return newService(s, func(ctx context.Context, host string) ([]netip.Addr, error) {
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		out := make([]netip.Addr, 0, len(ips))
		for _, ip := range ips {
			if addr, ok := netip.AddrFromSlice(ip.IP); ok {
				out = append(out, addr.Unmap())
			}
		}
		return out, nil
	})
}

func newService(s *store.Store, resolve func(context.Context, string) ([]netip.Addr, error)) *Service {
	svc := &Service{
		store: s, now: time.Now, cache: map[string]cacheEntry{}, failures: map[string]cacheFailure{},
		dohCache: map[string]dohCacheEntry{}, dohFailures: map[string]time.Time{},
		dohPending: map[string]bool{}, dohSem: make(chan struct{}, dohWarmWorkers),
		resolve: resolve,
	}
	svc.client = safeHTTPClient(svc.resolve)
	return svc
}

// newForTest uses a fixed public resolver so package tests never hit real DNS.
func newForTest(s *store.Store) *Service {
	return newService(s, func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
	})
}

func safeHTTPClient(resolve func(context.Context, string) ([]netip.Addr, error)) *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		addr, err := netip.ParseAddr(host)
		if err != nil || blockedIP(addr.Unmap()) {
			return errors.New("禁止访问内网或保留地址")
		}
		return nil
	}}
	return &http.Client{
		Timeout:   12 * time.Second,
		Transport: &http.Transport{Proxy: nil, DialContext: dialer.DialContext},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("重定向次数过多")
			}
			if (req.URL.Scheme != "http" && req.URL.Scheme != "https") || req.URL.User != nil {
				return errors.New("不支持的重定向协议")
			}
			ctx := req.Context()
			ips, err := resolve(ctx, req.URL.Hostname())
			if err != nil || len(ips) == 0 {
				return errors.New("重定向目标无法解析")
			}
			for _, ip := range ips {
				if blockedIP(ip.Unmap()) {
					return errors.New("禁止访问内网或保留地址")
				}
			}
			return nil
		},
	}
}

// blockedIP delegates to the shared policy used by every outbound subsystem,
// including IPv4-mapped addresses and NAT64 prefixes.
func blockedIP(ip netip.Addr) bool {
	return !publicnet.Allowed(ip)
}

// TestClash fetches a rule's URL and returns the parsed node names. It is used by the
// admin UI's "test" action and by tests; it may use the in-memory cache.
func (s *Service) TestClash(ctx context.Context, rule ExternalClashRule) (int, []string, error) {
	nodes, err := s.fetchClash(ctx, rule)
	if err != nil {
		return 0, nil, err
	}
	names := make([]string, 0, len(nodes))
	for _, n := range nodes {
		names = append(names, n.Name)
	}
	return len(nodes), names, nil
}

// ClearCache clears all fetched external node data. It is called by the admin
// refresh-cache action; cache entries also expire on their configured TTL.
func (s *Service) ClearCache() {
	s.mu.Lock()
	s.cache = map[string]cacheEntry{}
	s.failures = map[string]cacheFailure{}
	s.mu.Unlock()
}

func (s *Service) cachedEntry(key string) (cacheEntry, bool) {
	s.mu.Lock()
	entry, ok := s.cache[key]
	s.mu.Unlock()
	return entry, ok
}

func (s *Service) fetchBackoffActive(key string, now time.Time) bool {
	s.mu.Lock()
	failure, ok := s.failures[key]
	s.mu.Unlock()
	return ok && now.Before(failure.until)
}

func (s *Service) recordFetchFailure(key string, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	failure := s.failures[key]
	failure.attempts++
	delay := fetchFailureBase
	for i := 1; i < failure.attempts && delay < fetchFailureMax; i++ {
		delay *= 2
	}
	if delay > fetchFailureMax {
		delay = fetchFailureMax
	}
	failure.until = now.Add(delay)
	s.failures[key] = failure
}

func (s *Service) clearFetchFailure(key string) {
	s.mu.Lock()
	delete(s.failures, key)
	s.mu.Unlock()
}

func (s *Service) fetchClash(ctx context.Context, rule ExternalClashRule) ([]db.Server, error) {
	rawURL := strings.TrimSpace(rule.URL)
	if rawURL == "" {
		return nil, errors.New("外部 Clash 地址为空")
	}
	fetchUA := strings.TrimSpace(rule.FetchUA)
	if fetchUA == "" {
		fetchUA = defaultFetchUA
	}
	doh, err := normalizeDoHURL(rule.ProxyDNSServer)
	if err != nil {
		return nil, err
	}
	key := cacheKey(rawURL, fetchUA)
	if entry, ok := s.cachedEntry(key); ok && s.now().Before(entry.expiry) {
		s.warmNodesDoH(entry.nodes, doh)
		return cloneServers(entry.nodes), nil
	}
	if s.fetchBackoffActive(key, s.now()) {
		if entry, ok := s.cachedEntry(key); ok {
			s.warmNodesDoH(entry.nodes, doh)
			return cloneServers(entry.nodes), nil
		}
		return nil, errors.New("外部 Clash 源暂时不可用，请稍后重试")
	}
	value, err, _ := s.fetch.Do(key, func() (any, error) {
		return s.refreshClash(ctx, key, rawURL, fetchUA, doh, rule.CacheMinutes)
	})
	if err != nil {
		return nil, err
	}
	return value.([]db.Server), nil
}

func (s *Service) refreshClash(ctx context.Context, key, rawURL, fetchUA, doh string, cacheMinutes int32) ([]db.Server, error) {
	now := s.now()
	if entry, ok := s.cachedEntry(key); ok && now.Before(entry.expiry) {
		s.warmNodesDoH(entry.nodes, doh)
		return cloneServers(entry.nodes), nil
	}
	if s.fetchBackoffActive(key, now) {
		if entry, ok := s.cachedEntry(key); ok {
			s.warmNodesDoH(entry.nodes, doh)
			return cloneServers(entry.nodes), nil
		}
		return nil, errors.New("外部 Clash 源暂时不可用，请稍后重试")
	}
	nodes, err := s.fetchAndParse(ctx, rawURL, fetchUA)
	if err != nil {
		s.recordFetchFailure(key, s.now())
		if entry, ok := s.cachedEntry(key); ok {
			host := ""
			if u, parseErr := url.Parse(rawURL); parseErr == nil {
				host = u.Host
			}
			slog.WarnContext(ctx, "刷新外部 Clash 失败，使用旧缓存", "host", host, "err", err)
			s.warmNodesDoH(entry.nodes, doh)
			return cloneServers(entry.nodes), nil
		}
		return nil, err
	}
	s.clearFetchFailure(key)
	s.warmNodesDoH(nodes, doh)
	ttl := time.Duration(cacheMinutes) * time.Minute
	if ttl <= 0 {
		ttl = 30 * time.Minute
	}
	s.mu.Lock()
	// Bounded cache: when full, remove expired entries then the oldest.
	if len(s.cache) >= maxCacheItems {
		for k, v := range s.cache {
			if !now.Before(v.expiry) {
				delete(s.cache, k)
			}
		}
		if len(s.cache) >= maxCacheItems {
			var oldestKey string
			var oldest time.Time
			for k, v := range s.cache {
				if oldestKey == "" || v.stored.Before(oldest) {
					oldestKey, oldest = k, v.stored
				}
			}
			delete(s.cache, oldestKey)
		}
	}
	s.cache[key] = cacheEntry{nodes: cloneServers(nodes), expiry: now.Add(ttl), stored: now}
	s.mu.Unlock()
	return cloneServers(nodes), nil
}

func cacheKey(rawURL, fetchUA string) string {
	sum := sha256.Sum256([]byte(rawURL + "|" + fetchUA))
	return hex.EncodeToString(sum[:])
}

func cloneServers(in []db.Server) []db.Server {
	out := make([]db.Server, len(in))
	copy(out, in)
	return out
}

func (s *Service) fetchAndParse(ctx context.Context, rawURL, fetchUA string) ([]db.Server, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return nil, errors.New("不支持的订阅链接")
	}
	if s.resolve != nil {
		ips, err := s.resolve(ctx, u.Hostname())
		if err != nil || len(ips) == 0 {
			return nil, errors.New("无法解析域名")
		}
		for _, ip := range ips {
			if blockedIP(ip.Unmap()) {
				return nil, errors.New("禁止访问内网或保留地址")
			}
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", fetchUA)
	req.Header.Set("Accept", "application/yaml, text/yaml, text/plain, */*")
	resp, err := s.client.Do(req)
	if err != nil {
		// A url.Error embeds the complete URL, including any query token.
		var urlErr *url.Error
		if errors.As(err, &urlErr) && urlErr.Err != nil {
			err = urlErr.Err
		}
		return nil, fmt.Errorf("外部订阅请求失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP 请求失败，状态码: %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxFetchBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxFetchBytes {
		return nil, errors.New("外部订阅内容过大，超过 5MB 限制")
	}
	nodes, err := ParseClash(body)
	if err != nil {
		return nil, err
	}
	if len(nodes) > maxExternalClashCached {
		nodes = nodes[:maxExternalClashCached]
	}
	return nodes, nil
}

// Merge combines internal servers with matching external Clash nodes and applies the
// node UA whitelist to the complete merged list. The cache, source filters and node
// whitelist are all independent of the target user's subscription.
func (s *Service) Merge(ctx context.Context, cfg Settings, user *db.User, servers []db.Server, ua string) []db.Server {
	if s == nil || user == nil {
		return servers
	}
	return applyNodeWhitelist(s.MergeExternalClash(ctx, cfg, user, servers, ua), cfg.NodeWhitelistRules, ua)
}

// MergeExternalClash merges matching external Clash subscriptions into the
// server list. Node UA whitelist filtering is intentionally separate so the
// subscription pipeline can insert v2_server_external nodes before applying it.
func (s *Service) MergeExternalClash(ctx context.Context, cfg Settings, user *db.User, servers []db.Server, ua string) []db.Server {
	if s == nil || user == nil {
		return servers
	}
	out := append([]db.Server(nil), servers...)
	if cfg.ExternalClashEnabled && len(cfg.ExternalClashRules) > 0 {
		seen := make(map[string]bool, len(out))
		for _, server := range out {
			seen[server.Name] = true
		}
		needGroup, needPub := false, false
		for _, r := range cfg.ExternalClashRules {
			if !r.Enabled || strings.TrimSpace(r.URL) == "" {
				continue
			}
			if r.TargetType == "group" {
				needGroup = true
			}
			if r.TargetType == "user" {
				needPub = true
			}
		}
		groupID, pubID := s.targetInfo(ctx, user, needGroup, needPub)
		added := 0
	rulesLoop:
		for i := range cfg.ExternalClashRules {
			if added >= maxExternalClashNodes {
				break
			}
			rule := cfg.ExternalClashRules[i]
			if !rule.Enabled || strings.TrimSpace(rule.URL) == "" || !ruleMatches(rule, user, groupID, pubID) {
				continue
			}
			keywords, restricted := sourceUAKeywords(rule, cfg.NodeWhitelistRules)
			if restricted && !uaContainsAny(ua, keywords) {
				continue
			}
			nodes, err := s.fetchClash(ctx, rule)
			if err != nil {
				slog.WarnContext(ctx, "拉取外部 Clash 节点失败", "rule", rule.Name, "err", err)
				continue
			}
			var re *regexp.Regexp
			if rule.FilterRegex != "" {
				re, _ = regexp.Compile(rule.FilterRegex)
			}
			doh, err := normalizeDoHURL(rule.ProxyDNSServer)
			if err != nil {
				slog.WarnContext(ctx, "外部 Clash DoH 配置无效", "rule", rule.Name, "err", err)
				continue
			}
			for _, n := range nodes {
				name := n.Name
				if rule.Prefix != "" {
					name = rule.Prefix + " " + name
				}
				if seen[name] {
					continue
				}
				if re != nil && re.MatchString(name) {
					continue
				}
				seen[name] = true
				n.Name = name
				n.ID = externalServerID(rule.URL, name)
				s.applyDoH(&n, doh)
				out = append(out, n)
				added++
				if added >= maxExternalClashNodes {
					break rulesLoop
				}
			}
		}
	}
	return out
}

// ApplyNodeWhitelist filters merged servers by the node UA whitelist.
func ApplyNodeWhitelist(servers []db.Server, rules []NodeWhitelistRule, ua string) []db.Server {
	return applyNodeWhitelist(servers, rules, ua)
}

func (s *Service) targetInfo(ctx context.Context, user *db.User, needGroup, needPub bool) (groupID, pubID int64) {
	if s.store == nil || s.store.DB == nil {
		return 0, 0
	}
	if needGroup && user.PlanID != nil {
		var g sql.NullInt64
		if err := s.store.DB.QueryRowContext(ctx, `SELECT group_id FROM plan WHERE id = ?`, *user.PlanID).Scan(&g); err == nil && g.Valid {
			groupID = g.Int64
		}
	}
	if needPub {
		var p sql.NullInt64
		if err := s.store.DB.QueryRowContext(ctx, `SELECT pubid FROM user WHERE id = ?`, user.ID).Scan(&p); err == nil && p.Valid {
			pubID = p.Int64
		}
	}
	return groupID, pubID
}

func ruleMatches(rule ExternalClashRule, user *db.User, groupID, pubID int64) bool {
	switch rule.TargetType {
	case "", "all":
		return true
	case "plan":
		return user.PlanID != nil && contains(rule.TargetPlans, *user.PlanID)
	case "user":
		for _, v := range rule.TargetUsers {
			v = strings.TrimSpace(v)
			if v == fmt.Sprint(user.ID) || v == fmt.Sprint(pubID) || strings.EqualFold(v, user.Email) {
				return true
			}
		}
		return false
	case "group":
		return groupID > 0 && contains(rule.TargetGroups, groupID)
	default:
		return false
	}
}

func contains(list []int64, v int64) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func sourceUAKeywords(rule ExternalClashRule, whitelist []NodeWhitelistRule) ([]string, bool) {
	keywords := append([]string{}, rule.UAWhitelist...)
	if len(rule.UARuleIDs) > 0 {
		byID := make(map[int64]string, len(whitelist))
		for _, r := range whitelist {
			byID[r.ID] = r.UA
		}
		for _, id := range rule.UARuleIDs {
			if kw := strings.TrimSpace(byID[id]); kw != "" {
				keywords = append(keywords, kw)
			}
		}
	}
	restricted := len(rule.UAWhitelist) > 0 || len(rule.UARuleIDs) > 0
	return uniqueNonEmpty(keywords), restricted
}

func uniqueNonEmpty(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" || seen[strings.ToLower(v)] {
			continue
		}
		seen[strings.ToLower(v)] = true
		out = append(out, v)
	}
	return out
}

func uaContainsAny(ua string, keywords []string) bool {
	lower := strings.ToLower(ua)
	for _, kw := range keywords {
		if kw != "" && strings.Contains(lower, strings.ToLower(kw)) {
			return true
		}
	}
	return false
}

func applyNodeWhitelist(servers []db.Server, rules []NodeWhitelistRule, ua string) []db.Server {
	if len(servers) == 0 || len(rules) == 0 {
		return servers
	}
	all := []string{}
	specific := map[string][]string{}
	for _, r := range rules {
		kw := strings.TrimSpace(r.UA)
		if kw == "" {
			continue
		}
		if r.AllNodes {
			all = append(all, kw)
			continue
		}
		for _, n := range r.Nodes {
			key := fmt.Sprintf("%s:%d", n.Type, n.ID)
			specific[key] = append(specific[key], kw)
		}
	}
	if len(all) == 0 && len(specific) == 0 {
		return servers
	}
	out := make([]db.Server, 0, len(servers))
	for _, s := range servers {
		key := fmt.Sprintf("%s:%d", s.Protocol, s.ID)
		if s.ID < 0 {
			key = fmt.Sprintf("external:%d", -s.ID)
		}
		keywords := append(append([]string{}, all...), specific[key]...)
		if len(keywords) == 0 {
			if len(all) == 0 {
				out = append(out, s)
			}
			continue
		}
		if uaContainsAny(ua, keywords) {
			out = append(out, s)
		}
	}
	return out
}

func externalServerID(rawURL, name string) int64 {
	sum := sha256.Sum256([]byte(rawURL + "\x00" + name))
	v := int64(sum[0])<<24 | int64(sum[1])<<16 | int64(sum[2])<<8 | int64(sum[3])
	if v == 0 {
		v = 1
	}
	if v > 0 {
		v = -v
	}
	return v
}
