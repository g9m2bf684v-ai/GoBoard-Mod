package service

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sync/singleflight"

	"goboard/internal/httpx"
	"goboard/internal/node"
	"goboard/internal/publicnet"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

const externalCFTokenMask = "********"

// externalNodeConfig is the JSON stored in v2_server_external.config. It is a
// serialized node/endpoint pair so subscriptions can reuse all existing protocol
// renderers without a second protocol model.
// externalClient adds the fixed credentials that node.Client deliberately keeps
// out of its normal persistence JSON. They are required for external nodes and
// appear in the admin API because administrators need to edit them.
type externalClient struct {
	node.Client
	FixedUUID        string `json:"fixed_uuid,omitempty"`
	FixedPassword    string `json:"fixed_password,omitempty"`
	FixedUsername    string `json:"fixed_username,omitempty"`
	RealityPublicKey string `json:"reality_public_key,omitempty"`
	RealityShortID   string `json:"reality_short_id,omitempty"`
}

func (c externalClient) node() node.Client {
	out := c.Client
	out.FixedUUID, out.FixedPassword, out.FixedUsername = c.FixedUUID, c.FixedPassword, c.FixedUsername
	out.RealityPublicKey, out.RealityShortID = c.RealityPublicKey, c.RealityShortID
	return out
}

func externalClientFromNode(c node.Client) externalClient {
	return externalClient{
		Client: c, FixedUUID: c.FixedUUID, FixedPassword: c.FixedPassword, FixedUsername: c.FixedUsername,
		RealityPublicKey: c.RealityPublicKey, RealityShortID: c.RealityShortID,
	}
}

type externalNodeConfig struct {
	Protocol node.Protocol  `json:"protocol"`
	Host     string         `json:"host"`
	Port     int32          `json:"port"`
	Config   node.Config    `json:"config"`
	Client   externalClient `json:"client"`
}

// ExternalNodeInput is the admin create/update payload.
type ExternalNodeInput struct {
	Name         string         `json:"name"`
	GroupIDs     []int64        `json:"group_ids"`
	PlanIDs      []int64        `json:"plan_ids"`
	Show         bool           `json:"show"`
	NodeGroupID  *int64         `json:"node_group_id"`
	Sort         int32          `json:"sort"`
	AllowPrivate bool           `json:"allow_private"`
	Protocol     node.Protocol  `json:"protocol"`
	Host         string         `json:"host"`
	Port         int32          `json:"port"`
	Config       node.Config    `json:"config"`
	Client       externalClient `json:"client"`

	DDNSEnabled      bool   `json:"ddns_enabled"`
	DDNSDomain       string `json:"ddns_domain"`
	DDNSSourceDomain string `json:"ddns_source_domain"`
	DDNSUpdateURL    string `json:"ddns_update_url"`
	DohConfURL       string `json:"doh_conf_url"`
	ProxyDNSURL      string `json:"proxy_dns_url"`
	ProxyURL         string `json:"proxy_url"`
	CFAPIToken       string `json:"cf_api_token"`
	CFAPITokenClear  bool   `json:"cf_api_token_clear"`
	CFZoneID         string `json:"cf_zone_id"`
	DDNSRecordType   string `json:"ddns_record_type"`
	DDNSInterval     int32  `json:"ddns_interval"`

	HealthEnabled   bool   `json:"health_enabled"`
	HealthMode      string `json:"health_mode"`
	HealthURL       string `json:"health_url"`
	HealthInterval  int32  `json:"health_interval"`
	HealthTimeoutMS int32  `json:"health_timeout_ms"`
}

// ExternalNode is one admin-visible external node. The CF API token is never
// returned in clear text; cfAPIToken keeps the real value only for workers.
type ExternalNode struct {
	ID           int64          `json:"id"`
	Name         string         `json:"name"`
	GroupIDs     []int64        `json:"group_ids"`
	PlanIDs      []int64        `json:"plan_ids"`
	Show         bool           `json:"show"`
	NodeGroupID  *int64         `json:"node_group_id"`
	Sort         int32          `json:"sort"`
	AllowPrivate bool           `json:"allow_private"`
	Protocol     node.Protocol  `json:"protocol"`
	Host         string         `json:"host"`
	Port         int32          `json:"port"`
	Config       node.Config    `json:"config"`
	Client       externalClient `json:"client"`

	DDNSEnabled      bool       `json:"ddns_enabled"`
	DDNSDomain       string     `json:"ddns_domain"`
	DDNSSourceDomain string     `json:"ddns_source_domain"`
	DDNSUpdateURL    string     `json:"ddns_update_url"`
	DohConfURL       string     `json:"doh_conf_url"`
	ProxyDNSURL      string     `json:"proxy_dns_url"`
	ProxyURL         string     `json:"proxy_url"`
	CFAPIToken       string     `json:"cf_api_token"`
	CFAPITokenSet    bool       `json:"cf_api_token_set"`
	CFZoneID         string     `json:"cf_zone_id"`
	DDNSRecordType   string     `json:"ddns_record_type"`
	DDNSInterval     int32      `json:"ddns_interval"`
	DDNSLastIP       string     `json:"ddns_last_ip"`
	DDNSLastIPv6     string     `json:"ddns_last_ipv6"`
	DDNSLastSyncAt   *time.Time `json:"ddns_last_sync_at"`
	DDNSLastError    string     `json:"ddns_last_error"`

	HealthEnabled       bool       `json:"health_enabled"`
	HealthMode          string     `json:"health_mode"`
	HealthURL           string     `json:"health_url"`
	HealthInterval      int32      `json:"health_interval"`
	HealthTimeoutMS     int32      `json:"health_timeout_ms"`
	HealthState         string     `json:"health_state"`
	HealthAlert         bool       `json:"health_alert"`
	HealthFailCount     int32      `json:"health_fail_count"`
	HealthLastCheckAt   *time.Time `json:"health_last_check_at"`
	HealthLastLatencyMS int32      `json:"health_last_latency_ms"`
	HealthLastError     string     `json:"health_last_error"`
	HealthNextRetryAt   *time.Time `json:"health_next_retry_at"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	cfAPIToken string
}

// ExternalNodes manages v2_server_external and its lightweight DDNS/health worker.
type ExternalNodes struct {
	store    *store.Store
	settings *SettingsStore
	now      func() time.Time
	lastScan atomic.Int64
	locks    keyedLocks
	// subUserAgent rotates the three real client identities used to fetch
	// proxy subscriptions so providers/WAFs do not see one fixed UA forever.
	subUserAgent atomic.Uint64

	dohConfMu    sync.Mutex
	dohConfCache map[string]dohConfCacheEntry
	zoneMu       sync.Mutex
	zoneCache    map[string]zoneCacheEntry

	proxySubMu     sync.RWMutex
	proxySubCache  map[string]proxySubscriptionCacheEntry
	proxySubFlight singleflight.Group
	poolMu         sync.Mutex
	poolStates     map[int64]*poolState

	snapshotMu    sync.RWMutex
	snapshot      []ExternalNode
	snapshotAt    time.Time
	snapshotValid bool
}

// keyedLocks serializes work for one node without keeping a mutex entry for
// every node that ever existed.
type keyedLocks struct {
	mu    sync.Mutex
	locks map[int64]*refLock
}

type refLock struct {
	mu   sync.Mutex
	refs int
}

func (k *keyedLocks) forget(id int64) {
	k.mu.Lock()
	if lock := k.locks[id]; lock != nil && lock.refs == 0 {
		delete(k.locks, id)
	}
	k.mu.Unlock()
}

func (k *keyedLocks) acquire(id int64) func() {
	k.mu.Lock()
	if k.locks == nil {
		k.locks = map[int64]*refLock{}
	}
	lock := k.locks[id]
	if lock == nil {
		lock = &refLock{}
		k.locks[id] = lock
	}
	lock.refs++
	k.mu.Unlock()

	lock.mu.Lock()
	return func() {
		lock.mu.Unlock()
		k.mu.Lock()
		lock.refs--
		if lock.refs == 0 {
			delete(k.locks, id)
		}
		k.mu.Unlock()
	}
}

func NewExternalNodes(s *store.Store, settings *SettingsStore) *ExternalNodes {
	return &ExternalNodes{store: s, settings: settings, now: time.Now}
}

// Close releases local proxy-bridge processes used by node-link proxy URLs.
func (s *ExternalNodes) Close() { closeNodeProxyBridges() }

var externalNodeColumns = `id, name, group_ids, plan_ids, config, visible, node_group_id, sort, allow_private,
	ddns_enabled, ddns_domain, ddns_source_domain, ddns_update_url, doh_conf_url, proxy_dns_url, proxy_url,
	cf_api_token, cf_zone_id, ddns_record_type, ddns_interval,
	ddns_last_ip, ddns_last_ipv6, ddns_last_sync_at, ddns_last_error,
	health_enabled, health_mode, health_url, health_interval, health_timeout_ms, health_state, health_alert,
	health_fail_count, health_last_check_at, health_last_latency_ms, health_last_error,
	health_next_retry_at, created_at, updated_at`

func scanExternalNode(row interface{ Scan(...any) error }) (*ExternalNode, error) {
	var n ExternalNode
	var groupsJSON, plansJSON, configJSON []byte
	var cfToken string
	var ddnsLast, healthLast, healthNext sql.NullTime
	if err := row.Scan(
		&n.ID, &n.Name, &groupsJSON, &plansJSON, &configJSON, &n.Show, &n.NodeGroupID, &n.Sort, &n.AllowPrivate,
		&n.DDNSEnabled, &n.DDNSDomain, &n.DDNSSourceDomain, &n.DDNSUpdateURL,
		&n.DohConfURL, &n.ProxyDNSURL, &n.ProxyURL, &cfToken, &n.CFZoneID,
		&n.DDNSRecordType, &n.DDNSInterval, &n.DDNSLastIP, &n.DDNSLastIPv6, &ddnsLast, &n.DDNSLastError,
		&n.HealthEnabled, &n.HealthMode, &n.HealthURL, &n.HealthInterval, &n.HealthTimeoutMS,
		&n.HealthState, &n.HealthAlert, &n.HealthFailCount, &healthLast, &n.HealthLastLatencyMS, &n.HealthLastError,
		&healthNext, &n.CreatedAt, &n.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(groupsJSON, &n.GroupIDs); err != nil {
		return nil, fmt.Errorf("外部节点权限组解析失败：%w", err)
	}
	if err := json.Unmarshal(plansJSON, &n.PlanIDs); err != nil {
		return nil, fmt.Errorf("外部节点套餐解析失败：%w", err)
	}
	if n.GroupIDs == nil {
		n.GroupIDs = []int64{}
	}
	if n.PlanIDs == nil {
		n.PlanIDs = []int64{}
	}
	var cfg externalNodeConfig
	if err := json.Unmarshal(configJSON, &cfg); err != nil {
		return nil, fmt.Errorf("外部节点配置解析失败：%w", err)
	}
	n.Protocol, n.Host, n.Port, n.Config, n.Client = cfg.Protocol, cfg.Host, cfg.Port, cfg.Config, cfg.Client
	n.cfAPIToken = cfToken
	if cfToken != "" {
		n.CFAPIToken, n.CFAPITokenSet = externalCFTokenMask, true
	}
	if ddnsLast.Valid {
		t := ddnsLast.Time
		n.DDNSLastSyncAt = &t
	}
	if healthLast.Valid {
		t := healthLast.Time
		n.HealthLastCheckAt = &t
	}
	if healthNext.Valid {
		t := healthNext.Time
		n.HealthNextRetryAt = &t
	}
	return &n, nil
}

func (s *ExternalNodes) List(ctx context.Context) ([]ExternalNode, error) {
	rows, err := s.store.DB.QueryContext(ctx, `SELECT `+externalNodeColumns+` FROM v2_server_external ORDER BY sort, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ExternalNode{}
	for rows.Next() {
		n, err := scanExternalNode(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *n)
	}
	return out, rows.Err()
}

func (s *ExternalNodes) get(ctx context.Context, id int64) (*ExternalNode, error) {
	n, err := scanExternalNode(s.store.DB.QueryRowContext(ctx, `SELECT `+externalNodeColumns+` FROM v2_server_external WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, httpx.ErrNotFound
	}
	return n, err
}

// Get returns one admin-visible external node.
func (s *ExternalNodes) Get(ctx context.Context, id int64) (*ExternalNode, error) {
	return s.get(ctx, id)
}

func normalizeHostnameField(label, raw string, allowEmpty, allowIP bool) (string, error) {
	raw = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(raw), "."))
	if raw == "" {
		if allowEmpty {
			return "", nil
		}
		return "", httpx.Invalid(label + "不能为空")
	}
	if len(raw) > 253 || strings.ContainsAny(raw, "/:?#@[]") {
		return "", httpx.Invalidf("%s不正确", label)
	}
	if _, err := netip.ParseAddr(raw); err == nil {
		if !allowIP {
			return "", httpx.Invalidf("%s应为域名而不是 IP 地址", label)
		}
		return raw, nil
	}
	if !node.ValidHost(raw) {
		return "", httpx.Invalidf("%s不正确", label)
	}
	return raw, nil
}

func normalizeExternalURL(label string, raw string, allowPrivate bool) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u := parseURL(&raw)
	if u == nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", httpx.Invalidf("%s应为有效的网址", label)
	}
	if u.Scheme != "https" && !allowPrivate {
		return "", httpx.Invalidf("%s必须使用 HTTPS（或显式允许内网地址）", label)
	}
	return raw, nil
}

func normalizeExternalURLField(label, raw string, allowPrivate bool, maxRunes int) (string, error) {
	value, err := normalizeExternalURL(label, raw, allowPrivate)
	if err != nil {
		return "", err
	}
	if len([]rune(value)) > maxRunes {
		return "", httpx.Invalidf("%s不能超过 %d 个字符", label, maxRunes)
	}
	return value, nil
}

// normalizeExternalConfig validates a client-side node configuration. Unlike
// internal nodes it strips fixed credentials before node.Config.Normalize, then
// re-attaches them; this keeps the existing renderer/capability code unchanged.
func externalProtocolUsesStream(p node.Protocol) bool {
	switch p {
	case node.VMess, node.VLess, node.Trojan:
		return true
	default:
		return false
	}
}

func externalProtocolUsesTLSField(p node.Protocol) bool {
	switch p {
	case node.VMess, node.VLess, node.Trojan, node.AnyTLS, node.Socks:
		return true
	default:
		return false
	}
}

func externalClientUsesHost(stream string) bool {
	switch stream {
	case node.StreamWS, node.StreamHTTP, node.StreamH2:
		return true
	default:
		return false
	}
}

func validExternalALPN(value string) bool {
	if value == "" || len(value) > 32 {
		return false
	}
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '/' || r == '_' || r == '-' {
			continue
		}
		return false
	}
	return true
}

func normalizeExternalConfig(protocol node.Protocol, host string, port int32, cfg node.Config, client node.Client) (externalNodeConfig, error) {
	if !node.ValidHost(host) {
		return externalNodeConfig{}, httpx.Invalid("连接地址应为域名或 IP")
	}
	if port < 1 || port > 65535 {
		return externalNodeConfig{}, httpx.Invalid("连接端口应在 1 到 65535 之间")
	}
	cfg.Port = int(port)
	switch protocol {
	case node.VMess, node.VLess:
		if cfg.StreamType == "" {
			cfg.StreamType = node.StreamTCP
		}
		if cfg.TLSType == "" {
			cfg.TLSType = node.TLSNone
		}
	case node.Trojan:
		if cfg.StreamType == "" {
			cfg.StreamType = node.StreamTCP
		}
		if cfg.TLSType == "" {
			cfg.TLSType = node.TLS
		}
	case node.Shadowsocks:
		if cfg.Obfs == "" {
			cfg.Obfs = node.ObfsPlain
		}
	case node.Hysteria:
		if cfg.Obfs == "" {
			cfg.Obfs = node.ObfsPlain
		}
	case node.Mieru:
		if cfg.Transport == "" {
			cfg.Transport = node.TransportTCP
		}
	case node.Socks:
		if cfg.TLSType == "" {
			cfg.TLSType = node.TLSNone
		}
	case node.AnyTLS:
		if cfg.TLSType == "" {
			cfg.TLSType = node.TLS
		}
	case node.Naive:
		if cfg.Transport == "" {
			cfg.Transport = node.TransportTCP
		}
	case node.SSR:
		if cfg.SSRProtocol == "" {
			cfg.SSRProtocol = "origin"
		}
		if cfg.SSRObfs == "" {
			cfg.SSRObfs = "plain"
		}
	}
	if !externalProtocolUsesStream(protocol) {
		cfg.StreamType = ""
		cfg.ServiceName = ""
		cfg.XHTTPSettings = nil
		if protocol != node.Shadowsocks {
			cfg.Path = ""
		}
	}
	if !externalProtocolUsesTLSField(protocol) {
		cfg.TLSType = ""
	}
	if cfg.TLSType == node.TLSReality {
		if client.SNI == "" {
			client.SNI = host
		}
		if len(cfg.ServerNames) == 0 {
			cfg.ServerNames = []string{client.SNI}
		} else if !slices.Contains(cfg.ServerNames, client.SNI) {
			cfg.ServerNames = append(cfg.ServerNames, client.SNI)
		}
		if cfg.Dest == "" {
			cfg.Dest = net.JoinHostPort(host, strconv.Itoa(int(port)))
		}
	}
	if client.SNI == "" && cfg.UsesTLS(protocol) && !(protocol == node.TUIC && cfg.DisableSNI) {
		client.SNI = host
	}
	if !cfg.UsesTLS(protocol) {
		client.AllowInsecure = false
		if cfg.TLSType != node.TLSReality {
			client.SNI = ""
		}
	}
	if !externalClientUsesHost(cfg.StreamType) {
		client.Host = ""
	}
	if len(client.ALPN) > 2 {
		return externalNodeConfig{}, httpx.Invalid("ALPN 不正确")
	}
	for _, alpn := range client.ALPN {
		if !validExternalALPN(alpn) {
			return externalNodeConfig{}, httpx.Invalid("ALPN 不正确")
		}
	}
	if client.Fingerprint != "" && !node.ValidFingerprint(client.Fingerprint) {
		return externalNodeConfig{}, httpx.Invalid("uTLS 指纹不正确")
	}
	if cfg.TLSType == node.TLSReality && client.Fingerprint == node.FingerprintNone {
		return externalNodeConfig{}, httpx.Invalid("Reality 需要使用 uTLS 指纹")
	}
	clientALPN := client.ALPN
	clientFingerprint := client.Fingerprint
	fixedUUID, fixedPassword, fixedUsername := client.FixedUUID, client.FixedPassword, client.FixedUsername
	fixedRealityKey, fixedRealityShort := client.RealityPublicKey, client.RealityShortID
	clientEncryption := client.Encryption
	stripClientEncryption := protocol == node.VLess && cfg.Decryption == ""
	client.FixedUUID, client.FixedPassword, client.FixedUsername = "", "", ""
	client.RealityPublicKey, client.RealityShortID = "", ""
	client.ALPN, client.Fingerprint = nil, ""
	if stripClientEncryption {
		client.Encryption = ""
	}
	normalized, normalizedClient, err := cfg.Normalize(protocol, client)
	if err != nil {
		return externalNodeConfig{}, err
	}
	switch protocol {
	case node.VMess, node.VLess:
		if fixedUUID == "" {
			return externalNodeConfig{}, httpx.Invalid("该协议需要填写 UUID")
		}
	case node.TUIC:
		if fixedUUID == "" {
			return externalNodeConfig{}, httpx.Invalid("TUIC 需要填写 UUID")
		}
		if fixedPassword == "" {
			fixedPassword = fixedUUID
		}
	case node.Naive, node.Mieru, node.Socks:
		if fixedUsername == "" || fixedPassword == "" {
			return externalNodeConfig{}, httpx.Invalid("该协议需要填写用户名与密码")
		}
	case node.Trojan, node.Shadowsocks, node.Hysteria, node.Hysteria1, node.AnyTLS, node.SSR:
		if fixedPassword == "" {
			return externalNodeConfig{}, httpx.Invalid("该协议需要填写密码")
		}
	case node.WireGuard:
		// static tunnel keys live in node.Config
	}
	normalizedClient.FixedUUID, normalizedClient.FixedPassword, normalizedClient.FixedUsername = fixedUUID, fixedPassword, fixedUsername
	normalizedClient.RealityPublicKey, normalizedClient.RealityShortID = fixedRealityKey, fixedRealityShort
	normalizedClient.ALPN, normalizedClient.Fingerprint = clientALPN, clientFingerprint
	if stripClientEncryption {
		normalizedClient.Encryption = clientEncryption
	}
	return externalNodeConfig{Protocol: protocol, Host: host, Port: port, Config: normalized, Client: externalClientFromNode(normalizedClient)}, nil
}

func (s *ExternalNodes) normalizeInput(ctx context.Context, id int64, in *ExternalNodeInput) (externalNodeConfig, error) {
	if name, err := normalizeExternalName(in.Name); err != nil {
		return externalNodeConfig{}, err
	} else {
		in.Name = name
	}
	in.GroupIDs = slices.Compact(slices.Sorted(slices.Values(in.GroupIDs)))
	in.PlanIDs = slices.Compact(slices.Sorted(slices.Values(in.PlanIDs)))
	if in.NodeGroupID != nil {
		if *in.NodeGroupID <= 0 {
			return externalNodeConfig{}, httpx.Invalid("外部节点分组不正确")
		}
		var exists int
		if err := s.store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM v2_external_node_group WHERE id = ?`, *in.NodeGroupID).Scan(&exists); err != nil {
			return externalNodeConfig{}, err
		}
		if exists == 0 {
			return externalNodeConfig{}, httpx.Invalid("外部节点分组不存在")
		}
	}
	for _, list := range []struct {
		label string
		ids   []int64
		table string
	}{{"权限组", in.GroupIDs, "server_group"}, {"套餐", in.PlanIDs, "plan"}} {
		if len(list.ids) == 0 {
			continue
		}
		if len(list.ids) > 1000 {
			return externalNodeConfig{}, httpx.Invalidf("%s最多选择 1000 个", list.label)
		}
		args := make([]any, len(list.ids))
		for i, value := range list.ids {
			if value <= 0 {
				return externalNodeConfig{}, httpx.Invalidf("%s不正确", list.label)
			}
			args[i] = value
		}
		var count int
		if err := s.store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+list.table+` WHERE id IN (`+placeholders(len(args))+`)`, args...).Scan(&count); err != nil {
			return externalNodeConfig{}, err
		}
		if count != len(args) {
			return externalNodeConfig{}, httpx.Invalidf("%s不存在", list.label)
		}
	}
	var err error
	in.DDNSDomain, err = normalizeHostnameField("DDNS 域名", in.DDNSDomain, true, false)
	if err != nil {
		return externalNodeConfig{}, err
	}
	in.DDNSSourceDomain, err = normalizeHostnameField("DDNS 来源域名", in.DDNSSourceDomain, true, true)
	if err != nil {
		return externalNodeConfig{}, err
	}
	in.DDNSUpdateURL, err = normalizeExternalURLField("DDNS 更新地址", in.DDNSUpdateURL, in.AllowPrivate, 512)
	if err != nil {
		return externalNodeConfig{}, err
	}
	if in.DohConfURL, err = normalizeExternalURLField("自动获取 DoH 的 .conf 链接", in.DohConfURL, in.AllowPrivate, 512); err != nil {
		return externalNodeConfig{}, err
	}
	if in.ProxyDNSURL, err = normalizeExternalURLField("Proxy DNS (DoH)", in.ProxyDNSURL, in.AllowPrivate, 512); err != nil {
		return externalNodeConfig{}, err
	}
	if in.ProxyURL, err = normalizeProxyPoolText(in.ProxyURL); err != nil {
		return externalNodeConfig{}, httpx.Invalid(strings.TrimSpace(err.Error()))
	}
	if in.CFZoneID = strings.TrimSpace(in.CFZoneID); len(in.CFZoneID) > 64 || strings.ContainsFunc(in.CFZoneID, node.Unprintable) {
		return externalNodeConfig{}, httpx.Invalid("Cloudflare Zone ID 不正确")
	}
	if in.DDNSRecordType = strings.ToLower(strings.TrimSpace(in.DDNSRecordType)); in.DDNSRecordType == "" {
		in.DDNSRecordType = "v4"
	}
	if in.DDNSRecordType != "v4" && in.DDNSRecordType != "v6" && in.DDNSRecordType != "both" {
		return externalNodeConfig{}, httpx.Invalid("DDNS 记录类型只能是 v4、v6 或 both")
	}
	if in.DDNSInterval == 0 {
		in.DDNSInterval = 360
	}
	if in.DDNSInterval < 1 || in.DDNSInterval > 525600 {
		return externalNodeConfig{}, httpx.Invalid("DDNS 同步周期应在 1 到 525600 分钟之间")
	}
	if in.HealthMode = strings.ToLower(strings.TrimSpace(in.HealthMode)); in.HealthMode == "" {
		in.HealthMode = "tcp"
	}
	if in.HealthMode == "http" {
		// 旧节点把 URL 测速存成 http；统一到 url，同时继续兼容旧数据。
		in.HealthMode = "url"
	}
	if in.HealthMode != "tcp" && in.HealthMode != "url" && in.HealthMode != "icmp" {
		return externalNodeConfig{}, httpx.Invalid("健康检查方式只能是 tcp、url 或 icmp")
	}
	// URL 测速默认使用 Cloudflare 的 HTTP generate_204 地址；允许 HTTP，
	// 内网目标仍在实际探测时由 allow_private 拦截。
	in.HealthURL, err = normalizeExternalURLField("健康检查地址", in.HealthURL, true, 512)
	if err != nil {
		return externalNodeConfig{}, err
	}
	if in.HealthInterval == 0 {
		in.HealthInterval = 15
	}
	if in.HealthInterval < 15 || in.HealthInterval > 3600 {
		return externalNodeConfig{}, httpx.Invalid("健康检查周期应在 15 到 3600 秒之间")
	}
	if in.HealthTimeoutMS == 0 {
		in.HealthTimeoutMS = 3000
	}
	if in.HealthTimeoutMS < 500 || in.HealthTimeoutMS > 30000 {
		return externalNodeConfig{}, httpx.Invalid("健康检查超时应在 500 到 30000 毫秒之间")
	}
	if in.DDNSEnabled {
		if in.DDNSDomain == "" || in.DDNSSourceDomain == "" {
			return externalNodeConfig{}, httpx.Invalid("启用 DDNS 时必须填写 DDNS 域名与来源域名")
		}
		tokenConfigured := !in.CFAPITokenClear && ((in.CFAPIToken != "" && in.CFAPIToken != externalCFTokenMask) ||
			(id > 0 && (in.CFAPIToken == "" || in.CFAPIToken == externalCFTokenMask)))
		if in.CFZoneID != "" && !tokenConfigured {
			return externalNodeConfig{}, httpx.Invalid("填写 Cloudflare Zone ID 时需要同时填写 API Token")
		}
		if in.DDNSUpdateURL == "" && !tokenConfigured {
			return externalNodeConfig{}, httpx.Invalid("启用 DDNS 时必须配置 Cloudflare API Token 或更新地址（Zone ID 可留空自动查询）")
		}
	}
	cfg, err := normalizeExternalConfig(in.Protocol, in.Host, in.Port, in.Config, in.Client.node())
	if err != nil {
		return externalNodeConfig{}, err
	}
	return cfg, nil
}

func externalNodeTokenKeep(in string) bool {
	return in == "" || in == externalCFTokenMask
}

// Save creates or updates an external node.
func (s *ExternalNodes) Save(ctx context.Context, id int64, in ExternalNodeInput) (*ExternalNode, error) {
	config, err := s.normalizeInput(ctx, id, &in)
	if err != nil {
		return nil, err
	}
	if in.GroupIDs == nil {
		in.GroupIDs = []int64{}
	}
	if in.PlanIDs == nil {
		in.PlanIDs = []int64{}
	}
	groups, err := json.Marshal(in.GroupIDs)
	if err != nil {
		return nil, err
	}
	plans, err := json.Marshal(in.PlanIDs)
	if err != nil {
		return nil, err
	}
	configJSON, err := json.Marshal(config)
	if err != nil {
		return nil, err
	}
	// Raw SQL avoids adding a sqlc model for a table whose protocol payload is
	// deliberately stored as a JSON document. MySQL JSON columns reject []byte
	// parameters (Error 3144: CHARACTER SET 'binary'), so bind text strings.
	node, err := s.saveTx(ctx, id, &in, string(groups), string(plans), string(configJSON))
	if err != nil {
		return nil, err
	}
	s.forgetPoolState(node.ID)
	s.invalidateProxySubscriptions(in.ProxyURL)
	return node, nil
}

// saveTx is a small helper kept separate to make the transaction boundaries explicit.
func (s *ExternalNodes) saveTx(ctx context.Context, id int64, in *ExternalNodeInput, groups, plans, configJSON string) (*ExternalNode, error) {
	var existingToken string
	err := s.store.DB.QueryRowContext(ctx, `SELECT cf_api_token FROM v2_server_external WHERE id = ?`, id).Scan(&existingToken)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if id > 0 && errors.Is(err, sql.ErrNoRows) {
		return nil, httpx.ErrNotFound
	}
	token := in.CFAPIToken
	if in.CFAPITokenClear {
		token = ""
	} else if externalNodeTokenKeep(token) {
		if id > 0 {
			token = existingToken
		} else if token == externalCFTokenMask {
			token = ""
		}
	}
	if len(token) > 255 || strings.ContainsFunc(token, node.Unprintable) {
		return nil, httpx.Invalid("Cloudflare API Token 不正确")
	}
	if in.DDNSEnabled && token == "" && in.DDNSUpdateURL == "" {
		return nil, httpx.Invalid("启用 DDNS 时必须配置 Cloudflare API Token 或更新地址（Zone ID 可留空自动查询）")
	}
	if in.DDNSEnabled && token != "" && in.CFZoneID == "" && in.DDNSDomain != "" {
		zone, zoneErr := s.lookupCloudflareZoneID(ctx, token, in.DDNSDomain)
		if zoneErr != nil {
			if in.DDNSUpdateURL == "" {
				return nil, httpx.Invalidf("无法自动查询 Cloudflare Zone ID：%v", zoneErr)
			}
		} else {
			in.CFZoneID = zone
		}
	}
	if id == 0 {
		res, err := s.store.DB.ExecContext(ctx, `INSERT INTO v2_server_external
			(name, group_ids, plan_ids, config, visible, node_group_id, sort, allow_private,
			 ddns_enabled, ddns_domain, ddns_source_domain, ddns_update_url, doh_conf_url, proxy_dns_url, proxy_url,
			 cf_api_token, cf_zone_id, ddns_record_type, ddns_interval,
			 health_enabled, health_mode, health_url, health_interval, health_timeout_ms)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			in.Name, groups, plans, configJSON, in.Show, in.NodeGroupID, in.Sort, in.AllowPrivate,
			in.DDNSEnabled, in.DDNSDomain, in.DDNSSourceDomain, in.DDNSUpdateURL,
			in.DohConfURL, in.ProxyDNSURL, in.ProxyURL, token, in.CFZoneID, in.DDNSRecordType, in.DDNSInterval,
			in.HealthEnabled, in.HealthMode, in.HealthURL, in.HealthInterval, in.HealthTimeoutMS)
		if err != nil {
			return nil, err
		}
		id, _ = res.LastInsertId()
	} else {
		if _, err := s.store.DB.ExecContext(ctx, `UPDATE v2_server_external SET
			name = ?, group_ids = ?, plan_ids = ?, config = ?, visible = ?, node_group_id = ?, sort = ?, allow_private = ?,
			ddns_enabled = ?, ddns_domain = ?, ddns_source_domain = ?, ddns_update_url = ?,
			doh_conf_url = ?, proxy_dns_url = ?, proxy_url = ?,
			cf_api_token = ?, cf_zone_id = ?, ddns_record_type = ?, ddns_interval = ?,
			health_enabled = ?, health_mode = ?, health_url = ?, health_interval = ?, health_timeout_ms = ? WHERE id = ?`,
			in.Name, groups, plans, configJSON, in.Show, in.NodeGroupID, in.Sort, in.AllowPrivate,
			in.DDNSEnabled, in.DDNSDomain, in.DDNSSourceDomain, in.DDNSUpdateURL,
			in.DohConfURL, in.ProxyDNSURL, in.ProxyURL, token, in.CFZoneID,
			in.DDNSRecordType, in.DDNSInterval, in.HealthEnabled, in.HealthMode, in.HealthURL,
			in.HealthInterval, in.HealthTimeoutMS, id); err != nil {
			return nil, err
		}
	}
	s.invalidateSnapshot()
	return s.get(ctx, id)
}

func (s *ExternalNodes) Delete(ctx context.Context, id int64) error {
	res, err := s.store.DB.ExecContext(ctx, `DELETE FROM v2_server_external WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return httpx.ErrNotFound
	}
	s.locks.forget(id)
	s.forgetPoolState(id)
	s.invalidateSnapshot()
	return nil
}

// SetShow toggles an external node without requiring the admin to resubmit the token.
func (s *ExternalNodes) SetShow(ctx context.Context, id int64, show bool) error {
	res, err := s.store.DB.ExecContext(ctx, `UPDATE v2_server_external SET visible = ? WHERE id = ?`, show, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		var exists int64
		if err := s.store.DB.QueryRowContext(ctx, `SELECT id FROM v2_server_external WHERE id = ?`, id).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
			return httpx.ErrNotFound
		} else if err != nil {
			return err
		}
	}
	s.invalidateSnapshot()
	return nil
}

// externalSnapshotTTL bounds how long subscription requests share a parsed
// external-node snapshot. Admin mutations invalidate it immediately.
const externalSnapshotTTL = 30 * time.Second

func (s *ExternalNodes) invalidateSnapshot() {
	s.snapshotMu.Lock()
	s.snapshotValid = false
	s.snapshot = nil
	s.snapshotMu.Unlock()
}

func (s *ExternalNodes) snapshotNodes(ctx context.Context) ([]ExternalNode, error) {
	now := s.now()
	s.snapshotMu.RLock()
	if s.snapshotValid && now.Sub(s.snapshotAt) < externalSnapshotTTL {
		nodes := s.snapshot
		s.snapshotMu.RUnlock()
		return nodes, nil
	}
	s.snapshotMu.RUnlock()
	s.snapshotMu.Lock()
	defer s.snapshotMu.Unlock()
	now = s.now()
	if s.snapshotValid && now.Sub(s.snapshotAt) < externalSnapshotTTL {
		return s.snapshot, nil
	}
	nodes, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	s.snapshot = nodes
	s.snapshotAt = now
	s.snapshotValid = true
	return nodes, nil
}

// ServersForUser returns enabled external nodes visible to a user's plan/group.
// Errors are returned so callers can deliberately ignore them and keep internal nodes.
func (s *ExternalNodes) ServersForUser(ctx context.Context, user *db.User) ([]db.Server, error) {
	if user == nil {
		return nil, nil
	}
	nodes, err := s.snapshotNodes(ctx)
	if err != nil {
		return nil, err
	}
	if len(nodes) == 0 {
		return []db.Server{}, nil
	}
	var planID *int64 = user.PlanID
	var groupID int64
	if planID != nil {
		var group sql.NullInt64
		if err := s.store.DB.QueryRowContext(ctx, `SELECT group_id FROM plan WHERE id = ?`, *planID).Scan(&group); err == nil && group.Valid {
			groupID = group.Int64
		}
	}
	out := make([]db.Server, 0, len(nodes))
	for i := range nodes {
		n := &nodes[i]
		if !n.Show {
			continue
		}
		if len(n.PlanIDs) > 0 {
			if planID == nil || !slices.Contains(n.PlanIDs, *planID) {
				continue
			}
		} else if groupID == 0 || !slices.Contains(n.GroupIDs, groupID) {
			continue
		}
		host := n.Host
		if n.DDNSEnabled && n.DDNSDomain != "" {
			host = n.DDNSDomain
		}
		out = append(out, db.Server{
			ID: -n.ID, Name: n.Name, Protocol: n.Protocol, Host: host, Port: n.Port,
			Config: n.Config, Client: n.Client.node(), Visible: true, Enabled: true,
			CreatedAt: n.CreatedAt, UpdatedAt: n.UpdatedAt,
		})
	}
	return out, nil
}

var cloudflareAPIBase = "https://api.cloudflare.com/client/v4"

func (s *ExternalNodes) externalCfg() ExternalSettings {
	cfg := s.settings.Get().External
	if cfg.ScanIntervalSeconds < 15 {
		cfg.ScanIntervalSeconds = 15
	}
	if cfg.HealthIntervalSeconds < 15 {
		cfg.HealthIntervalSeconds = 15
	}
	if cfg.TimeoutMillis < 500 {
		cfg.TimeoutMillis = 3000
	}
	if cfg.MaxConcurrency < 1 {
		cfg.MaxConcurrency = 1
	}
	return cfg
}

func externalDDNSDue(n *ExternalNode, now time.Time) bool {
	if !n.DDNSEnabled {
		return false
	}
	if n.DDNSLastSyncAt == nil {
		return true
	}
	minutes := n.DDNSInterval
	if minutes < 1 {
		minutes = 360
	}
	return now.Sub(*n.DDNSLastSyncAt) >= time.Duration(minutes)*time.Minute
}

func externalHealthDue(n *ExternalNode, now time.Time, fallback int32) bool {
	if !n.HealthEnabled {
		return false
	}
	if n.HealthLastCheckAt == nil {
		return true
	}
	seconds := n.HealthInterval
	if seconds < 15 {
		seconds = fallback
	}
	if seconds < 15 {
		seconds = 15
	}
	return now.Sub(*n.HealthLastCheckAt) >= time.Duration(seconds)*time.Second
}

// RunDue is registered with the shared scheduler. It scans at most once per
// configured interval, bounds concurrency and never lets one external node
// failure affect internal nodes.
func (s *ExternalNodes) RunDue(ctx context.Context) error {
	cfg := s.externalCfg()
	if !cfg.Enabled {
		return nil
	}
	now := s.now().UTC()
	interval := time.Duration(cfg.ScanIntervalSeconds) * time.Second
	if last := s.lastScan.Load(); last != 0 && now.Sub(time.Unix(last, 0)) < interval {
		return nil
	}
	s.lastScan.Store(now.Unix())
	nodes, err := s.List(ctx)
	if err != nil {
		return err
	}
	sem := make(chan struct{}, cfg.MaxConcurrency)
	var wg sync.WaitGroup
	for i := range nodes {
		n := nodes[i]
		// A hidden/disabled external node must not consume DDNS or health-check
		// worker capacity. Deleting a row already removes it from List.
		if !n.Show {
			continue
		}
		ddnsDue := externalDDNSDue(&n, now)
		healthDue := externalHealthDue(&n, now, cfg.HealthIntervalSeconds)
		if !ddnsDue && !healthDue {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(n ExternalNode, ddnsDue, healthDue bool) {
			defer wg.Done()
			defer func() { <-sem }()
			defer func() {
				if v := recover(); v != nil {
					slog.ErrorContext(ctx, "外部节点后台任务崩溃", "node", n.ID, "panic", v, "stack", string(debug.Stack()))
				}
			}()
			unlock := s.locks.acquire(n.ID)
			defer unlock()
			if ddnsDue {
				if err := s.syncDDNSLocked(ctx, &n, externalDDNSTriggerSchedule); err != nil {
					slog.WarnContext(ctx, "外部节点 DDNS 同步失败", "node", n.ID, "err", err)
				}
			}
			if healthDue {
				if err := s.checkHealthLocked(ctx, &n); err != nil {
					slog.WarnContext(ctx, "外部节点健康检查失败", "node", n.ID, "err", err)
				}
			}
		}(n, ddnsDue, healthDue)
	}
	wg.Wait()
	return nil
}

// SyncDDNSNow performs one DDNS update for an external node.
func (s *ExternalNodes) SyncDDNSNow(ctx context.Context, id int64) error {
	unlock := s.locks.acquire(id)
	defer unlock()
	n, err := s.get(ctx, id)
	if err != nil {
		return err
	}
	if !n.DDNSEnabled {
		return httpx.Invalid("该外部节点未启用 DDNS")
	}
	return s.syncDDNSLocked(ctx, n, externalDDNSTriggerManual)
}

// CheckHealthNow performs one health check for an external node.
func (s *ExternalNodes) CheckHealthNow(ctx context.Context, id int64) error {
	unlock := s.locks.acquire(id)
	defer unlock()
	n, err := s.get(ctx, id)
	if err != nil {
		return err
	}
	if !n.HealthEnabled {
		return httpx.Invalid("该外部节点未启用健康检查")
	}
	return s.checkHealthLocked(ctx, n)
}

func (s *ExternalNodes) syncDDNSLocked(ctx context.Context, n *ExternalNode, trigger string) error {
	cfg := s.externalCfg()
	now := s.now().UTC()
	oldV4, oldV6 := n.DDNSLastIP, n.DDNSLastIPv6
	err := s.withProxyPool(ctx, n, func(_ context.Context, proxy externalProxyEndpoint) error {
		if n.DDNSEnabled && n.cfAPIToken != "" && n.CFZoneID == "" && n.DDNSDomain != "" {
			if zone, zoneErr := s.lookupCloudflareZoneIDWithProxy(ctx, n.cfAPIToken, n.DDNSDomain, proxy); zoneErr == nil {
				n.CFZoneID = zone
			}
		}
		return s.syncDDNSWithProxy(ctx, n, cfg, proxy)
	})
	n.DDNSLastSyncAt = &now
	if err != nil {
		n.DDNSLastError = truncateExternalError(err)
	} else {
		n.DDNSLastError = ""
		// A history row is only written when a successful sync changed the
		// corresponding record. Trigger is recorded so the dialog can explain
		// whether a person, the health monitor or the scheduler changed it.
		if oldV4 != n.DDNSLastIP {
			s.recordDDNSIPHistory(ctx, n.ID, "A", oldV4, n.DDNSLastIP, n.Port, trigger, now)
		}
		if oldV6 != n.DDNSLastIPv6 {
			s.recordDDNSIPHistory(ctx, n.ID, "AAAA", oldV6, n.DDNSLastIPv6, n.Port, trigger, now)
		}
	}
	_, updateErr := s.store.DB.ExecContext(ctx, `UPDATE v2_server_external SET
		cf_zone_id = ?, ddns_last_ip = ?, ddns_last_ipv6 = ?, ddns_last_sync_at = ?, ddns_last_error = ? WHERE id = ?`,
		n.CFZoneID, n.DDNSLastIP, n.DDNSLastIPv6, now, n.DDNSLastError, n.ID)
	if updateErr != nil && err == nil {
		return updateErr
	}
	return err
}

func (s *ExternalNodes) syncDDNS(ctx context.Context, n *ExternalNode, cfg ExternalSettings) error {
	return s.withProxyPool(ctx, n, func(_ context.Context, proxy externalProxyEndpoint) error {
		return s.syncDDNSWithProxy(ctx, n, cfg, proxy)
	})
}

func (s *ExternalNodes) syncDDNSWithProxy(ctx context.Context, n *ExternalNode, cfg ExternalSettings, proxy externalProxyEndpoint) error {
	if n.DDNSDomain == "" || n.DDNSSourceDomain == "" {
		return errors.New("DDNS 域名或来源域名未填写")
	}
	timeout := time.Duration(cfg.TimeoutMillis) * time.Millisecond
	// Fetching a .conf file and querying DoH are two extra network hops. Keep
	// each hop short but give the whole DDNS transaction enough room to finish
	// instead of timing out at the 3s probe default.
	if (n.DohConfURL != "" || n.ProxyDNSURL != "") && timeout < 8*time.Second {
		timeout = 8 * time.Second
	}
	opCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	v4, v6, err := s.resolveDDNSSourceIPsWithProxy(opCtx, n, proxy)
	if err != nil {
		return err
	}
	type update struct {
		recordType string
		value      string
	}
	updates := []update{}
	switch n.DDNSRecordType {
	case "v6":
		if v6 == "" {
			return errors.New("DDNS 来源域名没有公网 IPv6 地址")
		}
		updates = append(updates, update{"AAAA", v6})
	case "both":
		if v4 == "" || v6 == "" {
			return errors.New("DDNS 来源域名需要同时解析出公网 IPv4 与 IPv6")
		}
		updates = append(updates, update{"A", v4}, update{"AAAA", v6})
	default:
		if v4 == "" {
			return errors.New("DDNS 来源域名没有公网 IPv4 地址")
		}
		updates = append(updates, update{"A", v4})
	}
	cloudflare := n.cfAPIToken != "" && n.CFZoneID != ""
	newV4, newV6 := n.DDNSLastIP, n.DDNSLastIPv6
	for _, item := range updates {
		var err error
		if cloudflare {
			err = s.updateCloudflareRecordWithProxy(opCtx, n, item.recordType, item.value, proxy)
		} else {
			err = s.updateGenericDDNSWithProxy(opCtx, n, item.recordType, item.value, proxy)
		}
		if err != nil {
			return err
		}
		switch item.recordType {
		case "A":
			newV4 = item.value
		case "AAAA":
			newV6 = item.value
		}
	}
	// Only publish the new addresses after every record update succeeded. A
	// retry with another proxy therefore never leaves a half-updated DDNS row.
	n.DDNSLastIP, n.DDNSLastIPv6 = newV4, newV6
	return nil
}

func resolveExternalSourceIPs(ctx context.Context, domain string, allowPrivate bool) (string, string, error) {
	resolver := &net.Resolver{}
	lookup := func(network string) (string, error) {
		addrs, err := resolver.LookupNetIP(ctx, network, domain)
		if err != nil {
			return "", err
		}
		for _, addr := range addrs {
			addr = addr.Unmap().WithZone("")
			if allowPrivate || publicnet.Allowed(addr) {
				return addr.String(), nil
			}
		}
		return "", errors.New("没有可用的公网地址")
	}
	v4, err4 := lookup("ip4")
	v6, err6 := lookup("ip6")
	if err4 != nil && err6 != nil {
		return "", "", errors.New("DDNS 来源域名解析失败")
	}
	if err4 != nil {
		v4 = ""
	}
	if err6 != nil {
		v6 = ""
	}
	return v4, v6, nil
}

func (s *ExternalNodes) updateGenericDDNS(ctx context.Context, n *ExternalNode, recordType, ip string) error {
	return s.withProxyPool(ctx, n, func(_ context.Context, proxy externalProxyEndpoint) error {
		return s.updateGenericDDNSWithProxy(ctx, n, recordType, ip, proxy)
	})
}

func (s *ExternalNodes) updateGenericDDNSWithProxy(ctx context.Context, n *ExternalNode, recordType, ip string, proxy externalProxyEndpoint) error {
	if n.DDNSUpdateURL == "" {
		return errors.New("DDNS 更新地址未填写")
	}
	target := n.DDNSUpdateURL
	hasIPPlaceholder := strings.Contains(target, "{ip}") || strings.Contains(target, "{ipv4}") || strings.Contains(target, "{ipv6}")
	target = strings.NewReplacer(
		"{ip}", url.QueryEscape(ip), "{ipv4}", url.QueryEscape(ip), "{ipv6}", url.QueryEscape(ip),
		"{domain}", url.QueryEscape(n.DDNSDomain), "{type}", recordType,
	).Replace(target)
	if !hasIPPlaceholder {
		u, err := url.Parse(target)
		if err != nil {
			return errors.New("DDNS 更新地址无效")
		}
		q := u.Query()
		q.Set("ip", ip)
		if !strings.Contains(n.DDNSUpdateURL, "{domain}") {
			q.Set("domain", n.DDNSDomain)
		}
		if !strings.Contains(n.DDNSUpdateURL, "{type}") {
			q.Set("type", recordType)
		}
		u.RawQuery = q.Encode()
		target = u.String()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return errors.New("DDNS 请求创建失败")
	}
	req.Header.Set("User-Agent", "GoBoard-DDNS/1.0")
	client, err := s.externalHTTPClientForProxy(ctx, proxy, n.AllowPrivate)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("DDNS 更新失败：%w", sanitizeExternalHTTPError(err))
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("DDNS 更新失败：HTTP %d", resp.StatusCode)
	}
	return nil
}

func (s *ExternalNodes) updateCloudflareRecord(ctx context.Context, n *ExternalNode, recordType, ip string) error {
	return s.withProxyPool(ctx, n, func(_ context.Context, proxy externalProxyEndpoint) error {
		return s.updateCloudflareRecordWithProxy(ctx, n, recordType, ip, proxy)
	})
}

func (s *ExternalNodes) updateCloudflareRecordWithProxy(ctx context.Context, n *ExternalNode, recordType, ip string, proxy externalProxyEndpoint) error {
	zone := url.PathEscape(n.CFZoneID)
	query := url.Values{"type": {recordType}, "name": {n.DDNSDomain}}
	path := "/zones/" + zone + "/dns_records?" + query.Encode()
	var list struct {
		Success bool `json:"success"`
		Result  []struct {
			ID string `json:"id"`
		} `json:"result"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := s.cloudflareRequestWithProxy(ctx, http.MethodGet, path, n.cfAPIToken, nil, &list, proxy); err != nil {
		return err
	}
	if !list.Success {
		return errors.New("Cloudflare 查询记录未成功")
	}
	body := map[string]any{"type": recordType, "name": n.DDNSDomain, "content": ip, "ttl": 120, "proxied": false}
	var result struct {
		Success bool `json:"success"`
	}
	if len(list.Result) > 0 {
		path = "/zones/" + zone + "/dns_records/" + url.PathEscape(list.Result[0].ID)
		if err := s.cloudflareRequestWithProxy(ctx, http.MethodPatch, path, n.cfAPIToken, body, &result, proxy); err != nil {
			return err
		}
	} else if err := s.cloudflareRequestWithProxy(ctx, http.MethodPost, "/zones/"+zone+"/dns_records", n.cfAPIToken, body, &result, proxy); err != nil {
		return err
	}
	if !result.Success {
		return errors.New("Cloudflare 更新记录未成功")
	}
	return nil
}

func (s *ExternalNodes) cloudflareRequest(ctx context.Context, method, path, token string, body any, out any) error {
	return s.cloudflareRequestWithProxy(ctx, method, path, token, body, out, externalProxyEndpoint{})
}

func (s *ExternalNodes) cloudflareRequestWithProxy(ctx context.Context, method, path, token string, body any, out any, proxy externalProxyEndpoint) error {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, cloudflareAPIBase+path, reader)
	if err != nil {
		return errors.New("Cloudflare 请求创建失败")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "GoBoard-DDNS/1.0")
	client, err := s.externalHTTPClientForProxy(ctx, proxy, false)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("Cloudflare 请求失败：%w", sanitizeExternalHTTPError(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return fmt.Errorf("Cloudflare API 返回 HTTP %d", resp.StatusCode)
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out); err != nil {
		return errors.New("Cloudflare 响应解析失败")
	}
	return nil
}

// externalHTTPClient reuses two bounded transports. Creating a fresh transport
// per probe left idle connections and their goroutines behind; per-request
// deadlines still come from the context and from the 10-second client timeout.
func externalHTTPClient(_ context.Context, allowPrivate bool) *http.Client {
	if allowPrivate {
		return externalPrivateHTTPClient
	}
	return externalPublicHTTPClient
}

var (
	externalPublicHTTPClient  = newExternalHTTPClient(false)
	externalPrivateHTTPClient = newExternalHTTPClient(true)
)

func newExternalHTTPClient(allowPrivate bool) *http.Client {
	transport := publicnet.NewTransport()
	if allowPrivate {
		if base, ok := http.DefaultTransport.(*http.Transport); ok {
			transport = base.Clone()
		} else {
			transport = &http.Transport{}
		}
	}
	// Never use HTTP_PROXY/HTTPS_PROXY for node probes or DDNS calls.
	transport.Proxy = nil
	return &http.Client{
		Timeout:   10 * time.Second,
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func sanitizeExternalHTTPError(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.Err != nil {
		return urlErr.Err
	}
	return err
}

func truncateExternalError(err error) string {
	if err == nil {
		return ""
	}
	text := err.Error()
	text = strings.ToValidUTF8(text, "")
	if len([]rune(text)) > 512 {
		text = string([]rune(text)[:512])
	}
	return text
}

func shouldResyncAfterHealthFailure(n *ExternalNode) bool {
	return n != nil && n.DDNSEnabled && n.HealthFailCount == 2
}

func (s *ExternalNodes) checkHealthLocked(ctx context.Context, n *ExternalNode) error {
	cfg := s.externalCfg()
	now := s.now().UTC()
	timeout := time.Duration(n.HealthTimeoutMS) * time.Millisecond
	if timeout < 500*time.Millisecond {
		timeout = time.Duration(cfg.TimeoutMillis) * time.Millisecond
	}
	opCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	latency, err := s.probeExternalHealth(opCtx, n, timeout)
	n.HealthLastCheckAt = &now
	n.HealthLastLatencyMS = latency
	configError := isExternalProbeConfigError(err)
	if err != nil {
		if configError {
			// Missing proxy cores / unsupported config are runtime configuration
			// issues. Keep the node out of alarm and never trigger a DDNS IP change.
			latency = 0
			n.HealthLastLatencyMS = 0
			n.HealthState, n.HealthAlert, n.HealthFailCount = "config_error", false, 0
			n.HealthNextRetryAt = nil
		} else {
			n.HealthFailCount++
			n.HealthState = "retrying"
			if n.HealthFailCount >= 3 {
				n.HealthState, n.HealthAlert = "alert", true
			}
			seconds := n.HealthInterval
			if seconds < 15 {
				seconds = cfg.HealthIntervalSeconds
			}
			if seconds < 15 {
				seconds = 15
			}
			next := now.Add(time.Duration(seconds) * time.Second)
			n.HealthNextRetryAt = &next
		}
		n.HealthLastError = truncateExternalError(err)
	} else {
		n.HealthState, n.HealthAlert, n.HealthFailCount, n.HealthLastError, n.HealthNextRetryAt = "online", false, 0, "", nil
	}
	_, updateErr := s.store.DB.ExecContext(ctx, `UPDATE v2_server_external SET
		health_state = ?, health_alert = ?, health_fail_count = ?, health_last_check_at = ?,
		health_last_latency_ms = ?, health_last_error = ?, health_next_retry_at = ? WHERE id = ?`,
		n.HealthState, n.HealthAlert, n.HealthFailCount, now, latency, n.HealthLastError, n.HealthNextRetryAt, n.ID)
	s.recordHealthCheck(ctx, n.ID, now, err == nil, n.HealthState, latency, n.HealthLastError)
	if updateErr != nil && err == nil {
		return updateErr
	}
	// 只在连续失败达到 2 次时触发一次 DoH/DDNS 同步，避免网络抖动导致 IP
	// 频繁切换；后续失败由周期同步和告警状态继续处理。
	if err != nil && !configError && shouldResyncAfterHealthFailure(n) {
		if syncErr := s.syncDDNSLocked(ctx, n, externalDDNSTriggerAutoHealth); syncErr != nil {
			slog.WarnContext(ctx, "外部节点连续健康检查失败后同步 DDNS 失败", "node", n.ID, "err", syncErr)
		}
	}
	return err
}

const defaultExternalHealthURL = "http://cp.cloudflare.com/generate_204"

func normalizedExternalHealthMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "url", "http":
		return "url"
	case "icmp":
		return "icmp"
	default:
		return "tcp"
	}
}

func (s *ExternalNodes) probeExternalNode(ctx context.Context, n *ExternalNode, timeout time.Duration) error {
	return s.probeExternalNodeHost(ctx, n, externalNodeProbeHost(n), timeout)
}

// probeExternalNodeHost runs one probe against an explicit host. The
// dual-stack monitor calls it once per address family with the same timeout.
func (s *ExternalNodes) probeExternalNodeHost(ctx context.Context, n *ExternalNode, host string, timeout time.Duration) error {
	mode := normalizedExternalHealthMode(n.HealthMode)
	if mode == "icmp" {
		return probeExternalICMP(ctx, host, n.Port, n.AllowPrivate, timeout)
	}
	if mode == "url" {
		target := strings.TrimSpace(n.HealthURL)
		if target == "" {
			if n.HealthMode == "http" {
				// 旧版 http 模式没有填写地址时保持原有行为：探测节点自身。
				scheme := "https"
				if n.AllowPrivate {
					scheme = "http"
				}
				return probeExternalURLDirect(ctx, scheme+"://"+net.JoinHostPort(host, strconv.Itoa(int(n.Port)))+"/", n.AllowPrivate)
			}
			target = defaultExternalHealthURL
		}
		return externalURLProbe(ctx, n, host, target, timeout)
	}
	return probeExternalTCP(ctx, host, n.Port, n.AllowPrivate, timeout)
}

// externalNodeProbeHost picks the address the health check should use. For
// dual-stack nodes prefer the last known IPv4, falling back to IPv6.
func externalNodeProbeHost(n *ExternalNode) string {
	host := n.Host
	if !n.DDNSEnabled {
		return host
	}
	switch n.DDNSRecordType {
	case "v6":
		if n.DDNSLastIPv6 != "" {
			return n.DDNSLastIPv6
		}
	case "both":
		if n.DDNSLastIP != "" {
			return n.DDNSLastIP
		}
		if n.DDNSLastIPv6 != "" {
			return n.DDNSLastIPv6
		}
	default:
		if n.DDNSLastIP != "" {
			return n.DDNSLastIP
		}
	}
	if n.DDNSDomain != "" {
		return n.DDNSDomain
	}
	return host
}

func externalNodeProbeInput(n *ExternalNode, host string) ExternalNodeInput {
	cfg := n.Config
	cfg.Port = int(n.Port)
	return ExternalNodeInput{
		Name:         n.Name,
		Protocol:     n.Protocol,
		Host:         host,
		Port:         n.Port,
		Config:       cfg,
		Client:       n.Client,
		AllowPrivate: n.AllowPrivate,
	}
}

func probeExternalURLDirect(ctx context.Context, target string, allowPrivate bool) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return errors.New("健康检查请求创建失败")
	}
	req.Header.Set("User-Agent", "GoBoard-Health/1.0")
	resp, err := externalHTTPClient(ctx, allowPrivate).Do(req)
	if err != nil {
		return fmt.Errorf("健康检查失败：%w", sanitizeExternalHTTPError(err))
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		return nil
	}
	return fmt.Errorf("健康检查失败：HTTP %d", resp.StatusCode)
}

// externalURLProbe is replaceable in tests so URL health behavior can be
// exercised without requiring a real mihomo / sing-box binary.
var externalURLProbe = probeExternalURLThroughNode

func probeExternalURLThroughNode(ctx context.Context, n *ExternalNode, host, target string, timeout time.Duration) error {
	input := externalNodeProbeInput(n, host)
	acqCtx, cancelAcquire := context.WithTimeout(ctx, nodeProxyBridgeStartTimeout+3*time.Second)
	defer cancelAcquire()
	local, err := defaultNodeProxyBridge.AcquireConfig(acqCtx, input)
	if err != nil {
		return newExternalProbeConfigError(fmt.Errorf("无法启动 URL 测速代理核心：%w", err))
	}
	client, err := newExternalProxyHTTPClient(ctx, local, timeout, true, n.AllowPrivate)
	if err != nil {
		return newExternalProbeConfigError(fmt.Errorf("无法创建 URL 测速客户端：%w", err))
	}
	// 3xx 也视为节点可用；不跟随跳转，避免测速地址的跳转目标影响判断。
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return newExternalProbeConfigError(errors.New("URL 测速地址无效"))
	}
	req.Header.Set("User-Agent", "GoBoard-Health/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("URL 测速失败：%w", sanitizeExternalHTTPError(err))
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		return nil
	}
	return fmt.Errorf("URL 测速失败：HTTP %d", resp.StatusCode)
}

func probeExternalTCP(ctx context.Context, host string, port int32, allowPrivate bool, timeout time.Duration) error {
	dialer := &net.Dialer{Timeout: timeout}
	if !allowPrivate {
		dialer.Control = func(_, address string, _ syscall.RawConn) error {
			addr, err := netip.ParseAddrPort(address)
			if err != nil || !publicnet.Allowed(addr.Addr()) {
				return publicnet.ErrPrivate
			}
			return nil
		}
	}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(int(port))))
	if err != nil {
		return fmt.Errorf("健康检查失败：%w", sanitizeExternalHTTPError(err))
	}
	_ = conn.Close()
	return nil
}
