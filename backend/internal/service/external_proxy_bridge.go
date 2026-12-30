package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	nodeProxyBridgeIdle         = 12 * time.Minute
	nodeProxyBridgeSweepEvery   = time.Minute
	nodeProxyBridgeStartTimeout = 15 * time.Second
	nodeProxyBridgeMaxProcesses = 16
	nodeProxyBridgeLogMax       = 4096
)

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

type nodeProxyBridgeEntry struct {
	key       string
	link      string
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
	return b.acquire(ctx, hex.EncodeToString(sum[:]), link)
}

func (b *nodeProxyBridge) acquire(ctx context.Context, key, link string) (string, error) {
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
		key: key, link: link, starting: true, lastUsed: time.Now(),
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
	input, err := parseExternalLink(e.link)
	if err != nil {
		return err
	}
	core, err := findNodeProxyCore()
	if err != nil {
		return err
	}
	port, err := freeNodeProxyPort()
	if err != nil {
		return err
	}
	raw, err := buildNodeProxyMihomoConfig(input, port)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "goboard-proxy-*")
	if err != nil {
		return err
	}
	confPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(confPath, raw, 0o600); err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	cmd := exec.Command(core, "-d", dir, "-f", confPath)
	cmd.Dir = dir
	logBuf := &nodeProxyBridgeLog{max: nodeProxyBridgeLogMax}
	cmd.Stdout = logBuf
	cmd.Stderr = logBuf
	if err := cmd.Start(); err != nil {
		_ = os.RemoveAll(dir)
		return fmt.Errorf("启动 mihomo 失败：%w", err)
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
		detail := strings.TrimSpace(logBuf.String())
		if len([]rune(detail)) > 500 {
			detail = string([]rune(detail)[len([]rune(detail))-500:])
		}
		if detail != "" {
			return fmt.Errorf("启动 mihomo 失败：%v：%s", err, detail)
		}
		return fmt.Errorf("启动 mihomo 失败：%v", err)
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

func findNodeProxyCore() (string, error) {
	for _, key := range []string{"GOBOARD_MIHOMO_BIN", "GVB_MIHOMO_BIN", "GVB_CLASH_META_BIN"} {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			if executableNodeProxyFile(value) {
				return value, nil
			}
			return "", fmt.Errorf("代理核心路径不可执行：%s", value)
		}
	}
	if value := strings.TrimSpace(os.Getenv("GOBOARD_PROXY_CORE")); value != "" {
		lower := strings.ToLower(filepath.Base(value))
		if strings.Contains(lower, "mihomo") || strings.Contains(lower, "clash") {
			if executableNodeProxyFile(value) {
				return value, nil
			}
			return "", fmt.Errorf("代理核心路径不可执行：%s", value)
		}
	}
	if value := strings.TrimSpace(os.Getenv("GVB_PROXY_CORE")); value != "" {
		lower := strings.ToLower(filepath.Base(value))
		if strings.Contains(lower, "mihomo") || strings.Contains(lower, "clash") {
			if executableNodeProxyFile(value) {
				return value, nil
			}
			return "", fmt.Errorf("代理核心路径不可执行：%s", value)
		}
	}
	for _, name := range []string{"mihomo", "clash-meta", "clash"} {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	for _, path := range []string{"/usr/local/bin/mihomo", "/usr/bin/mihomo", "/opt/mihomo/mihomo", "/opt/clash-meta/mihomo"} {
		if executableNodeProxyFile(path) {
			return path, nil
		}
	}
	return "", errors.New("未找到可用的代理核心 mihomo，请安装 mihomo 或设置 GOBOARD_MIHOMO_BIN")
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
		"proxies":      []any{proxy},
		"proxy-groups": []any{map[string]any{
			"name": "PROXY", "type": "select", "proxies": []any{"node"},
		}},
		"rules": []any{"MATCH,PROXY"},
	}
	return yaml.Marshal(doc)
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
