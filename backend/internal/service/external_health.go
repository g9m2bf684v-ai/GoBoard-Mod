package service

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os/exec"
	"strings"
	"sync"
	"time"

	"goboard/internal/publicnet"
)

// externalProbeConfigError marks failures caused by missing proxy cores or an
// unsupported runtime configuration. They must not count as node failures or
// trigger a DDNS IP change.
type externalProbeConfigError struct{ err error }

func (e *externalProbeConfigError) Error() string {
	if e == nil || e.err == nil {
		return "代理核心配置异常"
	}
	return e.err.Error()
}

func (e *externalProbeConfigError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.err
}

func newExternalProbeConfigError(err error) error {
	if err == nil {
		return nil
	}
	return &externalProbeConfigError{err: err}
}

func isExternalProbeConfigError(err error) bool {
	var target *externalProbeConfigError
	return errors.As(err, &target)
}

func runExternalPing(ctx context.Context, path string, args []string, timeout time.Duration) (string, error, bool) {
	pctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(pctx, path, args...)
	raw, err := cmd.CombinedOutput()
	return string(raw), err, pctx.Err() == context.DeadlineExceeded
}

func pingPermissionError(text string) bool {
	lower := strings.ToLower(text)
	for _, needle := range []string{
		"operation not permitted", "permission denied", "not permitted", "cap_net_raw",
		"raw socket", "socket: operation not permitted",
	} {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
}

func pingOptionUnsupported(text string) bool {
	lower := strings.ToLower(text)
	for _, needle := range []string{"invalid option", "unknown option", "unrecognized option", "usage:"} {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
}

// probeExternalICMP pings the node's current address. If the host/container
// cannot use raw ICMP (missing ping or missing CAP_NET_RAW), it falls back to
// a TCP connect so the node is not falsely marked offline.
func probeExternalICMP(ctx context.Context, host string, port int32, allowPrivate bool, timeout time.Duration) error {
	host = strings.Trim(strings.TrimSpace(host), "[]")
	if host == "" {
		return errors.New("健康检查失败：节点地址为空")
	}
	ip := net.ParseIP(host)
	if ip == nil {
		addrs, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
		if err != nil || len(addrs) == 0 {
			if port > 0 {
				return probeExternalTCP(ctx, host, port, allowPrivate, timeout)
			}
			return fmt.Errorf("健康检查失败：无法解析节点地址 %s", host)
		}
		for _, addr := range addrs {
			if addr.To4() != nil {
				ip = addr
				break
			}
		}
		if ip == nil {
			ip = addrs[0]
		}
	}
	if !allowPrivate {
		if addr, ok := netip.AddrFromSlice(ip); ok && !publicnet.Allowed(addr.Unmap()) {
			return publicnet.ErrPrivate
		}
	}
	ping, err := exec.LookPath("ping")
	if err != nil {
		if port > 0 {
			return probeExternalTCP(ctx, host, port, allowPrivate, timeout)
		}
		return errors.New("健康检查失败：未找到 ping 命令")
	}
	args := []string{"-n", "-c", "1", ip.String()}
	isV6 := ip.To4() == nil
	if isV6 {
		args = append([]string{"-6"}, args...)
	}
	out, err, timedOut := runExternalPing(ctx, ping, args, timeout)
	if err == nil {
		return nil
	}
	if timedOut {
		return errors.New("健康检查失败：ICMP Ping 超时")
	}
	lower := strings.ToLower(out + " " + err.Error())
	if pingPermissionError(lower) {
		// No raw socket permission: use TCP as a transparent fallback.
		if port > 0 {
			return probeExternalTCP(ctx, host, port, allowPrivate, timeout)
		}
		return errors.New("健康检查失败：ICMP Ping 权限不足")
	}
	if isV6 && pingOptionUnsupported(lower) {
		if ping6, err6 := exec.LookPath("ping6"); err6 == nil {
			out, err, timedOut = runExternalPing(ctx, ping6, []string{"-n", "-c", "1", ip.String()}, timeout)
			if err == nil {
				return nil
			}
			if timedOut {
				return errors.New("健康检查失败：ICMP Ping 超时")
			}
			lower = strings.ToLower(out + " " + err.Error())
			if pingPermissionError(lower) {
				if port > 0 {
					return probeExternalTCP(ctx, host, port, allowPrivate, timeout)
				}
				return errors.New("健康检查失败：ICMP Ping 权限不足")
			}
		}
	}
	detail := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(out, "\r", " "), "\n", " "))
	if detail == "" {
		detail = err.Error()
	}
	return fmt.Errorf("健康检查失败：ICMP Ping 未能连通节点（%s）", detail)
}

// externalHealthTarget is one address family tested for a DDNS node. The
// monitor probes IPv4 and IPv6 in parallel and treats the node as online when
// at least one family succeeds.
type externalHealthTarget struct {
	Family string
	IP     string
}

func externalHealthTargets(n *ExternalNode) []externalHealthTarget {
	if n == nil || !n.DDNSEnabled {
		return nil
	}
	v4, v6 := strings.TrimSpace(n.DDNSLastIP), strings.TrimSpace(n.DDNSLastIPv6)
	add := func(family, ip string, out *[]externalHealthTarget) {
		if ip != "" {
			*out = append(*out, externalHealthTarget{Family: family, IP: ip})
		}
	}
	var out []externalHealthTarget
	switch n.DDNSRecordType {
	case "v6":
		add("IPv6", v6, &out)
	case "both":
		add("IPv4", v4, &out)
		add("IPv6", v6, &out)
	default:
		add("IPv4", v4, &out)
	}
	return out
}

// probeExternalHealth probes every configured DDNS address family. With no
// DDNS IP yet it keeps the old behaviour of probing the configured host.
func (s *ExternalNodes) probeExternalHealth(ctx context.Context, n *ExternalNode, timeout time.Duration) (int32, error) {
	targets := externalHealthTargets(n)
	if len(targets) == 0 {
		return s.probeExternalNodeHostLatency(ctx, n, externalNodeProbeHost(n), timeout)
	}
	if len(targets) == 1 {
		return s.probeExternalNodeHostLatency(ctx, n, targets[0].IP, timeout)
	}
	type result struct {
		latency int32
		err     error
	}
	results := make([]result, len(targets))
	var wg sync.WaitGroup
	for i := range targets {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			results[index].latency, results[index].err = s.probeExternalNodeHostLatency(ctx, n, targets[index].IP, timeout)
		}(i)
	}
	wg.Wait()
	var (
		successes  int
		maxLatency int32
		configErr  bool
		parts      []string
	)
	for i := range results {
		if results[i].err == nil {
			successes++
			if results[i].latency > maxLatency {
				maxLatency = results[i].latency
			}
			continue
		}
		if isExternalProbeConfigError(results[i].err) {
			configErr = true
		}
		parts = append(parts, targets[i].Family+"("+targets[i].IP+"): "+results[i].err.Error())
	}
	if successes > 0 {
		// 双栈时任一协议可用即视为在线；另一协议的失败不触发 DoH。
		return maxLatency, nil
	}
	detail := strings.Join(parts, "；")
	if configErr {
		return 0, newExternalProbeConfigError(errors.New(detail))
	}
	return 0, errors.New(detail)
}

func (s *ExternalNodes) probeExternalNodeHostLatency(ctx context.Context, n *ExternalNode, host string, timeout time.Duration) (int32, error) {
	start := time.Now()
	err := s.probeExternalNodeHost(ctx, n, host, timeout)
	latency := int32(time.Since(start).Milliseconds())
	if latency < 1 {
		latency = 1
	}
	return latency, err
}
