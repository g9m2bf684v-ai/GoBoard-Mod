package service

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"goboard/internal/node"
)

// parseExternalLinks parses one URI per line. Invalid lines are returned as
// errors and do not prevent other lines from importing.
func parseExternalLinks(text string) ([]ExternalNodeInput, []string) {
	var out []ExternalNodeInput
	var failures []string
	for i, raw := range strings.Split(text, "\n") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		input, err := parseExternalLink(raw)
		if err != nil {
			failures = append(failures, fmt.Sprintf("第 %d 行：%s", i+1, err.Error()))
			continue
		}
		out = append(out, input)
	}
	return out, failures
}

func decodeBase64Any(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	encodings := []*base64.Encoding{
		base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding,
	}
	for _, encoding := range encodings {
		if b, err := encoding.DecodeString(raw); err == nil {
			return b, nil
		}
	}
	return nil, errors.New("base64 解码失败")
}

func queryFirst(q url.Values, keys ...string) string {
	for _, key := range keys {
		if v := strings.TrimSpace(q.Get(key)); v != "" {
			return v
		}
	}
	return ""
}

func queryBool(q url.Values, keys ...string) bool {
	for _, key := range keys {
		switch strings.ToLower(strings.TrimSpace(q.Get(key))) {
		case "1", "true", "yes", "on":
			return true
		}
	}
	return false
}

func queryList(q url.Values, keys ...string) []string {
	var out []string
	for _, key := range keys {
		for _, value := range q[key] {
			for _, item := range strings.Split(value, ",") {
				if item = strings.TrimSpace(item); item != "" {
					out = append(out, item)
				}
			}
		}
	}
	return out
}

func parseExternalPort(raw string, fallback int32) (int32, error) {
	if strings.TrimSpace(raw) == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 1 || n > 65535 {
		return 0, errors.New("端口不正确")
	}
	return int32(n), nil
}

func defaultLinkPort(scheme string) int32 {
	switch strings.ToLower(scheme) {
	case "ss", "ssr":
		return 8388
	case "wireguard":
		return 51820
	default:
		return 443
	}
}

func linkName(u *url.URL, host string, port int32) string {
	name := ""
	if u != nil {
		name = strings.TrimSpace(u.Fragment)
	}
	if name == "" {
		name = net.JoinHostPort(host, strconv.Itoa(int(port)))
	}
	return name
}

func linkStream(q url.Values, cfg *node.Config, client *node.Client) {
	network := strings.ToLower(queryFirst(q, "type", "network", "net"))
	if network == "tcp" && strings.EqualFold(queryFirst(q, "headerType"), "http") {
		network = "http"
	}
	path := queryFirst(q, "path")
	host := queryFirst(q, "host")
	service := queryFirst(q, "serviceName", "service_name", "service")
	switch network {
	case "", "tcp":
		cfg.StreamType = node.StreamTCP
	case "ws", "websocket":
		cfg.StreamType = node.StreamWS
		cfg.Path = valueOr(path, "/")
		client.Host = host
	case "grpc":
		cfg.StreamType = node.StreamGRPC
		cfg.ServiceName = valueOr(service, path)
	case "http", "h2":
		cfg.StreamType = node.StreamH2
		cfg.Path = valueOr(path, "/")
		client.Host = host
	case "httpupgrade":
		cfg.StreamType = node.StreamHTTP
		cfg.Path = valueOr(path, "/")
		client.Host = host
	case "xhttp", "splithttp":
		cfg.StreamType = node.StreamXHTTP
		cfg.XHTTPSettings = &node.XHTTPSettings{
			Host: host, Path: valueOr(path, "/"), Mode: queryFirst(q, "mode"),
		}
	default:
		// unsupported transport; keep the default rather than emitting a broken node
		cfg.StreamType = node.StreamTCP
	}
}

func valueOr(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func linkTLS(cfg *node.Config, client *node.Client, q url.Values, host, security string, force bool) {
	security = strings.ToLower(strings.TrimSpace(security))
	if security == "" {
		if queryBool(q, "tls") {
			security = "tls"
		}
	}
	sni := queryFirst(q, "sni", "peer", "servername", "server_name")
	if sni == "" {
		sni = host
	}
	client.SNI = sni
	client.AllowInsecure = queryBool(q, "allowInsecure", "insecure", "allow_insecure")
	if fp := queryFirst(q, "fp", "fingerprint"); fp != "" {
		client.Fingerprint = fp
	}
	if alpn := queryList(q, "alpn"); len(alpn) > 0 {
		client.ALPN = alpn
	}
	switch {
	case security == "reality":
		cfg.TLSType = node.TLSReality
		cfg.ServerNames = []string{sni}
		client.RealityPublicKey = queryFirst(q, "pbk", "public-key", "public_key")
		client.RealityShortID = queryFirst(q, "sid", "short-id", "short_id")
	case security == "tls" || security == "xtls" || force:
		cfg.TLSType = node.TLS
	default:
		cfg.TLSType = node.TLSNone
	}
}

func parseExternalLink(raw string) (ExternalNodeInput, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ExternalNodeInput{}, errors.New("链接为空")
	}
	scheme := strings.ToLower(strings.SplitN(raw, "://", 2)[0])
	switch scheme {
	case "vmess":
		return parseVMessLink(raw)
	case "ssr":
		return parseSSRLink(raw)
	case "ss":
		return parseSSLink(raw)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return ExternalNodeInput{}, errors.New("链接格式不正确")
	}
	scheme = strings.ToLower(u.Scheme)
	q := u.Query()
	portValue := u.Port()
	if portValue == "" && scheme == "mierus" {
		// mierus:// puts the port (or a port range) in the query.
		portValue = strings.Split(queryFirst(q, "port"), "-")[0]
	}
	port, err := parseExternalPort(portValue, defaultLinkPort(scheme))
	if err != nil {
		return ExternalNodeInput{}, err
	}
	host := u.Hostname()
	cfg := node.Config{Port: int(port)}
	client := node.Client{}
	input := ExternalNodeInput{
		Name: linkName(u, host, port), Protocol: node.Protocol(scheme),
		Host: host, Port: port, Show: true, HealthEnabled: true,
	}
	switch scheme {
	case "vless":
		uuid := ""
		if u.User != nil {
			uuid = strings.TrimSpace(u.User.Username())
		}
		if uuid == "" {
			return ExternalNodeInput{}, errors.New("VLESS 缺少 UUID")
		}
		client.FixedUUID = uuid
		linkStream(q, &cfg, &client)
		linkTLS(&cfg, &client, q, host, queryFirst(q, "security"), false)
		cfg.Flow = queryFirst(q, "flow")
		if encryption := queryFirst(q, "encryption"); encryption != "" && !strings.EqualFold(encryption, "none") {
			client.Encryption = encryption
		}
	case "trojan":
		password := ""
		if u.User != nil {
			password = strings.TrimSpace(u.User.Username())
			if pass, ok := u.User.Password(); ok {
				password = password + ":" + pass
			}
		}
		if password == "" {
			return ExternalNodeInput{}, errors.New("Trojan 缺少密码")
		}
		client.FixedPassword = password
		linkStream(q, &cfg, &client)
		linkTLS(&cfg, &client, q, host, queryFirst(q, "security"), true)
	case "hysteria2", "hy2":
		auth := linkUserPassword(u)
		if auth == "" {
			return ExternalNodeInput{}, errors.New("Hysteria 2 缺少认证密码")
		}
		client.FixedPassword = auth
		linkTLS(&cfg, &client, q, host, "tls", true)
		if obfs := queryFirst(q, "obfs"); obfs != "" {
			cfg.Obfs = obfs
			cfg.ObfsPassword = queryFirst(q, "obfs-password", "obfs_password", "obfsParam")
		}
		client.Ports = queryFirst(q, "mport", "ports")
		input.Protocol = node.Hysteria
	case "hysteria":
		auth := queryFirst(q, "auth", "auth_str", "auth-str")
		if auth == "" {
			auth = linkUserPassword(u)
		}
		if auth == "" {
			return ExternalNodeInput{}, errors.New("Hysteria 1 缺少认证密码")
		}
		client.FixedPassword = auth
		linkTLS(&cfg, &client, q, host, "tls", true)
		cfg.UpMbps = queryInt(q, "upmbps", "up_mbps")
		cfg.DownMbps = queryInt(q, "downmbps", "down_mbps")
		client.Ports = queryFirst(q, "mport", "ports")
		if obfs := queryFirst(q, "obfs"); obfs != "" {
			cfg.Obfs = "xplus"
			cfg.ObfsPassword = queryFirst(q, "obfsParam", "obfs-password", "obfs_password", "obfs")
			if obfs != "xplus" && obfs != "plain" {
				cfg.ObfsPassword = obfs
			}
		}
		input.Protocol = node.Hysteria1
	case "tuic":
		uuid, password := "", ""
		if u.User != nil {
			uuid = strings.TrimSpace(u.User.Username())
			password, _ = u.User.Password()
		}
		if uuid == "" {
			return ExternalNodeInput{}, errors.New("TUIC 缺少 UUID")
		}
		if password == "" {
			password = uuid
		}
		client.FixedUUID, client.FixedPassword = uuid, password
		linkTLS(&cfg, &client, q, host, "tls", true)
		cfg.CongestionControl = queryFirst(q, "congestion_control", "congestion-controller")
		cfg.UDPRelayMode = queryFirst(q, "udp_relay_mode", "udp-relay-mode")
		cfg.ZeroRTTHandshake = queryBool(q, "zero_rtt_handshake", "reduce-rtt")
		cfg.DisableSNI = queryBool(q, "disable_sni", "disable-sni")
	case "naive+https", "naive+quic":
		username, password := "", ""
		if u.User != nil {
			username = strings.TrimSpace(u.User.Username())
			password, _ = u.User.Password()
		}
		if username == "" || password == "" {
			return ExternalNodeInput{}, errors.New("NaiveProxy 缺少用户名或密码")
		}
		client.FixedUsername, client.FixedPassword = username, password
		linkTLS(&cfg, &client, q, host, "tls", true)
		cfg.Transport = node.TransportTCP
		if scheme == "naive+quic" {
			cfg.Transport = node.TransportUDP
		}
		input.Protocol = node.Naive
	case "anytls":
		password := linkUserPassword(u)
		if password == "" {
			return ExternalNodeInput{}, errors.New("AnyTLS 缺少密码")
		}
		client.FixedPassword = password
		linkTLS(&cfg, &client, q, host, "tls", true)
		input.Protocol = node.AnyTLS
	case "mierus":
		username, password := "", ""
		if u.User != nil {
			username = strings.TrimSpace(u.User.Username())
			password, _ = u.User.Password()
		}
		if username == "" || password == "" {
			return ExternalNodeInput{}, errors.New("Mieru 缺少用户名或密码")
		}
		client.FixedUsername, client.FixedPassword = username, password
		cfg.TLSType = node.TLSNone
		transport := strings.ToUpper(queryFirst(q, "protocol", "transport", "type"))
		if transport != node.TransportUDP {
			transport = node.TransportTCP
		}
		cfg.Transport = transport
		client.Multiplexing = queryFirst(q, "multiplexing")
		cfg.TrafficPattern = queryFirst(q, "traffic-pattern")
		input.Protocol = node.Mieru
	case "socks5", "socks":
		username, password := "", ""
		if u.User != nil {
			username = strings.TrimSpace(u.User.Username())
			password, _ = u.User.Password()
		}
		client.FixedUsername, client.FixedPassword = username, password
		security := strings.ToLower(queryFirst(q, "security"))
		if security == "reality" {
			security = "tls"
		}
		linkTLS(&cfg, &client, q, host, security, false)
		input.Protocol = node.Socks
	case "wireguard":
		private := ""
		if u.User != nil {
			private = strings.TrimSpace(u.User.Username())
		}
		peer := queryFirst(q, "publickey", "public-key", "public_key", "peer_public_key")
		if private == "" || peer == "" {
			return ExternalNodeInput{}, errors.New("WireGuard 缺少私钥或对端公钥")
		}
		addresses := queryList(q, "address", "ip")
		if len(addresses) == 0 {
			return ExternalNodeInput{}, errors.New("WireGuard 缺少客户端地址")
		}
		cfg.WireGuardPrivateKey = private
		cfg.WireGuardPeerPublicKey = peer
		cfg.WireGuardPresharedKey = queryFirst(q, "presharedkey", "preshared-key", "pre-shared-key")
		cfg.WireGuardAddress = addresses
		cfg.WireGuardMTU = queryInt(q, "mtu")
		for _, raw := range queryList(q, "reserved") {
			if n, err := strconv.Atoi(raw); err == nil && n >= 0 && n <= 255 {
				cfg.WireGuardReserved = append(cfg.WireGuardReserved, n)
			}
		}
		cfg.TLSType = node.TLSNone
	default:
		return ExternalNodeInput{}, errors.New("不支持的节点链接协议")
	}
	input.Config, input.Client = cfg, externalClientFromNode(client)
	return input, nil
}

func linkUserPassword(u *url.URL) string {
	if u == nil || u.User == nil {
		return ""
	}
	username := strings.TrimSpace(u.User.Username())
	if pass, ok := u.User.Password(); ok {
		if username == "" {
			return pass
		}
		return username + ":" + pass
	}
	return username
}

func queryInt(q url.Values, keys ...string) int {
	for _, key := range keys {
		if raw := strings.TrimSpace(q.Get(key)); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil {
				return n
			}
		}
	}
	return 0
}

func parseVMessLink(raw string) (ExternalNodeInput, error) {
	encoded := strings.TrimSpace(strings.TrimPrefix(raw, "vmess://"))
	if i := strings.IndexByte(encoded, '#'); i >= 0 {
		encoded = encoded[:i]
	}
	encoded = strings.TrimSpace(encoded)
	body, err := decodeBase64Any(encoded)
	if err != nil {
		return ExternalNodeInput{}, errors.New("VMess 内容不是有效的 base64")
	}
	var m map[string]any
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.UseNumber()
	if err := dec.Decode(&m); err != nil {
		return ExternalNodeInput{}, errors.New("VMess 内容不是有效的 JSON")
	}
	host := strings.TrimSpace(vmessString(m, "add"))
	port, err := parseExternalPort(vmessString(m, "port"), 443)
	if err != nil {
		return ExternalNodeInput{}, err
	}
	uuid := strings.TrimSpace(vmessString(m, "id"))
	if host == "" || uuid == "" {
		return ExternalNodeInput{}, errors.New("VMess 缺少地址或 UUID")
	}
	name := strings.TrimSpace(vmessString(m, "ps"))
	if name == "" {
		name = net.JoinHostPort(host, strconv.Itoa(int(port)))
	}
	cfg := node.Config{Port: int(port)}
	client := node.Client{FixedUUID: uuid}
	network := strings.ToLower(strings.TrimSpace(vmessString(m, "net")))
	path := vmessString(m, "path")
	hostHeader := vmessString(m, "host")
	service := vmessString(m, "serviceName")
	switch network {
	case "", "tcp":
		cfg.StreamType = node.StreamTCP
		if strings.EqualFold(strings.TrimSpace(vmessString(m, "type")), "http") {
			cfg.StreamType = node.StreamHTTP
			cfg.Path = valueOr(path, "/")
			client.Host = hostHeader
		}
	case "ws":
		cfg.StreamType = node.StreamWS
		cfg.Path = valueOr(path, "/")
		client.Host = hostHeader
	case "grpc":
		cfg.StreamType = node.StreamGRPC
		cfg.ServiceName = valueOr(service, path)
	case "http", "h2":
		cfg.StreamType = node.StreamH2
		cfg.Path = valueOr(path, "/")
		client.Host = hostHeader
	case "httpupgrade":
		cfg.StreamType = node.StreamHTTP
		cfg.Path = valueOr(path, "/")
		client.Host = hostHeader
	case "xhttp", "splithttp":
		cfg.StreamType = node.StreamXHTTP
		cfg.XHTTPSettings = &node.XHTTPSettings{Host: hostHeader, Path: valueOr(path, "/"), Mode: vmessString(m, "mode")}
	default:
		return ExternalNodeInput{}, errors.New("VMess 传输方式不受支持")
	}
	tls := strings.ToLower(strings.TrimSpace(vmessString(m, "tls")))
	if tls == "tls" || tls == "1" || tls == "true" {
		cfg.TLSType = node.TLS
		client.SNI = valueOr(vmessString(m, "sni", "servername"), host)
		client.AllowInsecure = vmessBool(m, "allowInsecure", "skip-cert-verify")
		client.Fingerprint = vmessString(m, "fp")
		client.ALPN = splitList(vmessString(m, "alpn"))
	} else {
		cfg.TLSType = node.TLSNone
	}
	return ExternalNodeInput{
		Name: name, Protocol: node.VMess, Host: host, Port: port,
		Config: cfg, Client: externalClientFromNode(client), Show: true, HealthEnabled: true,
	}, nil
}

func vmessString(m map[string]any, keys ...string) string {
	for _, key := range keys {
		if v, ok := m[key]; ok {
			switch x := v.(type) {
			case string:
				return x
			case json.Number:
				return x.String()
			case bool:
				if x {
					return "true"
				}
				return "false"
			}
		}
	}
	return ""
}

func vmessBool(m map[string]any, keys ...string) bool {
	for _, key := range keys {
		switch strings.ToLower(strings.TrimSpace(vmessString(m, key))) {
		case "1", "true", "yes":
			return true
		}
	}
	return false
}

func splitList(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var out []string
	for _, value := range strings.Split(s, ",") {
		if value = strings.TrimSpace(value); value != "" {
			out = append(out, value)
		}
	}
	return out
}

func parseSSLink(raw string) (ExternalNodeInput, error) {
	rest := strings.TrimPrefix(raw, "ss://")
	name := ""
	if i := strings.IndexByte(rest, '#'); i >= 0 {
		name, _ = url.QueryUnescape(rest[i+1:])
		rest = rest[:i]
	}
	query := ""
	if i := strings.IndexByte(rest, '?'); i >= 0 {
		query = rest[i+1:]
		rest = rest[:i]
	}
	q, _ := url.ParseQuery(query)
	authority := rest
	var userinfo, hostport string
	if i := strings.LastIndexByte(authority, '@'); i >= 0 {
		userinfo, hostport = authority[:i], authority[i+1:]
	} else {
		decoded, err := decodeBase64Any(strings.TrimRight(authority, "/"))
		if err != nil {
			return ExternalNodeInput{}, errors.New("Shadowsocks 链接格式不正确")
		}
		decodedText := string(decoded)
		i = strings.LastIndexByte(decodedText, '@')
		if i < 0 {
			return ExternalNodeInput{}, errors.New("Shadowsocks 链接缺少服务器地址")
		}
		userinfo, hostport = decodedText[:i], decodedText[i+1:]
	}
	userinfo, err := url.PathUnescape(userinfo)
	if err != nil {
		return ExternalNodeInput{}, errors.New("Shadowsocks 用户信息格式不正确")
	}
	method, password := "", ""
	if strings.Contains(userinfo, ":") {
		method, password, _ = strings.Cut(userinfo, ":")
	} else if decoded, err := decodeBase64Any(userinfo); err == nil {
		method, password, _ = strings.Cut(string(decoded), ":")
	}
	if method == "" || password == "" {
		return ExternalNodeInput{}, errors.New("Shadowsocks 缺少加密方式或密码")
	}
	host, portText, err := net.SplitHostPort(hostport)
	if err != nil {
		return ExternalNodeInput{}, errors.New("Shadowsocks 地址或端口不正确")
	}
	port, err := parseExternalPort(portText, 8388)
	if err != nil {
		return ExternalNodeInput{}, err
	}
	if name == "" {
		name = net.JoinHostPort(host, strconv.Itoa(int(port)))
	}
	cfg := node.Config{Port: int(port), Cipher: method, Obfs: node.ObfsPlain, TLSType: node.TLSNone}
	client := node.Client{FixedPassword: password}
	if plugin := q.Get("plugin"); plugin != "" {
		parts := strings.Split(plugin, ";")
		if len(parts) == 0 || (parts[0] != "obfs-local" && parts[0] != "simple-obfs") {
			return ExternalNodeInput{}, errors.New("Shadowsocks 插件不受支持")
		}
		for _, option := range parts[1:] {
			key, value, _ := strings.Cut(option, "=")
			switch strings.ToLower(strings.TrimSpace(key)) {
			case "obfs":
				switch strings.ToLower(strings.TrimSpace(value)) {
				case "http":
					cfg.Obfs = node.ObfsHTTP
				case "tls":
					cfg.Obfs = node.ObfsTLS
				}
			case "obfs-host":
				cfg.Host = strings.TrimSpace(value)
			}
		}
	}
	if cfg.Obfs != node.ObfsPlain && cfg.Host == "" {
		cfg.Host = host
	}
	return ExternalNodeInput{
		Name: name, Protocol: node.Shadowsocks, Host: host, Port: port,
		Config: cfg, Client: externalClientFromNode(client), Show: true, HealthEnabled: true,
	}, nil
}

func parseSSRLink(raw string) (ExternalNodeInput, error) {
	encoded := strings.TrimPrefix(raw, "ssr://")
	decoded, err := decodeBase64Any(encoded)
	if err != nil {
		return ExternalNodeInput{}, errors.New("SSR 内容不是有效的 base64")
	}
	main, params, _ := strings.Cut(string(decoded), "/?")
	main = strings.TrimSuffix(main, "/")
	parts := strings.Split(main, ":")
	if len(parts) < 6 {
		return ExternalNodeInput{}, errors.New("SSR 链接格式不正确")
	}
	host := strings.Join(parts[:len(parts)-5], ":")
	portText := parts[len(parts)-5]
	protocol := parts[len(parts)-4]
	method := parts[len(parts)-3]
	obfs := parts[len(parts)-2]
	passwordRaw := parts[len(parts)-1]
	passwordBytes, err := decodeBase64Any(passwordRaw)
	if err != nil {
		return ExternalNodeInput{}, errors.New("SSR 密码格式不正确")
	}
	port, err := parseExternalPort(portText, 8388)
	if err != nil {
		return ExternalNodeInput{}, err
	}
	cfg := node.Config{
		Port: int(port), Cipher: method, TLSType: node.TLSNone,
		SSRProtocol: protocol, SSRObfs: obfs,
	}
	name := ""
	if params != "" {
		values, _ := url.ParseQuery(params)
		decodeParam := func(raw string) string {
			if raw == "" {
				return ""
			}
			if b, err := decodeBase64Any(raw); err == nil {
				return string(b)
			}
			return raw
		}
		name = decodeParam(values.Get("remarks"))
		cfg.SSRObfsParam = decodeParam(values.Get("obfsparam"))
		cfg.SSRProtocolParam = decodeParam(values.Get("protoparam"))
	}
	if name == "" {
		name = net.JoinHostPort(host, strconv.Itoa(int(port)))
	}
	client := node.Client{FixedPassword: string(passwordBytes)}
	return ExternalNodeInput{
		Name: name, Protocol: node.SSR, Host: host, Port: port,
		Config: cfg, Client: externalClientFromNode(client), Show: true, HealthEnabled: true,
	}, nil
}
