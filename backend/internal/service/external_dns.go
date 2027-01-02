package service

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"goboard/internal/publicnet"
)

const (
	// externalHostResolveTimeout bounds one host validation. The system lookup
	// has its own shorter timeout so a broken /etc/resolv.conf cannot consume the
	// whole budget before the public DNS/DoH fallbacks are tried.
	externalHostResolveTimeout         = 5 * time.Second
	externalHostSystemLookupTimeout    = 2 * time.Second
	externalHostFallbackResolveTimeout = 3 * time.Second
)

var (
	errExternalHostUnresolved = errors.New("无法解析目标域名")

	// Replaceable in tests so fallback behavior can be exercised without
	// depending on the test machine's resolver or public network.
	externalSystemHostLookup = func(ctx context.Context, host string) ([]netip.Addr, error) {
		return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	}
	externalHostUDPQuery = lookupExternalHostUDP
	// Set lazily (or by tests) to avoid an initialization cycle through the DoH
	// client, which itself validates its endpoint with the host guard.
	externalHostDoHQuery func(context.Context, string, string) ([]netip.Addr, error)
)

// Public fallback resolvers used when the VPS system resolver cannot resolve a
// node domain. They are intentionally independent from the temporary mihomo /
// sing-box DNS blocks, which serve the same purpose inside the proxy core.
var (
	externalPublicDNSHosts = []string{
		"223.5.5.5:53",
		"119.29.29.29:53",
		"1.1.1.1:53",
		"8.8.8.8:53",
	}
	externalPublicDoHEndpoints = []string{
		"https://223.5.5.5/dns-query",
		"https://1.1.1.1/dns-query",
		"https://dns.alidns.com/dns-query",
	}
)

// lookupExternalHostPublicAddresses resolves host with the system resolver
// first and then public DNS-over-UDP / DNS-over-HTTPS in parallel. A host whose
// only answers are loopback/private/reserved is rejected, preserving the SSRF
// guard even when the system resolver is broken.
func lookupExternalHostPublicAddresses(ctx context.Context, host string) ([]netip.Addr, error) {
	privateSeen := false
	sysCtx, cancel := context.WithTimeout(ctx, externalHostSystemLookupTimeout)
	addrs, err := externalSystemHostLookup(sysCtx, host)
	cancel()
	if err == nil && len(addrs) > 0 {
		public, private := classifyExternalHostAddresses(addrs)
		if public && private {
			return nil, publicnet.ErrPrivate
		}
		if public {
			return addrs, nil
		}
		// A private-only system answer may be a fake-IP/split-horizon result;
		// still try the public resolvers before rejecting the host.
		privateSeen = private
	}

	resolverCount := len(externalPublicDNSHosts) + len(externalPublicDoHEndpoints)
	if resolverCount == 0 {
		if err != nil {
			return nil, err
		}
		return nil, errExternalHostUnresolved
	}

	fallbackCtx, cancelFallback := context.WithTimeout(ctx, externalHostFallbackResolveTimeout)
	defer cancelFallback()
	type lookupResult struct {
		addrs []netip.Addr
		err   error
	}
	results := make(chan lookupResult, resolverCount)
	udpQuery := externalHostUDPQuery
	dohQuery := externalHostDoHQuery
	if dohQuery == nil {
		dohQuery = lookupExternalHostDoH
	}
	for _, server := range externalPublicDNSHosts {
		server := server
		go func() {
			found, queryErr := udpQuery(fallbackCtx, server, host)
			results <- lookupResult{addrs: found, err: queryErr}
		}()
	}
	for _, endpoint := range externalPublicDoHEndpoints {
		endpoint := endpoint
		go func() {
			found, queryErr := dohQuery(fallbackCtx, endpoint, host)
			results <- lookupResult{addrs: found, err: queryErr}
		}()
	}

	for i := 0; i < resolverCount; i++ {
		var result lookupResult
		select {
		case result = <-results:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		if result.err != nil {
			continue
		}
		public, private := classifyExternalHostAddresses(result.addrs)
		if public && private {
			return nil, publicnet.ErrPrivate
		}
		if public {
			return result.addrs, nil
		}
		if private {
			privateSeen = true
		}
	}
	if privateSeen {
		return nil, publicnet.ErrPrivate
	}
	return nil, errExternalHostUnresolved
}

func classifyExternalHostAddresses(addrs []netip.Addr) (public, private bool) {
	for _, addr := range addrs {
		addr = addr.Unmap().WithZone("")
		if !addr.IsValid() {
			continue
		}
		if publicnet.Allowed(addr) {
			public = true
		} else {
			private = true
		}
	}
	return public, private
}

// lookupExternalHostUDP performs a raw DNS query against a public recursive
// resolver. It does not read /etc/resolv.conf, so it works even when the VPS
// system resolver is missing or misconfigured.
func lookupExternalHostUDP(ctx context.Context, server, host string) ([]netip.Addr, error) {
	v4, err4 := queryExternalHostUDP(ctx, server, host, dnsmessage.TypeA)
	if err4 == nil && len(v4) > 0 {
		return v4, nil
	}
	v6, err6 := queryExternalHostUDP(ctx, server, host, dnsmessage.TypeAAAA)
	if err6 == nil && len(v6) > 0 {
		return v6, nil
	}
	if err4 != nil {
		return nil, err4
	}
	if err6 != nil {
		return nil, err6
	}
	return nil, errors.New("DNS 没有返回地址")
}

func queryExternalHostUDP(ctx context.Context, server, host string, qtype dnsmessage.Type) ([]netip.Addr, error) {
	name, err := dnsmessage.NewName(strings.TrimSuffix(host, ".") + ".")
	if err != nil {
		return nil, errors.New("域名无效")
	}
	var query dnsmessage.Message
	query.Header.RecursionDesired = true
	query.Questions = []dnsmessage.Question{{Name: name, Type: qtype, Class: dnsmessage.ClassINET}}
	raw, err := query.Pack()
	if err != nil {
		return nil, errors.New("DNS 查询构造失败")
	}
	dialer := net.Dialer{Timeout: externalHostFallbackResolveTimeout}
	conn, err := dialer.DialContext(ctx, "udp", server)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	deadline := time.Now().Add(externalHostFallbackResolveTimeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	_ = conn.SetDeadline(deadline)
	if _, err := conn.Write(raw); err != nil {
		return nil, err
	}
	buf := make([]byte, 4096)
	n, err := conn.Read(buf)
	if err != nil {
		return nil, err
	}
	var response dnsmessage.Message
	if err := response.Unpack(buf[:n]); err != nil {
		return nil, errors.New("DNS 响应解析失败")
	}
	addrs := make([]netip.Addr, 0, len(response.Answers))
	for _, answer := range response.Answers {
		switch body := answer.Body.(type) {
		case *dnsmessage.AResource:
			if qtype == dnsmessage.TypeA {
				addrs = append(addrs, netip.AddrFrom4(body.A))
			}
		case *dnsmessage.AAAAResource:
			if qtype == dnsmessage.TypeAAAA {
				addrs = append(addrs, netip.AddrFrom16(body.AAAA))
			}
		}
	}
	if len(addrs) == 0 {
		return nil, errors.New("没有匹配的记录")
	}
	return addrs, nil
}

func lookupExternalHostDoH(ctx context.Context, endpoint, host string) ([]netip.Addr, error) {
	var lastErr error
	for _, qtype := range []uint16{1, 28} {
		ips, err := lookupExternalDoH(ctx, endpoint, "", host, qtype, false)
		if err != nil {
			lastErr = err
			continue
		}
		addrs := make([]netip.Addr, 0, len(ips))
		for _, ip := range ips {
			addr, parseErr := netip.ParseAddr(strings.TrimSpace(ip))
			if parseErr == nil {
				addrs = append(addrs, addr)
			}
		}
		if len(addrs) > 0 {
			return addrs, nil
		}
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.New("DoH 没有返回地址")
}
