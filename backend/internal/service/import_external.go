package service

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"goboard/internal/legacy"
	"goboard/internal/node"
)

// UnmappedExternalNode is one v2_server_external row that cannot be converted
// safely. The config is kept as text (not interpolated) for the admin report.
type UnmappedExternalNode struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Reason    string `json:"reason"`
	RawConfig string `json:"raw_config,omitempty"`
}

type legacyExternalConfig struct {
	Protocol          string                    `json:"protocol"`
	Host              string                    `json:"host"`
	Port              int                       `json:"port"`
	Auth              legacyExternalAuth        `json:"auth"`
	Network           string                    `json:"network"`
	NetworkSettings   map[string]any            `json:"network_settings"`
	TLS               int                       `json:"tls"`
	TLSSettings       legacyExternalTLSSettings `json:"tls_settings"`
	Flow              string                    `json:"flow"`
	Cipher            string                    `json:"cipher"`
	Obfs              string                    `json:"obfs"`
	ObfsPassword      string                    `json:"obfs_password"`
	CongestionControl string                    `json:"congestion_control"`
	UDPRelayMode      string                    `json:"udp_relay_mode"`
	DisableSNI        int                       `json:"disable_sni"`
	ZeroRTTHandshake  int                       `json:"zero_rtt_handshake"`
}

type legacyExternalAuth struct {
	UUID     string `json:"uuid"`
	Password string `json:"password"`
	Username string `json:"username"`
}

type legacyExternalTLSSettings struct {
	ServerName    string `json:"server_name"`
	AllowInsecure int    `json:"allow_insecure"`
	Fingerprint   string `json:"fingerprint"`
	PublicKey     string `json:"public_key"`
	ShortID       string `json:"short_id"`
}

// importExternalNodes converts the basic YouyiBoard/V3Board external node
// record into GoBoard's node.Config+Client document. Unknown structures are
// reported instead of failing the whole migration.
func (r *importRun) importExternalNodes() error {
	return r.optional("外部节点", "v2_server_external", []string{"name", "config"}, func(row legacy.Row) (bool, error) {
		nodeConfig, reason := convertLegacyExternalNode(row)
		id, name, raw := row.Int("id"), clip(row.Text("name"), 255), row.Text("config")
		if reason != "" {
			r.report.UnmappedExternal = append(r.report.UnmappedExternal, UnmappedExternalNode{
				ID: id, Name: name, Reason: reason, RawConfig: raw,
			})
			return false, nil
		}
		if name == "" {
			name = fmt.Sprintf("外部节点 %d", id)
		}
		groups, plans := legacyIDs(row, "group_id"), legacyIDs(row, "plan_ids")
		groups, _ = filterLegacyIDs(groups, r.groups)
		plans, _ = filterLegacyIDs(plans, r.plans)
		if len(groups) != len(legacyIDs(row, "group_id")) || len(plans) != len(legacyIDs(row, "plan_ids")) {
			r.report.note("外部节点引用了不存在的权限组/套餐，已移除该引用", fmt.Sprintf("外部节点 %d", id))
		}
		body, err := json.Marshal(nodeConfig)
		if err != nil {
			return false, err
		}
		groupsJSON, err := json.Marshal(groups)
		if err != nil {
			return false, err
		}
		plansJSON, err := json.Marshal(plans)
		if err != nil {
			return false, err
		}
		ddnsDomain := clip(row.Text("ddns_domain"), 253)
		ddnsSource := clip(row.Text("ddns_source_domain"), 253)
		ddnsUpdate := clip(row.Text("ddns_update_url"), 512)
		cfToken := clip(row.Text("cf_api_token"), 255)
		cfZone := clip(row.Text("cf_zone_id"), 64)
		ddnsEnabled := row.Bool("ddns_enabled")
		if ddnsEnabled && (ddnsDomain == "" || ddnsSource == "" || (cfToken == "" && ddnsUpdate == "")) {
			ddnsEnabled = false
			r.report.note("外部节点的 DDNS 配置不完整，已关闭 DDNS 后导入", fmt.Sprintf("外部节点 %d", id))
		}
		recordType := strings.ToLower(strings.TrimSpace(row.Text("ddns_record_type")))
		if recordType != "v4" && recordType != "v6" && recordType != "both" {
			recordType = "v4"
		}
		ddnsInterval := int(row.Int("ddns_interval"))
		if ddnsInterval < 1 {
			ddnsInterval = 360
		}
		if ddnsInterval > 525600 {
			ddnsInterval = 525600
		}
		healthInterval := int(row.Int("ddns_check_interval"))
		if healthInterval < 15 {
			healthInterval = 60
		}
		if healthInterval > 3600 {
			healthInterval = 3600
		}
		healthMode := "tcp"
		switch strings.ToLower(strings.TrimSpace(row.Text("ddns_health_mode"))) {
		case "url", "url_test", "http":
			healthMode = "url"
		case "icmp":
			healthMode = "icmp"
		case "tcp", "":
			healthMode = "tcp"
		}
		healthURL := clip(row.Text("ddns_test_url"), 512)
		visible := true
		if row.Has("show") {
			visible = row.Bool("show")
		}
		proxyDNS := clip(row.Text("proxy_dns_server"), 512)
		proxyURL := clip(row.Text("proxy_dns_socks5"), 4096)
		if _, err := r.tx.ExecContext(r.ctx, `INSERT INTO v2_server_external
			(name, group_ids, plan_ids, config, visible, sort, allow_private,
			 ddns_enabled, ddns_domain, ddns_source_domain, ddns_update_url, doh_conf_url, proxy_dns_url, proxy_url,
			 cf_api_token, cf_zone_id, ddns_record_type, ddns_interval,
			 health_enabled, health_mode, health_url, health_interval, health_timeout_ms)
			VALUES (?, ?, ?, ?, ?, ?, FALSE, ?, ?, ?, ?, '', ?, ?, ?, ?, ?, ?, TRUE, ?, ?, ?, ?)`,
			name, string(groupsJSON), string(plansJSON), string(body), visible, row.Int("sort"),
			ddnsEnabled, ddnsDomain, ddnsSource, ddnsUpdate, proxyDNS, proxyURL,
			cfToken, cfZone, recordType, ddnsInterval, healthMode, healthURL, healthInterval, 3000); err != nil {
			return false, err
		}
		return true, nil
	})
}

func filterLegacyIDs[T any](ids []int64, exists map[int64]T) ([]int64, int) {
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if _, ok := exists[id]; ok {
			out = append(out, id)
		}
	}
	return out, len(ids) - len(out)
}

func convertLegacyExternalNode(row legacy.Row) (externalNodeConfig, string) {
	var legacyCfg legacyExternalConfig
	decoder := json.NewDecoder(strings.NewReader(row.Text("config")))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&legacyCfg); err != nil {
		// The DisallowUnknownFields decoder is too strict for forks that add
		// harmless fields; retry with the known fields only.
		if err := json.Unmarshal([]byte(row.Text("config")), &legacyCfg); err != nil {
			return externalNodeConfig{}, "config JSON 无法解析"
		}
	}
	protocol, ok := legacyExternalProtocol(legacyCfg.Protocol)
	if !ok {
		return externalNodeConfig{}, "不支持的协议 " + legacyCfg.Protocol
	}
	host := strings.TrimSpace(legacyCfg.Host)
	port := legacyCfg.Port
	if host == "" || port < 1 || port > 65535 {
		return externalNodeConfig{}, "host/port 不完整"
	}
	network, ok := legacyExternalNetwork(protocol, legacyCfg.Network)
	if !ok {
		return externalNodeConfig{}, "不支持的传输方式 " + legacyCfg.Network
	}
	tlsType := legacyExternalTLSType(protocol, legacyCfg.TLS)
	cfg := node.Config{
		Port:              port,
		Flow:              legacyCfg.Flow,
		Cipher:            legacyCfg.Cipher,
		ObfsPassword:      legacyCfg.ObfsPassword,
		CongestionControl: legacyCfg.CongestionControl,
		UDPRelayMode:      legacyCfg.UDPRelayMode,
		DisableSNI:        legacyCfg.DisableSNI != 0,
		ZeroRTTHandshake:  legacyCfg.ZeroRTTHandshake != 0,
	}
	if protocol == node.Mieru || protocol == node.Naive {
		cfg.Transport = strings.ToUpper(network)
	}
	if protocol == node.Hysteria {
		cfg.Version = 2
	}
	if legacyCfg.Obfs != "" {
		switch strings.ToLower(legacyCfg.Obfs) {
		case "http", "simple_obfs_http":
			cfg.Obfs = node.ObfsHTTP
		case "none", "plain", "simple_obfs_plain":
			cfg.Obfs = node.ObfsPlain
		case "tls", "simple_obfs_tls":
			cfg.Obfs = node.ObfsTLS
		case "salamander":
			cfg.Obfs = node.ObfsSalamander
		default:
			return externalNodeConfig{}, "不支持的混淆方式 " + legacyCfg.Obfs
		}
	}
	cfg.TLSType = tlsType
	if network != "udp" && network != "" && protocol != node.Shadowsocks && protocol != node.Mieru && protocol != node.Naive {
		cfg.StreamType = legacyExternalStream(network)
	}
	path := externalNetworkString(legacyCfg.NetworkSettings, "path")
	hostHeader := externalNetworkHost(legacyCfg.NetworkSettings)
	if path == "" {
		path = "/"
	}
	serviceName := externalNetworkString(legacyCfg.NetworkSettings, "serviceName", "service_name")
	client := node.Client{
		SNI:              legacyCfg.TLSSettings.ServerName,
		Fingerprint:      legacyCfg.TLSSettings.Fingerprint,
		AllowInsecure:    legacyCfg.TLSSettings.AllowInsecure != 0,
		FixedUUID:        legacyCfg.Auth.UUID,
		FixedPassword:    legacyCfg.Auth.Password,
		FixedUsername:    legacyCfg.Auth.Username,
		RealityPublicKey: legacyCfg.TLSSettings.PublicKey,
		RealityShortID:   legacyCfg.TLSSettings.ShortID,
	}
	if legacyCfg.TLSSettings.ServerName != "" && tlsType == node.TLSReality {
		cfg.ServerNames = []string{legacyCfg.TLSSettings.ServerName}
	}
	switch network {
	case "ws", "http":
		cfg.Path = path
		client.Host = hostHeader
	case "grpc":
		cfg.ServiceName = serviceName
	case "xhttp":
		settings := &node.XHTTPSettings{Path: path, Host: hostHeader, Mode: externalNetworkString(legacyCfg.NetworkSettings, "mode")}
		if settings.Mode == "" {
			settings.Mode = "auto"
		}
		if extra, exists := legacyCfg.NetworkSettings["extra"]; exists && extra != nil {
			raw, err := json.Marshal(extra)
			if err == nil {
				var parsed node.XHTTPExtra
				if err := json.Unmarshal(raw, &parsed); err == nil {
					settings.Extra = &parsed
				} else {
					return externalNodeConfig{}, "XHTTP extra 结构无法转换"
				}
			}
		}
		cfg.XHTTPSettings = settings
	}
	config, err := normalizeExternalConfig(protocol, host, int32(port), cfg, client)
	if err != nil {
		return externalNodeConfig{}, err.Error()
	}
	return config, ""
}

func legacyExternalProtocol(raw string) (node.Protocol, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "vless":
		return node.VLess, true
	case "vmess":
		return node.VMess, true
	case "trojan":
		return node.Trojan, true
	case "shadowsocks":
		return node.Shadowsocks, true
	case "hysteria", "hysteria2", "hy2":
		return node.Hysteria, true
	case "tuic":
		return node.TUIC, true
	case "anytls":
		return node.AnyTLS, true
	case "naive":
		return node.Naive, true
	case "mieru":
		return node.Mieru, true
	case "socks":
		return node.Socks, true
	default:
		return "", false
	}
}

// legacyExternalNetwork normalizes aliases and validates the transport against
// the protocol, matching the YouyiBoard external-node semantics.
func legacyExternalNetwork(protocol node.Protocol, raw string) (string, bool) {
	network := strings.ToLower(strings.TrimSpace(raw))
	switch network {
	case "", "tcp":
		if protocol == node.Hysteria || protocol == node.TUIC {
			network = "udp"
		} else {
			network = "tcp"
		}
	case "udp":
		network = "udp"
	case "h2":
		network = "http"
	case "splithttp":
		network = "xhttp"
	case "httpupgrade":
		return "", false
	}
	var allowed []string
	switch protocol {
	case node.VLess, node.VMess:
		allowed = []string{"tcp", "ws", "grpc", "http", "xhttp"}
	case node.Trojan:
		allowed = []string{"tcp", "ws", "grpc"}
	case node.AnyTLS:
		allowed = []string{"tcp"}
	case node.Shadowsocks:
		allowed = []string{"tcp"}
	case node.Hysteria, node.TUIC:
		allowed = []string{"udp"}
	case node.Naive, node.Mieru:
		allowed = []string{"tcp", "udp"}
	case node.Socks:
		allowed = []string{"tcp"}
	default:
		return "", false
	}
	if !slices.Contains(allowed, network) {
		return "", false
	}
	return network, true
}

func legacyExternalTLSType(protocol node.Protocol, raw int) string {
	switch protocol {
	case node.Shadowsocks, node.Mieru:
		return ""
	case node.Trojan, node.Hysteria, node.TUIC, node.AnyTLS, node.Naive:
		if raw == 0 {
			raw = 1
		}
	}
	switch raw {
	case 2:
		return node.TLSReality
	case 1:
		return node.TLS
	default:
		return node.TLSNone
	}
}

func legacyExternalStream(network string) string {
	switch network {
	case "tcp":
		return node.StreamTCP
	case "ws":
		return node.StreamWS
	case "grpc":
		return node.StreamGRPC
	case "http":
		return node.StreamHTTP
	case "xhttp":
		return node.StreamXHTTP
	default:
		return ""
	}
}

func externalNetworkString(settings map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := settings[key]; ok {
			if text, ok := value.(string); ok {
				return strings.TrimSpace(text)
			}
		}
	}
	return ""
}

func externalNetworkHost(settings map[string]any) string {
	if headers, ok := settings["headers"].(map[string]any); ok {
		for key, value := range headers {
			if strings.EqualFold(key, "host") {
				if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
					return strings.TrimSpace(text)
				}
			}
		}
	}
	return externalNetworkString(settings, "host")
}
