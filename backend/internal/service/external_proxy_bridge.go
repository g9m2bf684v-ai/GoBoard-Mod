package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/goccy/go-yaml"

	"goboard/internal/node"
	"goboard/internal/store/db"
	"goboard/internal/subscribe"
)

const (
	nodeProxyBridgeSweepEvery   = time.Minute
	nodeProxyBridgeStartTimeout = 15 * time.Second
	nodeProxyBridgeLogMax       = 4096
	defaultProxyBridgeIdle      = 3 * time.Minute
	defaultProxyBridgeMaxProcs  = 6
)

// Override the bridge memory/process budget without changing the default.
var (
	nodeProxyBridgeIdle         = proxyBridgeIdleTTLFromEnv(os.Getenv("GOBOARD_PROXY_BRIDGE_IDLE_TTL"))
	nodeProxyBridgeMaxProcesses = proxyBridgeMaxProcessesFromEnv(os.Getenv("GOBOARD_PROXY_BRIDGE_MAX_PROCS"))
)

func proxyBridgeMaxProcessesFromEnv(raw string) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultProxyBridgeMaxProcs
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return defaultProxyBridgeMaxProcs
	}
	return n
}

func proxyBridgeIdleTTLFromEnv(raw string) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultProxyBridgeIdle
	}
	if d, err := time.ParseDuration(raw); err == nil && d > 0 {
		return d
	}
	if n, err := strconv.Atoi(raw); err == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	return defaultProxyBridgeIdle
}

type nodeProxyBridgeLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
	max int
}

func (b *nodeProxyBridgeLog) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.max <= 0 {
		b.max = nodeProxyBridgeLogMax
	}
	if len(p) >= b.max {
		b.buf.Reset()
		b.buf.Write(p[len(p)-b.max:])
		return len(p), nil
	}
	b.buf.Write(p)
	if b.buf.Len() > b.max {
		raw := b.buf.Bytes()
		b.buf.Reset()
		b.buf.Write(raw[len(raw)-b.max:])
	}
	return len(p), nil
}

func (b *nodeProxyBridgeLog) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.TrimSpace(b.buf.String())
}

type nodeProxyCoreKind string

const (
	nodeProxyCoreMihomo  nodeProxyCoreKind = "mihomo"
	nodeProxyCoreSingBox nodeProxyCoreKind = "sing-box"
)

type nodeProxyCore struct {
	kind nodeProxyCoreKind
	path string
}

var errNodeProxyCoreMissing = errors.New("缺少代理核心：未找到 mihomo 或 sing-box，请安装其中之一或设置 GOBOARD_MIHOMO_BIN / GOBOARD_SINGBOX_BIN")

type nodeProxyBridgeEntry struct {
	key       string
	link      string
	input     *ExternalNodeInput
	socksURL  string
	dir       string
	cmd       *exec.Cmd
	log       *nodeProxyBridgeLog
	starting  bool
	ready     chan struct{}
	readyOnce sync.Once
	done      chan struct{}
	doneOnce  sync.Once
	err       error
	lastUsed  time.Time
}

func (e *nodeProxyBridgeEntry) closeReady() { e.readyOnce.Do(func() { close(e.ready) }) }
func (e *nodeProxyBridgeEntry) closeDone()  { e.doneOnce.Do(func() { close(e.done) }) }

type nodeProxyBridge struct {
	mu      sync.Mutex
	entries map[string]*nodeProxyBridgeEntry
	closed  bool
	stop    chan struct{}
	stopOne sync.Once
	sweeper bool
}

var defaultNodeProxyBridge = newNodeProxyBridge()

// nodeProxyCoreCandidates is replaceable in tests to simulate a host without
// either proxy core.
var nodeProxyCoreCandidates = findNodeProxyCores

func newNodeProxyBridge() *nodeProxyBridge {
	return &nodeProxyBridge{entries: map[string]*nodeProxyBridgeEntry{}, stop: make(chan struct{})}
}

func (b *nodeProxyBridge) ensureSweeperLocked() {
	if b.sweeper {
		return
	}
	b.sweeper = true
	go func() {
		ticker := time.NewTicker(nodeProxyBridgeSweepEvery)
		defer ticker.Stop()
		for {
			select {
			case <-b.stop:
				return
			case <-ticker.C:
				b.sweep()
			}
		}
	}()
}

func (b *nodeProxyBridge) sweep() {
	now := time.Now()
	var dead []*nodeProxyBridgeEntry
	b.mu.Lock()
	for key, e := range b.entries {
		if !e.starting && now.Sub(e.lastUsed) > nodeProxyBridgeIdle {
			delete(b.entries, key)
			dead = append(dead, e)
		}
	}
	b.mu.Unlock()
	for _, e := range dead {
		terminateNodeProxyEntry(e)
	}
}

func terminateNodeProxyEntry(e *nodeProxyBridgeEntry) {
	if e.cmd != nil && e.cmd.Process != nil {
		_ = e.cmd.Process.Kill()
	}
	select {
	case <-e.done:
	case <-time.After(2 * time.Second):
	}
	_ = os.RemoveAll(e.dir)
}

func (b *nodeProxyBridge) removeEntry(e *nodeProxyBridgeEntry) {
	b.mu.Lock()
	if b.entries[e.key] == e {
		delete(b.entries, e.key)
	}
	b.mu.Unlock()
	_ = os.RemoveAll(e.dir)
}

func (b *nodeProxyBridge) Acquire(ctx context.Context, link string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	link = strings.TrimSpace(link)
	if link == "" {
		return "", errors.New("节点链接为空")
	}
	sum := sha256.Sum256([]byte(link))
	return b.acquire(ctx, "link:"+hex.EncodeToString(sum[:]), link, nil)
}

// AcquireConfig starts a local proxy for a saved node configuration. It is used
// by URL health checks so the probe goes through the node itself instead of
// being a direct request from the panel.
func (b *nodeProxyBridge) AcquireConfig(ctx context.Context, input ExternalNodeInput) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	payload, err := json.Marshal(struct {
		Protocol node.Protocol
		Host     string
		Port     int32
		Config   node.Config
		Client   externalClient
	}{input.Protocol, input.Host, input.Port, input.Config, input.Client})
	if err != nil {
		return "", fmt.Errorf("节点配置无法序列化：%w", err)
	}
	sum := sha256.Sum256(payload)
	return b.acquire(ctx, "config:"+hex.EncodeToString(sum[:]), "", &input)
}

func (b *nodeProxyBridge) acquire(ctx context.Context, key, link string, input *ExternalNodeInput) (string, error) {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return "", errors.New("代理桥接已关闭")
	}
	if e, ok := b.entries[key]; ok {
		e.lastUsed = time.Now()
		if !e.starting {
			select {
			case <-e.done:
				delete(b.entries, key)
			default:
				url := e.socksURL
				b.mu.Unlock()
				return url, nil
			}
		} else {
			ready := e.ready
			b.mu.Unlock()
			select {
			case <-ready:
				b.mu.Lock()
				err, url := e.err, e.socksURL
				b.mu.Unlock()
				if err != nil {
					return "", err
				}
				return url, nil
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(nodeProxyBridgeStartTimeout + 3*time.Second):
				return "", errors.New("等待代理桥接启动超时")
			}
		}
	}
	if len(b.entries) >= nodeProxyBridgeMaxProcesses {
		var oldest *nodeProxyBridgeEntry
		for _, e := range b.entries {
			if e.starting {
				continue
			}
			if oldest == nil || e.lastUsed.Before(oldest.lastUsed) {
				oldest = e
			}
		}
		if oldest == nil {
			b.mu.Unlock()
			return "", errors.New("代理桥接进程数已达上限")
		}
		delete(b.entries, oldest.key)
		go terminateNodeProxyEntry(oldest)
	}
	e := &nodeProxyBridgeEntry{
		key: key, link: link, input: input, starting: true, lastUsed: time.Now(),
		ready: make(chan struct{}), done: make(chan struct{}),
	}
	b.entries[key] = e
	b.ensureSweeperLocked()
	b.mu.Unlock()

	if err := b.startEntry(ctx, e); err != nil {
		b.mu.Lock()
		e.err = err
		e.starting = false
		if b.entries[key] == e {
			delete(b.entries, key)
		}
		b.mu.Unlock()
		e.closeDone()
		e.closeReady()
		_ = os.RemoveAll(e.dir)
		return "", err
	}
	b.mu.Lock()
	e.starting = false
	b.mu.Unlock()
	e.closeReady()
	return e.socksURL, nil
}

func (b *nodeProxyBridge) startEntry(ctx context.Context, e *nodeProxyBridgeEntry) error {
	input := e.input
	if input == nil {
		parsed, err := parseExternalLink(e.link)
		if err != nil {
			return err
		}
		input = &parsed
	}
	cores := nodeProxyCoreCandidates()
	if len(cores) == 0 {
		return errNodeProxyCoreMissing
	}
	var failures []string
	for _, core := range cores {
		port, err := freeNodeProxyPort()
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", core.kind, err))
			continue
		}
		raw, fileName, err := buildNodeProxyConfig(*input, port, core.kind)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", core.kind, err))
			continue
		}
		dir, err := os.MkdirTemp("", "goboard-proxy-*")
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", core.kind, err))
			continue
		}
		confPath := filepath.Join(dir, fileName)
		if err := os.WriteFile(confPath, raw, 0o600); err != nil {
			_ = os.RemoveAll(dir)
			failures = append(failures, fmt.Sprintf("%s: %v", core.kind, err))
			continue
		}
		args := []string{"-d", dir, "-f", confPath}
		if core.kind == nodeProxyCoreSingBox {
			args = []string{"run", "-c", confPath}
		}
		cmd := exec.Command(core.path, args...)
		cmd.Dir = dir
		logBuf := &nodeProxyBridgeLog{max: nodeProxyBridgeLogMax}
		cmd.Stdout = logBuf
		cmd.Stderr = logBuf
		if err := cmd.Start(); err != nil {
			_ = os.RemoveAll(dir)
			failures = append(failures, fmt.Sprintf("启动 %s 失败：%v", core.kind, err))
			continue
		}
		attemptDone := make(chan struct{})
		go func() {
			_ = cmd.Wait()
			close(attemptDone)
		}()
		if err := waitNodeProxyPort(ctx, attemptDone, port); err != nil {
			_ = cmd.Process.Kill()
			select {
			case <-attemptDone:
			case <-time.After(2 * time.Second):
			}
			_ = os.RemoveAll(dir)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			detail := strings.TrimSpace(logBuf.String())
			if len([]rune(detail)) > 500 {
				detail = string([]rune(detail)[len([]rune(detail))-500:])
			}
			if detail != "" {
				failures = append(failures, fmt.Sprintf("启动 %s 失败：%v：%s", core.kind, err, detail))
			} else {
				failures = append(failures, fmt.Sprintf("启动 %s 失败：%v", core.kind, err))
			}
			continue
		}
		b.mu.Lock()
		e.cmd, e.dir, e.log = cmd, dir, logBuf
		e.socksURL = fmt.Sprintf("socks5h://127.0.0.1:%d", port)
		b.mu.Unlock()
		go func() {
			<-attemptDone
			e.closeDone()
			b.removeEntry(e)
		}()
		return nil
	}
	return fmt.Errorf("无法启动代理核心：%s", strings.Join(failures, "；"))
}

func (b *nodeProxyBridge) Close() {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return
	}
	b.closed = true
	entries := make([]*nodeProxyBridgeEntry, 0, len(b.entries))
	for key, e := range b.entries {
		entries = append(entries, e)
		delete(b.entries, key)
	}
	b.mu.Unlock()
	b.stopOne.Do(func() { close(b.stop) })
	for _, e := range entries {
		terminateNodeProxyEntry(e)
	}
}

func acquireNodeLinkProxy(ctx context.Context, link string) (string, error) {
	return defaultNodeProxyBridge.Acquire(ctx, link)
}

func closeNodeProxyBridges() { defaultNodeProxyBridge.Close() }

// findNodeProxyCores returns every usable core, preferring mihomo then
// sing-box. Environment overrides and PATH are both considered; invalid
// environment paths are ignored so a fallback core still gets a chance.
func findNodeProxyCores() []nodeProxyCore {
	var mihomoPaths, singBoxPaths []string
	add := func(list *[]string, value string) {
		value = strings.TrimSpace(value)
		if value != "" && executableNodeProxyFile(value) {
			*list = append(*list, value)
		}
	}
	for _, key := range []string{"GOBOARD_MIHOMO_BIN", "GVB_MIHOMO_BIN", "GVB_CLASH_META_BIN"} {
		add(&mihomoPaths, os.Getenv(key))
	}
	for _, key := range []string{"GOBOARD_SINGBOX_BIN", "GVB_SINGBOX_BIN"} {
		add(&singBoxPaths, os.Getenv(key))
	}
	for _, key := range []string{"GOBOARD_PROXY_CORE", "GVB_PROXY_CORE"} {
		value := strings.TrimSpace(os.Getenv(key))
		if value == "" {
			continue
		}
		base := strings.ToLower(filepath.Base(value))
		if strings.Contains(base, "sing-box") || strings.Contains(base, "singbox") {
			add(&singBoxPaths, value)
		} else {
			add(&mihomoPaths, value)
		}
	}
	for _, name := range []string{"mihomo", "clash-meta", "clash"} {
		if path, err := exec.LookPath(name); err == nil {
			add(&mihomoPaths, path)
		}
	}
	for _, name := range []string{"sing-box", "singbox"} {
		if path, err := exec.LookPath(name); err == nil {
			add(&singBoxPaths, path)
		}
	}
	for _, path := range []string{
		"/usr/local/bin/mihomo", "/usr/bin/mihomo", "/opt/mihomo/mihomo", "/opt/clash-meta/mihomo",
	} {
		add(&mihomoPaths, path)
	}
	for _, path := range []string{
		"/usr/local/bin/sing-box", "/usr/bin/sing-box", "/opt/sing-box/sing-box",
	} {
		add(&singBoxPaths, path)
	}
	seen := map[string]bool{}
	cores := make([]nodeProxyCore, 0, len(mihomoPaths)+len(singBoxPaths))
	addCore := func(kind nodeProxyCoreKind, path string) {
		if seen[path] {
			return
		}
		seen[path] = true
		cores = append(cores, nodeProxyCore{kind: kind, path: path})
	}
	for _, path := range mihomoPaths {
		addCore(nodeProxyCoreMihomo, path)
	}
	for _, path := range singBoxPaths {
		addCore(nodeProxyCoreSingBox, path)
	}
	return cores
}

func executableNodeProxyFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Mode()&0111 != 0
}

func buildNodeProxyMihomoConfig(input ExternalNodeInput, port int) ([]byte, error) {
	proxy, err := nodeProxyMihomoMap(input)
	if err != nil {
		return nil, err
	}
	doc := map[string]any{
		"socks-port":   port,
		"bind-address": "127.0.0.1",
		"allow-lan":    false,
		"mode":         "rule",
		"log-level":    "warning",
		// The bridge must not depend on the host's system resolver. Node
		// hostnames are resolved by the core through public DNS/DoH instead.
		"dns": map[string]any{
			"enable":        true,
			"ipv6":          false,
			"enhanced-mode": "redir-host",
			"default-nameserver": []any{
				"223.5.5.5", "119.29.29.29", "1.1.1.1", "8.8.8.8",
			},
			"nameserver": []any{
				"https://223.5.5.5/dns-query",
				"https://1.1.1.1/dns-query",
				"https://dns.alidns.com/dns-query",
				"223.5.5.5",
				"1.1.1.1",
			},
			"proxy-server-nameserver": []any{
				"https://223.5.5.5/dns-query",
				"https://1.1.1.1/dns-query",
				"https://dns.alidns.com/dns-query",
			},
		},
		"proxies": []any{proxy},
		"proxy-groups": []any{map[string]any{
			"name": "PROXY", "type": "select", "proxies": []any{"node"},
		}},
		"rules": []any{"MATCH,PROXY"},
	}
	return yaml.Marshal(doc)
}

func buildNodeProxyConfig(input ExternalNodeInput, port int, kind nodeProxyCoreKind) ([]byte, string, error) {
	switch kind {
	case nodeProxyCoreMihomo:
		raw, err := buildNodeProxyMihomoConfig(input, port)
		return raw, "config.yaml", err
	case nodeProxyCoreSingBox:
		raw, err := buildNodeProxySingBoxConfig(input, port)
		return raw, "config.json", err
	default:
		return nil, "", fmt.Errorf("未知代理核心：%s", kind)
	}
}

func buildNodeProxySingBoxConfig(input ExternalNodeInput, port int) ([]byte, error) {
	template, err := subscribe.SingBox.NewTemplate(subscribe.SingBox.DefaultTemplate())
	if err != nil {
		return nil, err
	}
	server := db.Server{
		ID: 1, Name: "node", Protocol: input.Protocol, Host: input.Host, Port: input.Port,
		Config: input.Config, Client: input.Client.node(), Visible: true, Enabled: true,
	}
	req := &subscribe.Request{
		User:     &db.User{ID: 1, Uuid: "00000000-0000-4000-8000-000000000000", Email: "proxy@local"},
		Servers:  []db.Server{server},
		Client:   subscribe.Client{Format: subscribe.SingBox},
		Template: template,
		SiteName: "GoBoard",
	}
	body, _, err := req.Render()
	if err != nil {
		return nil, err
	}
	var doc struct {
		Outbounds []map[string]any `json:"outbounds"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	var nodeOutbound map[string]any
	for _, outbound := range doc.Outbounds {
		if tag, _ := outbound["tag"].(string); tag == "node" {
			nodeOutbound = outbound
			break
		}
	}
	if nodeOutbound == nil {
		return nil, fmt.Errorf("当前协议无法由 sing-box 桥接：%s", input.Protocol)
	}
	nodeOutbound["tag"] = "node"
	// Resolve the node host through public DoH (IPv4 first) instead of the
	// host's system resolver, which may be missing or poisoned on a VPS.
	nodeOutbound["domain_resolver"] = map[string]any{
		"server":   "dns-doh-1111",
		"strategy": "prefer_ipv4",
	}
	root := map[string]any{
		"log": map[string]any{"level": "warn"},
		"dns": map[string]any{
			"servers": []any{
				map[string]any{"type": "local", "tag": "dns-local"},
				map[string]any{"type": "udp", "tag": "dns-udp-223", "server": "223.5.5.5"},
				map[string]any{"type": "udp", "tag": "dns-udp-1111", "server": "1.1.1.1"},
				map[string]any{"type": "https", "tag": "dns-doh-1111", "server": "1.1.1.1"},
				map[string]any{"type": "https", "tag": "dns-doh-223", "server": "223.5.5.5"},
			},
			"final": "dns-doh-1111",
		},
		"inbounds": []any{map[string]any{
			"type": "mixed", "tag": "mixed-in", "listen": "127.0.0.1", "listen_port": port,
		}},
		"outbounds": []any{
			map[string]any{"type": "selector", "tag": "proxy", "outbounds": []any{"node"}, "default": "node"},
			nodeOutbound,
			map[string]any{"type": "direct", "tag": "direct"},
		},
		"route": map[string]any{
			"final": "proxy",
			"default_domain_resolver": map[string]any{
				"server":   "dns-doh-1111",
				"strategy": "prefer_ipv4",
			},
		},
	}
	return json.MarshalIndent(root, "", "  ")
}

func nodeProxyMihomoMap(input ExternalNodeInput) (map[string]any, error) {
	if input.Protocol == node.Naive {
		sni := input.Client.SNI
		if sni == "" {
			sni = input.Host
		}
		proxy := map[string]any{
			"name": "node", "type": "naive", "server": input.Host, "port": input.Port,
			"username": input.Client.FixedUsername, "password": input.Client.FixedPassword,
			"tls": true, "sni": sni,
		}
		if input.Client.AllowInsecure {
			proxy["skip-cert-verify"] = true
		}
		if input.Client.Fingerprint != "" {
			proxy["client-fingerprint"] = input.Client.Fingerprint
		}
		return proxy, nil
	}
	template, err := subscribe.ClashMeta.NewTemplate(subscribe.ClashMeta.DefaultTemplate())
	if err != nil {
		return nil, err
	}
	server := db.Server{
		ID: 1, Name: "node", Protocol: input.Protocol, Host: input.Host, Port: input.Port,
		Config: input.Config, Client: input.Client.node(), Visible: true, Enabled: true,
	}
	req := &subscribe.Request{
		User:     &db.User{ID: 1, Uuid: "00000000-0000-4000-8000-000000000000", Email: "proxy@local"},
		Servers:  []db.Server{server},
		Client:   subscribe.Client{Format: subscribe.ClashMeta},
		Template: template,
		SiteName: "GoBoard",
	}
	body, _, err := req.Render()
	if err != nil {
		return nil, err
	}
	var doc struct {
		Proxies []map[string]any `yaml:"proxies"`
	}
	if err := yaml.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	if len(doc.Proxies) == 0 {
		return nil, fmt.Errorf("当前协议无法由 mihomo 桥接：%s", input.Protocol)
	}
	proxy := doc.Proxies[0]
	proxy["name"] = "node"
	return proxy, nil
}

func freeNodeProxyPort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	addr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		return 0, errors.New("无法分配本地端口")
	}
	return addr.Port, nil
}

func waitNodeProxyPort(ctx context.Context, done <-chan struct{}, port int) error {
	deadline := time.Now().Add(nodeProxyBridgeStartTimeout)
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-done:
			return errors.New("代理核心进程已退出")
		default:
		}
		conn, err := net.DialTimeout("tcp", addr, 250*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		if time.Now().After(deadline) {
			return errors.New("等待本地代理端口超时")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-done:
			return errors.New("代理核心进程已退出")
		case <-time.After(100 * time.Millisecond):
		}
	}
}
