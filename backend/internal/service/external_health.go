package service

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os/exec"
	"strings"
	"time"

	"goboard/internal/publicnet"
)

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
