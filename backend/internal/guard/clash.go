package guard

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/goccy/go-yaml"

	"goboard/internal/node"
	"goboard/internal/store/db"
	"goboard/internal/yamlcheck"
)

type clashDocument struct {
	Proxies []map[string]any `yaml:"proxies"`
}

// ParseClash parses a Clash YAML subscription into target server rows. The returned
// rows carry per-node fixed credentials in node.Client so the normal target
// subscription renderers can output them without using the panel user's UUID.
func ParseClash(content []byte) ([]db.Server, error) {
	if len(content) > maxFetchBytes {
		return nil, fmt.Errorf("外部 Clash 订阅超过 %d 字节", maxFetchBytes)
	}
	if err := yamlcheck.Check(content, maxFetchBytes, "外部 Clash 订阅"); err != nil {
		return nil, err
	}
	var doc clashDocument
	if err := yaml.Unmarshal(content, &doc); err != nil {
		return nil, fmt.Errorf("解析外部 Clash 订阅失败: %w", err)
	}
	out := make([]db.Server, 0, len(doc.Proxies))
	for _, proxy := range doc.Proxies {
		if s, ok := parseProxy(proxy); ok {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("外部 Clash 订阅中没有可用节点")
	}
	return out, nil
}

func parseProxy(m map[string]any) (db.Server, bool) {
	typ := strings.ToLower(asString(m["type"]))
	name := strings.TrimSpace(asString(m["name"]))
	host := strings.TrimSpace(asString(m["server"]))
	if name == "" {
		name = host
	}
	port := asInt(m["port"])
	if host == "" || port < 1 || port > 65535 {
		return db.Server{}, false
	}
	s := db.Server{
		Name: name, Host: host, Port: int32(port), Visible: true, Enabled: true, RatePercent: 100,
	}
	s.Config = node.Config{Port: port, StreamType: node.StreamTCP, TLSType: node.TLSNone}
	sni := firstString(m, "sni", "servername", "server-name")
	if sni == "" {
		sni = host
	}
	client := node.Client{SNI: sni, AllowInsecure: asBool(m["skip-cert-verify"])}
	if alpn := asALPN(m["alpn"]); len(alpn) > 0 {
		client.ALPN = alpn
	}
	if fp := strings.TrimSpace(asString(m["client-fingerprint"])); fp != "" {
		client.Fingerprint = fp
	}
	tls := asBool(m["tls"])
	reality := asMap(m["reality-opts"])
	if len(reality) > 0 {
		tls = true
		s.Config.TLSType = node.TLSReality
		s.Config.ServerNames = []string{sni}
		client.RealityPublicKey = firstString(reality, "public-key", "public_key")
		client.RealityShortID = firstString(reality, "short-id", "short_id")
		if client.RealityPublicKey == "" {
			return db.Server{}, false
		}
	} else if tls {
		s.Config.TLSType = node.TLS
	}
	network := strings.ToLower(strings.TrimSpace(asString(m["network"])))
	stream, path, svc, wsHost := parseTransport(network, m)
	if stream == "" {
		return db.Server{}, false
	}
	s.Config.StreamType = stream
	s.Config.Path = path
	s.Config.ServiceName = svc
	if wsHost != "" {
		client.Host = wsHost
	}
	applyXHTTP(&s.Config, network, m)
	switch typ {
	case "ss", "shadowsocks":
		cipher := strings.TrimSpace(asString(m["cipher"]))
		password := asString(m["password"])
		if cipher == "" || password == "" {
			return db.Server{}, false
		}
		s.Config.Cipher = cipher
		s.Config.Obfs = node.ObfsPlain
		plugin := strings.ToLower(strings.TrimSpace(asString(m["plugin"])))
		if plugin == "obfs" || plugin == "simple-obfs" {
			opts := asMap(m["plugin-opts"])
			switch strings.ToLower(asString(opts["mode"])) {
			case "http":
				s.Config.Obfs = node.ObfsHTTP
			case "tls":
				s.Config.Obfs = node.ObfsTLS
			default:
				return db.Server{}, false
			}
			s.Config.Host = firstString(opts, "host", "obfs-host")
		} else if plugin != "" {
			// v2ray-plugin and other Shadowsocks plugins are not representable by target.
			return db.Server{}, false
		}
		client.FixedPassword = password
		client.SNI = ""
		client.ALPN = nil
		client.AllowInsecure = false
		s.Protocol = node.Shadowsocks
		s.Config.TLSType = node.TLSNone
	case "vmess":
		uuid := strings.TrimSpace(asString(m["uuid"]))
		if uuid == "" {
			return db.Server{}, false
		}
		client.FixedUUID = uuid
		s.Protocol = node.VMess
	case "vless":
		uuid := strings.TrimSpace(asString(m["uuid"]))
		if uuid == "" {
			return db.Server{}, false
		}
		client.FixedUUID = uuid
		s.Config.Flow = strings.TrimSpace(asString(m["flow"]))
		if enc := strings.TrimSpace(asString(m["encryption"])); enc != "" && enc != "none" {
			client.Encryption = enc
		}
		s.Protocol = node.VLess
	case "trojan":
		password := asString(m["password"])
		if password == "" {
			return db.Server{}, false
		}
		client.FixedPassword = password
		if s.Config.TLSType == node.TLSNone {
			s.Config.TLSType = node.TLS
		}
		s.Protocol = node.Trojan
	case "hysteria2", "hy2":
		password := asString(m["password"])
		if password == "" {
			return db.Server{}, false
		}
		client.FixedPassword = password
		s.Config.StreamType = ""
		s.Config.TLSType = node.TLS
		s.Config.Obfs = ""
		s.Config.ObfsPassword = ""
		if obfs := strings.ToLower(strings.TrimSpace(asString(m["obfs"]))); obfs == node.ObfsSalamander {
			s.Config.Obfs = node.ObfsSalamander
			s.Config.ObfsPassword = asString(m["obfs-password"])
		}
		client.UpMbps = parseMbps(m["up"])
		client.DownMbps = parseMbps(m["down"])
		if ports := strings.TrimSpace(asString(m["ports"])); ports != "" {
			client.Ports = ports
		}
		s.Protocol = node.Hysteria
	case "anytls":
		password := asString(m["password"])
		if password == "" {
			return db.Server{}, false
		}
		client.FixedPassword = password
		s.Config.TLSType = node.TLS
		s.Protocol = node.AnyTLS
	case "socks5", "socks":
		client.FixedUsername = asString(m["username"])
		client.FixedPassword = asString(m["password"])
		if tls {
			s.Config.TLSType = node.TLS
		}
		s.Protocol = node.Socks
	case "mieru":
		client.FixedUsername = asString(m["username"])
		client.FixedPassword = asString(m["password"])
		s.Config.Transport = strings.ToUpper(asString(m["transport"]))
		if s.Config.Transport == "" {
			s.Config.Transport = node.TransportTCP
		}
		s.Protocol = node.Mieru
	case "tuic":
		uuid := strings.TrimSpace(asString(m["uuid"]))
		password := asString(m["password"])
		if uuid == "" {
			return db.Server{}, false
		}
		if password == "" {
			password = uuid
		}
		client.FixedUUID, client.FixedPassword = uuid, password
		s.Config.StreamType = ""
		s.Config.TLSType = node.TLS
		s.Config.CongestionControl = firstString(m, "congestion-controller", "congestion_control")
		if s.Config.CongestionControl == "" {
			s.Config.CongestionControl = "cubic"
		}
		s.Config.UDPRelayMode = firstString(m, "udp-relay-mode", "udp_relay_mode")
		if s.Config.UDPRelayMode == "" {
			s.Config.UDPRelayMode = "native"
		}
		s.Config.ZeroRTTHandshake = asBool(m["reduce-rtt"]) || asBool(m["zero_rtt_handshake"])
		s.Config.DisableSNI = asBool(m["disable-sni"]) || asBool(m["disable_sni"])
		if alpn := asALPN(m["alpn"]); len(alpn) > 0 {
			client.ALPN = alpn
		}
		s.Protocol = node.TUIC
	case "naive":
		username, password := asString(m["username"]), asString(m["password"])
		if username == "" || password == "" {
			return db.Server{}, false
		}
		client.FixedUsername, client.FixedPassword = username, password
		s.Config.StreamType = ""
		s.Config.TLSType = node.TLS
		s.Config.Transport = node.TransportTCP
		if asBool(m["quic"]) || strings.EqualFold(asString(m["network"]), "udp") {
			s.Config.Transport = node.TransportUDP
			s.Config.CongestionControl = firstString(m, "quic-congestion-control", "congestion_control")
			if s.Config.CongestionControl == "" {
				s.Config.CongestionControl = "bbr"
			}
		}
		s.Protocol = node.Naive
	case "hysteria":
		password := firstString(m, "auth-str", "auth_str", "auth")
		if password == "" {
			return db.Server{}, false
		}
		client.FixedPassword = password
		s.Config.StreamType = ""
		s.Config.TLSType = node.TLS
		s.Config.UpMbps = parseMbps(m["up"])
		s.Config.DownMbps = parseMbps(m["down"])
		if obfs := firstString(m, "obfs"); obfs != "" {
			s.Config.Obfs = "xplus"
			s.Config.ObfsPassword = obfs
		}
		s.Protocol = node.Hysteria1
	case "ssr":
		cipher, password := asString(m["cipher"]), asString(m["password"])
		protocol := firstString(m, "protocol")
		obfs := firstString(m, "obfs")
		if cipher == "" || password == "" || protocol == "" || obfs == "" {
			return db.Server{}, false
		}
		client.FixedPassword = password
		s.Config.StreamType = ""
		s.Config.TLSType = node.TLSNone
		s.Config.Cipher = cipher
		s.Config.SSRProtocol, s.Config.SSRObfs = protocol, obfs
		s.Config.SSRProtocolParam = firstString(m, "protocol-param", "protocol_param")
		s.Config.SSRObfsParam = firstString(m, "obfs-param", "obfs_param")
		s.Protocol = node.SSR
	case "wireguard":
		privateKey := firstString(m, "private-key", "private_key")
		publicKey := firstString(m, "public-key", "public_key", "peer-public-key", "peer_public_key")
		if privateKey == "" || publicKey == "" {
			return db.Server{}, false
		}
		s.Config.StreamType = ""
		s.Config.TLSType = node.TLSNone
		s.Config.WireGuardPrivateKey = privateKey
		s.Config.WireGuardPeerPublicKey = publicKey
		s.Config.WireGuardPresharedKey = firstString(m, "preshared-key", "preshared_key", "pre-shared-key")
		s.Config.WireGuardAddress = asStrings(m["ip"])
		if len(s.Config.WireGuardAddress) == 0 {
			s.Config.WireGuardAddress = asStrings(m["address"])
		}
		if len(s.Config.WireGuardAddress) == 0 {
			return db.Server{}, false
		}
		s.Config.WireGuardMTU = asInt(m["mtu"])
		if s.Config.WireGuardMTU == 0 {
			s.Config.WireGuardMTU = 1420
		}
		for _, value := range asStrings(m["reserved"]) {
			if n, err := strconv.Atoi(value); err == nil && n >= 0 && n <= 255 {
				s.Config.WireGuardReserved = append(s.Config.WireGuardReserved, n)
			}
		}
		s.Protocol = node.WireGuard
	default:
		return db.Server{}, false
	}
	if !protocolUsesStream(s.Protocol) {
		s.Config.StreamType = ""
		s.Config.Path = ""
		s.Config.ServiceName = ""
		s.Config.XHTTPSettings = nil
	}
	if !protocolUsesTLSField(s.Protocol) {
		s.Config.TLSType = ""
	}
	s.Client = client
	return s, true
}

func protocolUsesStream(p node.Protocol) bool {
	switch p {
	case node.VMess, node.VLess, node.Trojan:
		return true
	default:
		return false
	}
}

func protocolUsesTLSField(p node.Protocol) bool {
	switch p {
	case node.VMess, node.VLess, node.Trojan, node.AnyTLS, node.Socks:
		return true
	default:
		return false
	}
}

func parseTransport(network string, m map[string]any) (stream, path, service, host string) {
	switch network {
	case "", "tcp":
		return node.StreamTCP, "", "", ""
	case "ws":
		opts := asMap(m["ws-opts"])
		path = asString(opts["path"])
		if path == "" {
			path = "/"
		}
		return node.StreamWS, path, "", firstString(asMap(opts["headers"]), "Host", "host")
	case "grpc":
		opts := asMap(m["grpc-opts"])
		return node.StreamGRPC, "", firstString(opts, "grpc-service-name", "serviceName", "service_name"), ""
	case "h2":
		opts := asMap(m["h2-opts"])
		path = asString(opts["path"])
		if path == "" {
			path = "/"
		}
		return node.StreamH2, path, "", firstString(opts, "host", "Host")
	case "http":
		opts := asMap(m["http-opts"])
		path = firstString(opts, "path")
		if path == "" {
			path = "/"
		}
		return node.StreamHTTP, path, "", firstString(asMap(opts["headers"]), "Host", "host")
	case "xhttp":
		opts := asMap(m["xhttp-opts"])
		path = asString(opts["path"])
		if path == "" {
			path = "/"
		}
		return node.StreamXHTTP, path, "", firstString(opts, "host", "Host")
	default:
		return "", "", "", ""
	}
}

func applyXHTTP(c *node.Config, network string, m map[string]any) {
	if network != "xhttp" {
		return
	}
	opts := asMap(m["xhttp-opts"])
	host := firstString(opts, "host", "Host")
	mode := firstString(opts, "mode")
	c.XHTTPSettings = &node.XHTTPSettings{Host: host, Path: c.Path, Mode: mode}
}

func asMap(v any) map[string]any {
	switch m := v.(type) {
	case map[string]any:
		return m
	case map[any]any:
		out := make(map[string]any, len(m))
		for k, val := range m {
			if s, ok := k.(string); ok {
				out[s] = val
			}
		}
		return out
	default:
		return nil
	}
}

func asString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case fmt.Stringer:
		return x.String()
	case nil:
		return ""
	default:
		return fmt.Sprint(x)
	}
}

func asBool(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		b, _ := strconv.ParseBool(x)
		return b
	default:
		return false
	}
}

func asInt(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case int32:
		return int(x)
	case uint64:
		return int(x)
	case uint32:
		return int(x)
	case uint:
		return int(x)
	case float64:
		return int(x)
	case string:
		n, _ := strconv.Atoi(x)
		return n
	default:
		return 0
	}
}

func asALPN(v any) []string {
	if s, ok := v.(string); ok {
		return strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
	}
	return asStrings(v)
}

func asStrings(v any) []string {
	var items []any
	switch x := v.(type) {
	case []any:
		items = x
	case []string:
		items = make([]any, len(x))
		for i := range x {
			items[i] = x[i]
		}
	default:
		if one := asString(v); one != "" {
			return []string{one}
		}
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if s := strings.TrimSpace(asString(item)); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(asString(m[k])); v != "" {
			return v
		}
	}
	return ""
}

func parseMbps(v any) int {
	s := strings.ToLower(asString(v))
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "mbps"))
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}
