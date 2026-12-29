package guard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
	"unicode"

	"golang.org/x/net/dns/dnsmessage"

	"goboard/internal/node"
	"goboard/internal/store/db"
)

const (
	dohTimeout     = 3 * time.Second
	dohDefaultTTL  = 10 * time.Minute
	dohFailureTTL  = 30 * time.Second
	dohMaxResponse = 1 << 20
	dohMaxCache    = 4096
	dohMaxPending  = 512
	dohWarmWorkers = 4
	dohUserAgent   = "GoBoard-DoH/1.0"
)

type dohCacheEntry struct {
	ip      string
	expires time.Time
}

// normalizeDoHURL validates the admin-configured DoH endpoint. Only HTTPS is
// accepted; the request itself is made with the same SSRF-safe HTTP client as
// external subscriptions.
func normalizeDoHURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if len([]rune(raw)) > 255 || strings.ContainsFunc(raw, func(r rune) bool {
		return unicode.IsSpace(r) || node.Unprintable(r)
	}) {
		return "", errors.New("Proxy DNS Server (DoH) 不能包含空白或控制字符，且不能超过 255 个字符")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return "", errors.New("Proxy DNS Server (DoH) 必须是 https 网址且不能包含用户信息")
	}
	u.Host = strings.ToLower(u.Host)
	return u.String(), nil
}

func dohKey(endpoint, host string) string {
	return endpoint + "|" + strings.ToLower(strings.TrimSuffix(strings.Trim(strings.TrimSpace(host), "[]"), "."))
}

func (s *Service) dohCached(endpoint, host string) (string, bool) {
	key := dohKey(endpoint, host)
	now := s.now()
	s.dohMu.Lock()
	defer s.dohMu.Unlock()
	if entry, ok := s.dohCache[key]; ok {
		if now.Before(entry.expires) {
			return entry.ip, true
		}
		delete(s.dohCache, key)
	}
	if until, ok := s.dohFailures[key]; ok {
		if now.Before(until) {
			return "", false
		}
		delete(s.dohFailures, key)
	}
	return "", false
}

func (s *Service) markDoHFailure(key string, now time.Time) {
	s.dohMu.Lock()
	defer s.dohMu.Unlock()
	if len(s.dohFailures) >= dohMaxCache {
		s.dohFailures = map[string]time.Time{}
	}
	s.dohFailures[key] = now.Add(dohFailureTTL)
}

func (s *Service) storeDoH(key, ip string, now time.Time) {
	s.dohMu.Lock()
	defer s.dohMu.Unlock()
	if len(s.dohCache) >= dohMaxCache {
		for k, v := range s.dohCache {
			if !now.Before(v.expires) {
				delete(s.dohCache, k)
			}
		}
		if len(s.dohCache) >= dohMaxCache {
			s.dohCache = map[string]dohCacheEntry{}
		}
	}
	s.dohCache[key] = dohCacheEntry{ip: ip, expires: now.Add(dohDefaultTTL)}
	delete(s.dohFailures, key)
}

// warmDoH resolves a node hostname in the background. Subscription requests
// only read the cache and never wait for a network DoH request.
func (s *Service) warmDoH(endpoint, host string) {
	if strings.TrimSpace(endpoint) == "" {
		return
	}
	host = strings.Trim(strings.TrimSpace(host), "[]")
	if host == "" {
		return
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return
	}
	if _, ok := s.dohCached(endpoint, host); ok {
		return
	}
	key := dohKey(endpoint, host)
	now := s.now()
	s.dohMu.Lock()
	if until, ok := s.dohFailures[key]; ok && now.Before(until) {
		s.dohMu.Unlock()
		return
	}
	if s.dohPending[key] || len(s.dohPending) >= dohMaxPending {
		s.dohMu.Unlock()
		return
	}
	s.dohPending[key] = true
	s.dohMu.Unlock()
	select {
	case s.dohSem <- struct{}{}:
	default:
		s.dohMu.Lock()
		delete(s.dohPending, key)
		s.dohMu.Unlock()
		return
	}
	go func() {
		defer func() {
			_ = recover()
			<-s.dohSem
			s.dohMu.Lock()
			delete(s.dohPending, key)
			s.dohMu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), dohTimeout)
		defer cancel()
		ip, ok := s.lookupDoH(ctx, endpoint, host)
		if ok {
			s.storeDoH(key, ip, s.now())
		} else {
			s.markDoHFailure(key, s.now())
		}
	}()
}

func (s *Service) lookupDoH(ctx context.Context, endpoint, host string) (string, bool) {
	endpoint, err := normalizeDoHURL(endpoint)
	if err != nil || s.client == nil {
		return "", false
	}
	base, err := url.Parse(endpoint)
	if err != nil {
		return "", false
	}
	if ip, ok, fallback := s.lookupDoHJSON(ctx, base, host); ok {
		return ip, true
	} else if fallback {
		return s.lookupDoHWire(ctx, base, host)
	}
	return "", false
}

func (s *Service) lookupDoHJSON(ctx context.Context, base *url.URL, host string) (string, bool, bool) {
	u := *base
	q := u.Query()
	q.Set("name", host)
	q.Set("type", "A")
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", false, false
	}
	req.Header.Set("Accept", "application/dns-json")
	req.Header.Set("User-Agent", dohUserAgent)
	resp, err := s.client.Do(req)
	if err != nil {
		return "", false, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, dohMaxResponse+1))
		_ = body
		switch resp.StatusCode {
		case http.StatusBadRequest, http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusUnsupportedMediaType:
			return "", false, true
		}
		return "", false, false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, dohMaxResponse+1))
	if err != nil || len(body) > dohMaxResponse {
		return "", false, false
	}
	var out struct {
		Status int `json:"Status"`
		Answer []struct {
			Type int    `json:"type"`
			Data string `json:"data"`
		} `json:"Answer"`
	}
	if err := jsonUnmarshal(body, &out); err != nil || out.Status != 0 {
		return "", false, false
	}
	for _, answer := range out.Answer {
		if answer.Type != 1 {
			continue
		}
		if ip := net.ParseIP(strings.TrimSpace(answer.Data)); ip != nil && ip.To4() != nil {
			return ip.To4().String(), true, false
		}
	}
	return "", false, false
}

func (s *Service) lookupDoHWire(ctx context.Context, base *url.URL, host string) (string, bool) {
	name, err := dnsmessage.NewName(strings.TrimSuffix(host, ".") + ".")
	if err != nil {
		return "", false
	}
	var msg dnsmessage.Message
	msg.Header.RecursionDesired = true
	msg.Questions = []dnsmessage.Question{{Name: name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}}
	query, err := msg.Pack()
	if err != nil {
		return "", false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base.String(), bytes.NewReader(query))
	if err != nil {
		return "", false
	}
	req.Header.Set("Content-Type", "application/dns-message")
	req.Header.Set("Accept", "application/dns-message")
	req.Header.Set("User-Agent", dohUserAgent)
	resp, err := s.client.Do(req)
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, dohMaxResponse+1))
	if err != nil || len(body) > dohMaxResponse {
		return "", false
	}
	var out dnsmessage.Message
	if err := out.Unpack(body); err != nil {
		return "", false
	}
	for _, answer := range out.Answers {
		if a, ok := answer.Body.(*dnsmessage.AResource); ok {
			return netip.AddrFrom4(a.A).String(), true
		}
	}
	return "", false
}

// applyDoH rewrites a node's connection address from the in-memory DoH cache
// and warms the cache on a miss. It never blocks a subscription request.
func (s *Service) applyDoH(server *db.Server, endpoint string) {
	if server == nil || endpoint == "" {
		return
	}
	host := strings.Trim(strings.TrimSpace(server.Host), "[]")
	if host == "" {
		return
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return
	}
	if ip, ok := s.dohCached(endpoint, host); ok {
		rewriteHost(server, host, ip)
		return
	}
	s.warmDoH(endpoint, host)
}

func (s *Service) warmNodesDoH(nodes []db.Server, endpoint string) {
	if endpoint == "" {
		return
	}
	for i := range nodes {
		s.warmDoH(endpoint, nodes[i].Host)
	}
}

// jsonUnmarshal is a small indirection for tests and keeps encoding/json out of
// the resolver's public surface.
func jsonUnmarshal(body []byte, out any) error {
	return json.Unmarshal(body, out)
}
