package v2node

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/netip"
	"sort"
	"strconv"
	"strings"

	"goboard/internal/httpx"
	"goboard/internal/node"
	"goboard/internal/store/db"
)

// maxOxriftPolicyBytes bounds each Oxrift policy document. The field is sent
// back to every node on each config pull, so a large policy is both a memory
// and bandwidth risk. 512 KiB is comfortably above realistic policies.
const maxOxriftPolicyBytes = 512 << 10

// Oxrift (v2node 1.4.0) policy fields are stored as JSON. This file implements
// the same structural rules as Oxrift's strict serde parser (deny_unknown_fields
// plus panel-side checks), so a bad policy is rejected when it is saved instead
// of making a node fail its config pull later.
//
// Validation errors never include a JSON value. Routing policies contain
// credentials, and these errors are returned to the admin UI.

func keysOf(names ...string) map[string]struct{} {
	out := make(map[string]struct{}, len(names))
	for _, name := range names {
		out[name] = struct{}{}
	}
	return out
}

func onlyKeys(obj map[string]any, allowed map[string]struct{}, path string) error {
	for key := range obj {
		if _, ok := allowed[key]; !ok {
			return fmt.Errorf("%s 包含不支持的字段 %q", path, key)
		}
	}
	return nil
}

func asObject(value any) (map[string]any, bool) {
	obj, ok := value.(map[string]any)
	return obj, ok
}

func asArray(value any) ([]any, bool) {
	arr, ok := value.([]any)
	return arr, ok
}

func asString(value any) (string, bool) {
	s, ok := value.(string)
	return s, ok
}

func asBool(value any) (bool, bool) {
	b, ok := value.(bool)
	return b, ok
}

func asInt(value any) (int64, bool) {
	number, ok := value.(json.Number)
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(number.String(), 10, 64)
	return n, err == nil
}

func asFloat(value any) (float64, bool) {
	number, ok := value.(json.Number)
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseFloat(number.String(), 64)
	return n, err == nil && !math.IsNaN(n) && !math.IsInf(n, 0)
}

func stringSlice(value any) ([]string, bool) {
	arr, ok := value.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		s, ok := item.(string)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

func stringArrayField(obj map[string]any, key, path string) error {
	value, ok := obj[key]
	if !ok {
		return nil
	}
	if _, ok := stringSlice(value); !ok {
		return fmt.Errorf("%s.%s 必须是字符串数组", path, key)
	}
	return nil
}

func objectField(obj map[string]any, key, path string) (map[string]any, error) {
	value, ok := obj[key]
	if !ok {
		return nil, nil
	}
	nested, ok := asObject(value)
	if !ok {
		return nil, fmt.Errorf("%s.%s 必须是对象", path, key)
	}
	return nested, nil
}

func intField(obj map[string]any, key, path string, min, max int64) error {
	value, ok := obj[key]
	if !ok {
		return nil
	}
	n, ok := asInt(value)
	if !ok || n < min || n > max {
		return fmt.Errorf("%s.%s 必须是 %d 到 %d 之间的整数", path, key, min, max)
	}
	return nil
}

func boolField(obj map[string]any, key, path string) error {
	value, ok := obj[key]
	if !ok {
		return nil
	}
	if _, ok := asBool(value); !ok {
		return fmt.Errorf("%s.%s 必须是布尔值", path, key)
	}
	return nil
}

// normalizeOxriftRouting validates and compacts one oxrift_routing document.
func normalizeOxriftRouting(raw json.RawMessage) (json.RawMessage, error) {
	obj, err := decodeOxriftObject(raw, "oxrift_routing")
	if err != nil || obj == nil {
		return nil, err
	}
	if err := validateRoutingPolicy(obj); err != nil {
		return nil, httpx.Invalid("oxrift_routing 校验失败：" + err.Error())
	}
	return encodeOxriftObject(obj, "oxrift_routing")
}

// normalizeOxriftMultiplex validates oxrift_multiplex. v2node only accepts it
// for ordinary VLESS or VMess nodes.
func normalizeOxriftMultiplex(server *db.Server, raw json.RawMessage) (json.RawMessage, error) {
	obj, err := decodeOxriftObject(raw, "oxrift_multiplex")
	if err != nil || obj == nil {
		return nil, err
	}
	if server.Protocol != node.VLess && server.Protocol != node.VMess {
		return nil, httpx.Invalid("oxrift_multiplex 只能用于 VLESS 或 VMess 节点")
	}
	if err := validateMultiplexInbound(obj, "oxrift_multiplex"); err != nil {
		return nil, httpx.Invalid("oxrift_multiplex 校验失败：" + err.Error())
	}
	return encodeOxriftObject(obj, "oxrift_multiplex")
}

// normalizeOxriftTuic validates the TUIC-only brutal congestion object. A plain
// string such as "bbr" is rejected: congestion_control remains the field for
// ordinary congestion algorithms.
func normalizeOxriftTuic(server *db.Server, raw json.RawMessage) (json.RawMessage, error) {
	obj, err := decodeOxriftObject(raw, "oxrift_tuic")
	if err != nil || obj == nil {
		return nil, err
	}
	if server.Protocol != node.TUIC {
		return nil, httpx.Invalid("oxrift_tuic 只能用于 TUIC 节点")
	}
	if err := validateTuicPolicy(obj, "oxrift_tuic"); err != nil {
		return nil, httpx.Invalid("oxrift_tuic 校验失败：" + err.Error())
	}
	return encodeOxriftObject(obj, "oxrift_tuic")
}

func decodeOxriftObject(raw json.RawMessage, path string) (map[string]any, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return nil, nil
	}
	if len(trimmed) > maxOxriftPolicyBytes {
		return nil, httpx.Invalidf("%s 超过最大大小", path)
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, httpx.Invalidf("%s 不是有效的 JSON", path)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, httpx.Invalidf("%s 包含多余的 JSON 内容", path)
	}
	obj, ok := asObject(value)
	if !ok {
		return nil, httpx.Invalidf("%s 必须是 JSON 对象", path)
	}
	return obj, nil
}

func encodeOxriftObject(obj map[string]any, path string) (json.RawMessage, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(obj); err != nil {
		return nil, httpx.Invalidf("%s 无法编码", path)
	}
	return json.RawMessage(bytes.TrimSpace(buf.Bytes())), nil
}

// rawJSONValue turns a stored/validated document into a driver value. A nil
// value is written as SQL NULL so omitempty and NULL stay consistent.
func rawJSONValue(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	return []byte(raw)
}

func rawJSONColumn(v sql.NullString) json.RawMessage {
	if !v.Valid {
		return nil
	}
	raw := bytes.TrimSpace([]byte(v.String))
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	return json.RawMessage(raw)
}

func validateRoutingPolicy(policy map[string]any) error {
	if err := onlyKeys(policy, keysOf("schema_version", "outbounds", "routing", "dns", "geodata"), "oxrift_routing"); err != nil {
		return err
	}
	version, ok := policy["schema_version"]
	if !ok {
		return errors.New("schema_version 为必填字段")
	}
	n, ok := asInt(version)
	if !ok || n != 1 {
		return errors.New("schema_version 必须为 1")
	}
	outboundsValue, ok := policy["outbounds"]
	if !ok {
		return errors.New("outbounds 为必填字段")
	}
	outbounds, ok := asObject(outboundsValue)
	if !ok {
		return errors.New("outbounds 必须是对象")
	}
	outboundNames, err := validateOutbounds(outbounds)
	if err != nil {
		return err
	}
	routingValue, ok := policy["routing"]
	if !ok {
		return errors.New("routing 为必填字段")
	}
	routing, ok := asObject(routingValue)
	if !ok {
		return errors.New("routing 必须是对象")
	}
	nameservers := map[string]struct{}{}
	if value, ok := policy["dns"]; ok {
		dns, ok := asObject(value)
		if !ok {
			return errors.New("dns 必须是对象")
		}
		nameservers, err = validateDNS(dns, outboundNames)
		if err != nil {
			return err
		}
	}
	if value, ok := policy["geodata"]; ok {
		geodata, ok := asObject(value)
		if !ok {
			return errors.New("geodata 必须是对象")
		}
		if err := validateGeodata(geodata); err != nil {
			return err
		}
	}
	return validateRouting(routing, outboundNames, nameservers)
}

var oxriftOutboundProtocols = map[string]bool{
	"direct": true, "reject": true, "socks5": true, "http": true,
	"shadowsocks": true, "trojan": true, "vmess": true, "vless": true,
	"anytls": true, "hysteria2": true,
}

func validateOutbounds(outbounds map[string]any) (map[string]struct{}, error) {
	names := make(map[string]struct{}, len(outbounds))
	keys := make([]string, 0, len(outbounds))
	for name := range outbounds {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	for _, name := range keys {
		if strings.TrimSpace(name) == "" {
			return nil, errors.New("outbounds 中的出站名称不能为空")
		}
		names[name] = struct{}{}
		obj, ok := asObject(outbounds[name])
		if !ok {
			return nil, errors.New("outbounds 中的出站配置必须是对象")
		}
		if err := validateOutbound(obj); err != nil {
			return nil, err
		}
	}
	return names, nil
}

func validateOutbound(obj map[string]any) error {
	if err := onlyKeys(obj, keysOf(
		"name", "protocol", "sendThrough", "server", "port", "uuid", "encryption",
		"hysteria2", "flow", "packet_encoding", "multiplex", "udp_over_tcp",
		"username", "cipher", "wrapper", "password", "transport", "security",
	), "outbounds"); err != nil {
		return err
	}
	protocol, ok := asString(obj["protocol"])
	if !ok || !oxriftOutboundProtocols[protocol] {
		return errors.New("outbounds 中的 protocol 不受支持")
	}
	for _, key := range []string{"name", "username", "cipher"} {
		if value, ok := obj[key]; ok {
			if _, ok := asString(value); !ok {
				return fmt.Errorf("outbounds 中的 %s 必须是字符串", key)
			}
		}
	}
	for _, key := range []string{"uuid", "encryption", "password"} {
		if value, ok := obj[key]; ok {
			if _, ok := asString(value); !ok {
				return fmt.Errorf("outbounds 中的 %s 必须是字符串凭据", key)
			}
		}
	}
	if value, ok := obj["flow"]; ok {
		flow, ok := asString(value)
		if !ok || flow != "xtls-rprx-vision" {
			return errors.New("outbounds 中的 flow 不受支持")
		}
	}
	if value, ok := obj["packet_encoding"]; ok {
		encoding, ok := asString(value)
		if !ok || (encoding != "native" && encoding != "xudp") {
			return errors.New("outbounds 中的 packet_encoding 不受支持")
		}
	}
	if value, ok := obj["sendThrough"]; ok {
		if _, ok := asString(value); !ok {
			if _, ok := stringSlice(value); !ok {
				return errors.New("outbounds 中的 sendThrough 必须是字符串或数组")
			}
		}
	}
	server, hasServer := obj["server"]
	if hasServer {
		if _, ok := asString(server); !ok {
			return errors.New("outbounds 中的 server 必须是字符串")
		}
	}
	var port int64
	if value, ok := obj["port"]; ok {
		var valid bool
		port, valid = asInt(value)
		if !valid || port < 1 || port > 65535 {
			return errors.New("outbounds 中的 port 必须在 1 到 65535 之间")
		}
	}
	if err := validateHysteria2Outbound(obj, "outbounds"); err != nil {
		return err
	}
	if err := validateOutboundMultiplexField(obj); err != nil {
		return err
	}
	if err := validateOutboundTransportField(obj); err != nil {
		return err
	}
	if err := validateOutboundSecurityField(obj); err != nil {
		return err
	}
	if err := validateOutboundWrapperField(obj); err != nil {
		return err
	}
	if err := validateOutboundUDPOverTCPField(obj); err != nil {
		return err
	}
	proxy := protocol != "direct" && protocol != "reject"
	if proxy {
		serverValue, ok := server.(string)
		if !ok || strings.TrimSpace(serverValue) == "" {
			return errors.New("outbounds 中的代理出站必须填写 server")
		}
		if port == 0 && !(protocol == "hysteria2" && hysteria2HasPorts(obj)) {
			return errors.New("outbounds 中的代理出站必须填写 port")
		}
	}
	return nil
}

func hysteria2HasPorts(obj map[string]any) bool {
	hysteria, ok := asObject(obj["hysteria2"])
	if !ok {
		return false
	}
	ports, ok := asArray(hysteria["ports"])
	return ok && len(ports) > 0
}

func validateHysteria2Outbound(obj map[string]any, path string) error {
	value, ok := obj["hysteria2"]
	if !ok {
		return nil
	}
	hysteria, ok := asObject(value)
	if !ok {
		return fmt.Errorf("%s.hysteria2 必须是对象", path)
	}
	if err := onlyKeys(hysteria, keysOf("bandwidth", "obfs", "ports", "hop_interval"), path+".hysteria2"); err != nil {
		return err
	}
	if value, ok := hysteria["bandwidth"]; ok {
		bandwidth, ok := asObject(value)
		if !ok {
			return fmt.Errorf("%s.hysteria2.bandwidth 必须是对象", path)
		}
		if err := onlyKeys(bandwidth, keysOf("up_mbps", "down_mbps"), path+".hysteria2.bandwidth"); err != nil {
			return err
		}
		for _, key := range []string{"up_mbps", "down_mbps"} {
			if value, ok := bandwidth[key]; ok {
				if _, ok := asFloat(value); !ok {
					return fmt.Errorf("%s.hysteria2.bandwidth.%s 必须是数字", path, key)
				}
			}
		}
	}
	if value, ok := hysteria["obfs"]; ok {
		obfs, ok := asObject(value)
		if !ok {
			return fmt.Errorf("%s.hysteria2.obfs 必须是对象", path)
		}
		if err := onlyKeys(obfs, keysOf("type", "password"), path+".hysteria2.obfs"); err != nil {
			return err
		}
		if typ, ok := asString(obfs["type"]); !ok || typ != "salamander" {
			return fmt.Errorf("%s.hysteria2.obfs.type 不受支持", path)
		}
		if password, ok := obfs["password"]; !ok {
			return fmt.Errorf("%s.hysteria2.obfs.password 为必填字段", path)
		} else if _, ok := asString(password); !ok {
			return fmt.Errorf("%s.hysteria2.obfs.password 必须是字符串凭据", path)
		}
	}
	if value, ok := hysteria["ports"]; ok {
		ports, ok := asArray(value)
		if !ok {
			return fmt.Errorf("%s.hysteria2.ports 必须是数组", path)
		}
		for _, port := range ports {
			if !validPortSpec(port) {
				return fmt.Errorf("%s.hysteria2.ports 包含无效端口", path)
			}
		}
	}
	if value, ok := hysteria["hop_interval"]; ok {
		if _, ok := asString(value); !ok {
			return fmt.Errorf("%s.hysteria2.hop_interval 必须是字符串", path)
		}
	}
	return nil
}

func validPortSpec(value any) bool {
	if n, ok := asInt(value); ok {
		return n >= 1 && n <= 65535
	}
	text, ok := asString(value)
	if !ok {
		return false
	}
	_, _, ok = parsePortPair(text)
	return ok
}

func validateOutboundMultiplexField(obj map[string]any) error {
	value, ok := obj["multiplex"]
	if !ok {
		return nil
	}
	multiplex, ok := asObject(value)
	if !ok {
		return errors.New("outbounds 中的 multiplex 必须是对象")
	}
	if err := onlyKeys(multiplex, keysOf("enabled", "protocol", "max_connections", "max_streams_per_connection", "idle_timeout", "padding"), "outbounds.multiplex"); err != nil {
		return err
	}
	if err := boolField(multiplex, "enabled", "outbounds.multiplex"); err != nil {
		return err
	}
	if err := boolField(multiplex, "padding", "outbounds.multiplex"); err != nil {
		return err
	}
	if value, ok := multiplex["protocol"]; ok {
		protocol, ok := asString(value)
		if !ok || !validMultiplexProtocol(protocol) {
			return errors.New("outbounds 中的 multiplex.protocol 不受支持")
		}
	}
	if err := intField(multiplex, "max_connections", "outbounds.multiplex", 1, 64); err != nil {
		return err
	}
	if err := intField(multiplex, "max_streams_per_connection", "outbounds.multiplex", 1, 128); err != nil {
		return err
	}
	if value, ok := multiplex["idle_timeout"]; ok {
		if _, ok := asString(value); !ok {
			return errors.New("outbounds 中的 multiplex.idle_timeout 必须是字符串")
		}
	}
	return nil
}

func validateOutboundTransportField(obj map[string]any) error {
	value, ok := obj["transport"]
	if !ok {
		return nil
	}
	transport, ok := asObject(value)
	if !ok {
		return errors.New("outbounds 中的 transport 必须是对象")
	}
	typ := "raw"
	if value, ok := transport["type"]; ok {
		var valid bool
		typ, valid = asString(value)
		if !valid {
			return errors.New("outbounds 中的 transport.type 必须是字符串")
		}
	}
	var allowed []string
	switch typ {
	case "raw", "tcp":
		allowed = []string{"type"}
	case "quic":
		allowed = []string{"type"}
	case "httpupgrade":
		allowed = []string{"type", "path", "host", "headers", "fast_open", "websocket_key"}
	case "xhttp":
		allowed = []string{"type", "http_version", "mode", "path", "host", "headers", "padding_bytes", "max_post_bytes"}
	case "mkcp", "kcp":
		allowed = []string{"type", "mode", "mtu", "tti_ms", "uplink_mb_per_sec", "downlink_mb_per_sec", "cwnd_multiplier", "max_sending_window_bytes", "seed", "header"}
	case "ws", "websocket":
		allowed = []string{"type", "path", "host"}
	case "h2":
		allowed = []string{"type", "path", "hosts"}
	case "grpc":
		allowed = []string{"type", "service_name", "authority"}
	default:
		return errors.New("outbounds 中的 transport.type 不受支持")
	}
	if err := onlyKeys(transport, keysOf(allowed...), "outbounds.transport"); err != nil {
		return err
	}
	for _, key := range []string{"path", "host", "service_name", "authority"} {
		if value, ok := transport[key]; ok {
			if _, ok := asString(value); !ok {
				return fmt.Errorf("outbounds.transport.%s 必须是字符串", key)
			}
		}
	}
	for _, key := range []string{"fast_open", "websocket_key"} {
		if err := boolField(transport, key, "outbounds.transport"); err != nil {
			return err
		}
	}
	if err := stringArrayField(transport, "hosts", "outbounds.transport"); err != nil {
		return err
	}
	if value, ok := transport["headers"]; ok {
		if err := stringMap(value, "outbounds.transport.headers"); err != nil {
			return err
		}
	}
	if typ == "xhttp" {
		if value, ok := transport["http_version"]; ok {
			version, ok := asString(value)
			if !ok || (version != "H1" && version != "H2" && version != "H3") {
				return errors.New("outbounds 中的 xhttp.http_version 不受支持")
			}
		}
		if value, ok := transport["mode"]; ok {
			mode, ok := asString(value)
			if !ok || (mode != "auto" && mode != "packet-up" && mode != "stream-up" && mode != "stream-one") {
				return errors.New("outbounds 中的 xhttp.mode 不受支持")
			}
		}
		if value, ok := transport["padding_bytes"]; ok {
			padding, ok := asArray(value)
			if !ok || len(padding) != 2 {
				return errors.New("outbounds 中的 xhttp.padding_bytes 必须包含两个数字")
			}
			for _, item := range padding {
				if _, ok := asInt(item); !ok {
					return errors.New("outbounds 中的 xhttp.padding_bytes 必须包含两个整数")
				}
			}
		}
		if err := intField(transport, "max_post_bytes", "outbounds.transport", 0, math.MaxInt32); err != nil {
			return err
		}
	}
	if typ == "mkcp" || typ == "kcp" {
		if value, ok := transport["mode"]; ok {
			mode, ok := asString(value)
			if !ok || (mode != "modern" && mode != "legacy") {
				return errors.New("outbounds 中的 mkcp.mode 不受支持")
			}
		}
		if value, ok := transport["header"]; ok {
			header, ok := asString(value)
			if !ok || (header != "none" && header != "srtp" && header != "utp" && header != "wechat-video" && header != "dtls" && header != "wireguard") {
				return errors.New("outbounds 中的 mkcp.header 不受支持")
			}
		}
		if value, ok := transport["seed"]; ok {
			if _, ok := asString(value); !ok {
				return errors.New("outbounds 中的 mkcp.seed 必须是字符串凭据")
			}
		}
		for _, field := range []struct {
			key      string
			min, max int64
		}{
			{"mtu", 576, 1460}, {"tti_ms", 10, 100}, {"cwnd_multiplier", 1, 32},
			{"uplink_mb_per_sec", 0, math.MaxInt32}, {"downlink_mb_per_sec", 0, math.MaxInt32},
			{"max_sending_window_bytes", 0, math.MaxInt32},
		} {
			if err := intField(transport, field.key, "outbounds.transport", field.min, field.max); err != nil {
				return err
			}
		}
	}
	return nil
}

func stringMap(value any, path string) error {
	obj, ok := asObject(value)
	if !ok {
		return fmt.Errorf("%s 必须是对象", path)
	}
	for _, item := range obj {
		if _, ok := asString(item); !ok {
			return fmt.Errorf("%s 的值必须是字符串", path)
		}
	}
	return nil
}

func validateOutboundSecurityField(obj map[string]any) error {
	value, ok := obj["security"]
	if !ok {
		return nil
	}
	security, ok := asObject(value)
	if !ok {
		return errors.New("outbounds 中的 security 必须是对象")
	}
	typ := "none"
	if value, ok := security["type"]; ok {
		var valid bool
		typ, valid = asString(value)
		if !valid {
			return errors.New("outbounds 中的 security.type 必须是字符串")
		}
	}
	switch typ {
	case "none":
		if err := onlyKeys(security, keysOf("type"), "outbounds.security"); err != nil {
			return err
		}
	case "tls":
		if err := onlyKeys(security, keysOf("type", "server_name", "pinned_peer_cert_sha256", "alpn", "fingerprint"), "outbounds.security"); err != nil {
			return err
		}
		if err := stringArrayField(security, "alpn", "outbounds.security"); err != nil {
			return err
		}
	case "reality":
		if err := onlyKeys(security, keysOf("type", "target", "server_names", "short_ids", "public_key", "server_name", "short_id", "fingerprint"), "outbounds.security"); err != nil {
			return err
		}
		if err := stringArrayField(security, "server_names", "outbounds.security"); err != nil {
			return err
		}
		if err := stringArrayField(security, "short_ids", "outbounds.security"); err != nil {
			return err
		}
		for _, key := range []string{"target", "server_name", "short_id"} {
			if value, ok := security[key]; ok {
				if _, ok := asString(value); !ok {
					return fmt.Errorf("outbounds.security.%s 必须是字符串", key)
				}
			}
		}
		if value, ok := security["public_key"]; ok {
			if _, ok := asString(value); !ok {
				return errors.New("outbounds 中的 security.public_key 必须是字符串凭据")
			}
		}
	default:
		return errors.New("outbounds 中的 security.type 不受支持")
	}
	if value, ok := security["server_name"]; ok {
		if _, ok := asString(value); !ok {
			return errors.New("outbounds 中的 security.server_name 必须是字符串")
		}
	}
	if value, ok := security["fingerprint"]; ok {
		fingerprint, ok := asString(value)
		if !ok || (fingerprint != "rustls" && fingerprint != "chrome" && fingerprint != "firefox" && fingerprint != "random" && fingerprint != "randomized" && fingerprint != "randomizednoalpn") {
			return errors.New("outbounds 中的 security.fingerprint 不受支持")
		}
	}
	return nil
}

func validateOutboundWrapperField(obj map[string]any) error {
	value, ok := obj["wrapper"]
	if !ok {
		return nil
	}
	wrapper, ok := asObject(value)
	if !ok {
		return errors.New("outbounds 中的 wrapper 必须是对象")
	}
	typ, ok := asString(wrapper["type"])
	if !ok {
		return errors.New("outbounds 中的 wrapper.type 为必填字段")
	}
	switch typ {
	case "shadowtls":
		if err := onlyKeys(wrapper, keysOf("type", "version", "password", "handshake_server", "strict", "server_name"), "outbounds.wrapper"); err != nil {
			return err
		}
		if err := intField(wrapper, "version", "outbounds.wrapper", 0, 255); err != nil {
			return err
		}
		if err := boolField(wrapper, "strict", "outbounds.wrapper"); err != nil {
			return err
		}
		for _, key := range []string{"handshake_server", "server_name"} {
			if value, ok := wrapper[key]; ok {
				if _, ok := asString(value); !ok {
					return fmt.Errorf("outbounds.wrapper.%s 必须是字符串", key)
				}
			}
		}
		password, ok := wrapper["password"]
		if !ok {
			return errors.New("outbounds 中的 wrapper.password 为必填字段")
		}
		if _, ok := asString(password); !ok {
			return errors.New("outbounds 中的 wrapper.password 必须是字符串凭据")
		}
	case "obfs":
		if err := onlyKeys(wrapper, keysOf("type", "mode", "host"), "outbounds.wrapper"); err != nil {
			return err
		}
		mode, ok := asString(wrapper["mode"])
		if !ok || (mode != "http" && mode != "tls") {
			return errors.New("outbounds 中的 wrapper.mode 不受支持")
		}
		if value, ok := wrapper["host"]; ok {
			if _, ok := asString(value); !ok {
				return errors.New("outbounds 中的 wrapper.host 必须是字符串")
			}
		}
	default:
		return errors.New("outbounds 中的 wrapper.type 不受支持")
	}
	return nil
}

func validateOutboundUDPOverTCPField(obj map[string]any) error {
	value, ok := obj["udp_over_tcp"]
	if !ok {
		return nil
	}
	if _, ok := asBool(value); ok {
		return nil
	}
	options, ok := asObject(value)
	if !ok {
		return errors.New("outbounds 中的 udp_over_tcp 必须是布尔值或对象")
	}
	if err := onlyKeys(options, keysOf("version"), "outbounds.udp_over_tcp"); err != nil {
		return err
	}
	if value, ok := options["version"]; ok {
		version, ok := asInt(value)
		if !ok || (version != 1 && version != 2) {
			return errors.New("outbounds 中的 udp_over_tcp.version 必须为 1 或 2")
		}
	}
	return nil
}

func validateMultiplexInbound(obj map[string]any, path string) error {
	if err := onlyKeys(obj, keysOf("enabled", "protocols", "max_streams_per_connection", "require_padding"), path); err != nil {
		return err
	}
	if err := boolField(obj, "enabled", path); err != nil {
		return err
	}
	if err := boolField(obj, "require_padding", path); err != nil {
		return err
	}
	if value, ok := obj["protocols"]; ok && value != nil {
		protocols, ok := stringSlice(value)
		if !ok || len(protocols) == 0 {
			return errors.New("protocols 必须是非空数组")
		}
		seen := map[string]struct{}{}
		for _, protocol := range protocols {
			if !validMultiplexProtocol(protocol) {
				return errors.New("protocols 包含不支持的协议")
			}
			if _, ok := seen[protocol]; ok {
				return errors.New("protocols 不能重复")
			}
			seen[protocol] = struct{}{}
		}
	}
	if err := intField(obj, "max_streams_per_connection", path, 1, 128); err != nil {
		return err
	}
	return nil
}

func validMultiplexProtocol(protocol string) bool {
	return protocol == "h2mux" || protocol == "smux" || protocol == "yamux"
}

func validateTuicPolicy(obj map[string]any, path string) error {
	if err := onlyKeys(obj, keysOf("brutal_mbps"), path); err != nil {
		return err
	}
	value, ok := obj["brutal_mbps"]
	if !ok {
		return errors.New("brutal_mbps 为必填字段")
	}
	mbps, ok := asFloat(value)
	if !ok || mbps <= 0 || mbps > float64(math.MaxUint32) {
		return errors.New("brutal_mbps 必须是大于 0 的数字")
	}
	return nil
}

func validateRouting(routing map[string]any, outbounds, nameservers map[string]struct{}) error {
	if err := onlyKeys(routing, keysOf("default_outbound", "interrupt_existing_connections", "resolve_destination", "sniff", "rules", "sub_rules"), "routing"); err != nil {
		return err
	}
	defaultOutbound, ok := asString(routing["default_outbound"])
	if !ok || strings.TrimSpace(defaultOutbound) == "" {
		return errors.New("routing.default_outbound 为必填字段")
	}
	if _, ok := outbounds[defaultOutbound]; !ok {
		return errors.New("routing.default_outbound 引用了不存在的出站")
	}
	for _, key := range []string{"interrupt_existing_connections", "resolve_destination"} {
		if err := boolField(routing, key, "routing"); err != nil {
			return err
		}
	}
	if value, ok := routing["sniff"]; ok {
		sniff, ok := asObject(value)
		if !ok {
			return errors.New("routing.sniff 必须是对象")
		}
		if err := validateSniff(sniff); err != nil {
			return err
		}
	}
	groups := map[string][]any{}
	if value, ok := routing["sub_rules"]; ok {
		subRules, ok := asObject(value)
		if !ok {
			return errors.New("routing.sub_rules 必须是对象")
		}
		for name, value := range subRules {
			if strings.TrimSpace(name) == "" {
				return errors.New("routing.sub_rules 的组名不能为空")
			}
			rules, ok := asArray(value)
			if !ok || len(rules) == 0 {
				return errors.New("routing.sub_rules 的规则组必须是非空数组")
			}
			groups[name] = rules
		}
	}
	topRules := []any{}
	if value, ok := routing["rules"]; ok {
		rules, ok := asArray(value)
		if !ok {
			return errors.New("routing.rules 必须是数组")
		}
		topRules = rules
	}
	validateRules := func(rules []any, path string) ([]string, error) {
		subRefs := []string{}
		for _, value := range rules {
			rule, ok := asObject(value)
			if !ok {
				return nil, fmt.Errorf("%s 的规则必须是对象", path)
			}
			ref, err := validateRule(rule, path, outbounds, nameservers, groups)
			if err != nil {
				return nil, err
			}
			if ref != "" {
				subRefs = append(subRefs, ref)
			}
		}
		return subRefs, nil
	}
	deps := map[string][]string{}
	topRefs, err := validateRules(topRules, "routing.rules")
	if err != nil {
		return err
	}
	deps[""] = topRefs
	groupNames := make([]string, 0, len(groups))
	for name := range groups {
		groupNames = append(groupNames, name)
	}
	sort.Strings(groupNames)
	for _, name := range groupNames {
		refs, err := validateRules(groups[name], "routing.sub_rules."+name)
		if err != nil {
			return err
		}
		deps[name] = refs
	}
	return validateSubRuleGraph(deps, groupNames)
}

func validateRule(rule map[string]any, path string, outbounds, nameservers map[string]struct{}, groups map[string][]any) (string, error) {
	if err := onlyKeys(rule, keysOf("match", "outbound", "sub_rule", "resolve_destination", "nameserver"), path); err != nil {
		return "", err
	}
	match, ok := rule["match"]
	if !ok {
		return "", fmt.Errorf("%s.match 为必填字段", path)
	}
	selector, ok := asObject(match)
	if !ok {
		return "", fmt.Errorf("%s.match 必须是对象", path)
	}
	if err := validateSelector(selector, path+".match"); err != nil {
		return "", err
	}
	outValue, hasOutbound := rule["outbound"]
	subValue, hasSubRule := rule["sub_rule"]
	if hasOutbound == hasSubRule {
		return "", fmt.Errorf("%s 必须且只能填写 outbound 或 sub_rule", path)
	}
	subRef := ""
	if hasOutbound {
		name, ok := asString(outValue)
		if !ok || strings.TrimSpace(name) == "" {
			return "", fmt.Errorf("%s.outbound 必须是字符串", path)
		}
		if _, ok := outbounds[name]; !ok {
			return "", fmt.Errorf("%s.outbound 引用了不存在的出站", path)
		}
	}
	if hasSubRule {
		name, ok := asString(subValue)
		if !ok || strings.TrimSpace(name) == "" {
			return "", fmt.Errorf("%s.sub_rule 必须是字符串", path)
		}
		if _, ok := groups[name]; !ok {
			return "", fmt.Errorf("%s.sub_rule 引用了不存在的规则组", path)
		}
		subRef = name
	}
	if err := boolField(rule, "resolve_destination", path); err != nil {
		return "", err
	}
	nameserverValue, hasNameserver := rule["nameserver"]
	if hasSubRule {
		// Oxrift only allows routing/DNS options on rules that point at an
		// outbound. A rule that jumps to a sub-rule group must keep them there.
		if _, ok := rule["nameserver"]; ok {
			return "", fmt.Errorf("%s 的子规则规则不能设置 nameserver", path)
		}
		if _, ok := rule["resolve_destination"]; ok {
			return "", fmt.Errorf("%s 的子规则规则不能设置 resolve_destination", path)
		}
	}
	if hasNameserver {
		names, ok := nameserverSelection(nameserverValue)
		if !ok || !nameserverNamesExist(names, nameservers) {
			return "", fmt.Errorf("%s.nameserver 引用了不存在的 DNS 上游", path)
		}
		if value, ok := rule["resolve_destination"]; ok {
			if resolve, ok := asBool(value); ok && !resolve {
				return "", fmt.Errorf("%s.nameserver 不能与 resolve_destination=false 同时使用", path)
			}
		}
	}
	return subRef, nil
}

func validateSubRuleGraph(deps map[string][]string, groups []string) error {
	state := map[string]int{}
	var visit func(string, int) error
	visit = func(node string, depth int) error {
		if state[node] == 1 {
			return errors.New("routing.sub_rules 不能循环引用")
		}
		if state[node] == 2 {
			return nil
		}
		if depth > 16 {
			return errors.New("routing.sub_rules 嵌套层级不能超过 16 层")
		}
		state[node] = 1
		for _, child := range deps[node] {
			if err := visit(child, depth+1); err != nil {
				return err
			}
		}
		state[node] = 2
		return nil
	}
	if err := visit("", 0); err != nil {
		return err
	}
	for _, name := range groups {
		if state[name] == 2 {
			continue
		}
		if err := visit(name, 0); err != nil {
			return err
		}
	}
	return nil
}

func validateSniff(sniff map[string]any) error {
	if err := onlyKeys(sniff, keysOf("enabled", "inbounds", "mode", "only_missing_domain", "timeout", "protocols", "skip_destination_cidrs"), "routing.sniff"); err != nil {
		return err
	}
	for _, key := range []string{"enabled", "only_missing_domain"} {
		if err := boolField(sniff, key, "routing.sniff"); err != nil {
			return err
		}
	}
	for _, key := range []string{"inbounds", "skip_destination_cidrs"} {
		if err := stringArrayField(sniff, key, "routing.sniff"); err != nil {
			return err
		}
	}
	if value, ok := sniff["mode"]; ok {
		mode, ok := asString(value)
		if !ok || (mode != "route_only" && mode != "override_destination") {
			return errors.New("routing.sniff.mode 不受支持")
		}
	}
	if value, ok := sniff["timeout"]; ok {
		if _, ok := asString(value); !ok {
			return errors.New("routing.sniff.timeout 必须是字符串")
		}
	}
	if value, ok := sniff["protocols"]; ok {
		protocols, ok := asObject(value)
		if !ok {
			return errors.New("routing.sniff.protocols 必须是对象")
		}
		for protocol, ports := range protocols {
			if protocol != "http" && protocol != "tls" && protocol != "quic" {
				return errors.New("routing.sniff.protocols 包含不支持的协议")
			}
			list, ok := asArray(ports)
			if !ok {
				return errors.New("routing.sniff.protocols 的端口必须是数组")
			}
			for _, port := range list {
				if !validPortSpec(port) {
					return errors.New("routing.sniff.protocols 包含无效端口")
				}
			}
		}
	}
	return nil
}

func validateSelector(selector map[string]any, path string) error {
	// asn and source_asn are intentionally absent: a panel policy cannot send
	// routing.asn_file, so ASN selectors would never work.
	if err := onlyKeys(selector, keysOf(
		"process_names", "process_paths", "process_name_regexes", "process_path_regexes",
		"uids", "package_names", "interfaces", "network_types", "wifi_ssids",
		"users", "user_ids", "ip_version", "domain_source", "domains",
		"domain_suffixes", "domain_keywords", "domain_wildcards", "domain_regexes",
		"ip_cidrs", "source_ip_cidrs", "geosite", "rule_set", "geoip", "source_geoip",
		"destination_ports", "source_ports", "network", "sniffed_protocols",
		"inbounds", "and", "or", "not",
	), path); err != nil {
		return err
	}
	for _, key := range []string{
		"process_names", "process_paths", "process_name_regexes", "process_path_regexes",
		"package_names", "interfaces", "network_types", "wifi_ssids",
		"users", "domains", "domain_suffixes", "domain_keywords", "domain_wildcards",
		"domain_regexes", "ip_cidrs", "source_ip_cidrs", "geosite", "geoip",
		"source_geoip", "inbounds",
	} {
		if err := stringArrayField(selector, key, path); err != nil {
			return err
		}
	}
	users, _ := stringSlice(selector["users"])
	userIDs, _ := intSlice(selector["user_ids"])
	if len(users) > 0 && len(userIDs) > 0 {
		return fmt.Errorf("%s 不能同时使用 users 和 user_ids", path)
	}
	if _, ok := selector["user_ids"]; ok {
		if _, ok := intSlice(selector["user_ids"]); !ok {
			return fmt.Errorf("%s.user_ids 必须是整数数组", path)
		}
	}
	if _, ok := selector["uids"]; ok {
		if _, ok := intSlice(selector["uids"]); !ok {
			return fmt.Errorf("%s.uids 必须是整数数组", path)
		}
	}
	for _, key := range []string{"destination_ports", "source_ports"} {
		if value, ok := selector[key]; ok {
			ports, ok := asArray(value)
			if !ok {
				return fmt.Errorf("%s.%s 必须是数组", path, key)
			}
			for _, port := range ports {
				if !validPortSpec(port) {
					return fmt.Errorf("%s.%s 包含无效端口", path, key)
				}
			}
		}
	}
	if err := selectorChoice(selector, path, "domain_source", map[string]bool{
		"auto": true, "original": true, "sniffed": true, "sni": true, "http_host": true,
	}); err != nil {
		return err
	}
	if value, ok := selector["network"]; ok {
		network, ok := asString(value)
		if !ok || (network != "tcp" && network != "udp") {
			return fmt.Errorf("%s.network 不受支持", path)
		}
	}
	if value, ok := selector["ip_version"]; ok {
		version, ok := asInt(value)
		if !ok || (version != 4 && version != 6) {
			return fmt.Errorf("%s.ip_version 必须为 4 或 6", path)
		}
	}
	if value, ok := selector["sniffed_protocols"]; ok {
		protocols, ok := stringSlice(value)
		if !ok {
			return fmt.Errorf("%s.sniffed_protocols 必须是字符串数组", path)
		}
		for _, protocol := range protocols {
			if protocol != "http" && protocol != "tls" && protocol != "quic" {
				return fmt.Errorf("%s.sniffed_protocols 包含不支持的协议", path)
			}
		}
	}
	ruleSet, hasRuleSet := selector["rule_set"]
	if hasRuleSet {
		values, ok := stringSlice(ruleSet)
		if !ok {
			return fmt.Errorf("%s.rule_set 必须是字符串数组", path)
		}
		if len(values) > 0 {
			return fmt.Errorf("%s.rule_set 需要 rule_providers，当前面板策略不支持", path)
		}
	}
	for _, key := range []string{"and", "or"} {
		value, ok := selector[key]
		if !ok {
			continue
		}
		children, ok := asArray(value)
		if !ok {
			return fmt.Errorf("%s.%s 必须是数组", path, key)
		}
		for _, child := range children {
			childObj, ok := asObject(child)
			if !ok {
				return fmt.Errorf("%s.%s 的子条件必须是对象", path, key)
			}
			if err := validateSelector(childObj, path+"."+key); err != nil {
				return err
			}
		}
	}
	if value, ok := selector["not"]; ok {
		child, ok := asObject(value)
		if !ok {
			return fmt.Errorf("%s.not 必须是对象", path)
		}
		if err := validateSelector(child, path+".not"); err != nil {
			return err
		}
	}
	return nil
}

func intSlice(value any) ([]int64, bool) {
	arr, ok := asArray(value)
	if !ok {
		return nil, false
	}
	out := make([]int64, 0, len(arr))
	for _, item := range arr {
		n, ok := asInt(item)
		if !ok {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

func selectorChoice(selector map[string]any, path, key string, allowed map[string]bool) error {
	value, ok := selector[key]
	if !ok {
		return nil
	}
	choice, ok := asString(value)
	if !ok || !allowed[choice] {
		return fmt.Errorf("%s.%s 不受支持", path, key)
	}
	return nil
}

func validateDNS(dns map[string]any, outbounds map[string]struct{}) (map[string]struct{}, error) {
	if err := onlyKeys(dns, keysOf(
		"default_nameserver", "fallback_nameserver", "fallback_filter",
		"proxy_server_nameserver", "direct_nameserver", "bootstrap_nameserver",
		"nameserver", "hosts", "rules", "cache", "fake_ip",
	), "dns"); err != nil {
		return nil, err
	}
	nameserverValue, ok := dns["nameserver"]
	if !ok {
		return nil, errors.New("dns.nameserver 为必填字段")
	}
	nameserverMap, ok := asObject(nameserverValue)
	if !ok {
		return nil, errors.New("dns.nameserver 必须是对象")
	}
	defined := make(map[string]struct{}, len(nameserverMap))
	for name, value := range nameserverMap {
		if strings.TrimSpace(name) == "" {
			return nil, errors.New("dns.nameserver 的名称不能为空")
		}
		defined[name] = struct{}{}
		if err := validateNameserver(value, outbounds); err != nil {
			return nil, err
		}
	}
	selection := func(key string, required bool) error {
		value, ok := dns[key]
		if !ok {
			if required {
				return fmt.Errorf("dns.%s 为必填字段", key)
			}
			return nil
		}
		names, ok := nameserverSelection(value)
		if !ok || len(names) < 1 || len(names) > 8 {
			return fmt.Errorf("dns.%s 必须引用 1 到 8 个 DNS 上游", key)
		}
		if !nameserverNamesExist(names, defined) {
			return fmt.Errorf("dns.%s 引用了不存在的 DNS 上游", key)
		}
		return nil
	}
	if err := selection("default_nameserver", true); err != nil {
		return nil, err
	}
	for _, key := range []string{"fallback_nameserver", "proxy_server_nameserver", "direct_nameserver"} {
		if err := selection(key, false); err != nil {
			return nil, err
		}
	}
	if value, ok := dns["fallback_filter"]; ok {
		filter, ok := asObject(value)
		if !ok {
			return nil, errors.New("dns.fallback_filter 必须是对象")
		}
		if err := onlyKeys(filter, keysOf("ip_cidrs", "geoip"), "dns.fallback_filter"); err != nil {
			return nil, err
		}
		for _, key := range []string{"ip_cidrs", "geoip"} {
			if err := stringArrayField(filter, key, "dns.fallback_filter"); err != nil {
				return nil, err
			}
		}
	}
	if err := stringArrayField(dns, "bootstrap_nameserver", "dns"); err != nil {
		return nil, err
	}
	if value, ok := dns["hosts"]; ok {
		hosts, ok := asObject(value)
		if !ok {
			return nil, errors.New("dns.hosts 必须是对象")
		}
		for name, value := range hosts {
			if strings.TrimSpace(name) == "" {
				return nil, errors.New("dns.hosts 的域名不能为空")
			}
			ips, ok := stringSlice(value)
			if !ok {
				return nil, errors.New("dns.hosts 的值必须是 IP 字符串数组")
			}
			for _, ip := range ips {
				if _, err := netip.ParseAddr(ip); err != nil {
					return nil, errors.New("dns.hosts 包含无效 IP")
				}
			}
		}
	}
	if value, ok := dns["rules"]; ok {
		rules, ok := asArray(value)
		if !ok {
			return nil, errors.New("dns.rules 必须是数组")
		}
		for _, value := range rules {
			rule, ok := asObject(value)
			if !ok {
				return nil, errors.New("dns.rules 的规则必须是对象")
			}
			if err := validateDNSRule(rule, defined); err != nil {
				return nil, err
			}
		}
	}
	if value, ok := dns["cache"]; ok {
		cache, ok := asObject(value)
		if !ok {
			return nil, errors.New("dns.cache 必须是对象")
		}
		if err := onlyKeys(cache, keysOf("max_entries"), "dns.cache"); err != nil {
			return nil, err
		}
		if err := intField(cache, "max_entries", "dns.cache", 0, 65536); err != nil {
			return nil, err
		}
	}
	if value, ok := dns["fake_ip"]; ok {
		fakeIP, ok := asObject(value)
		if !ok {
			return nil, errors.New("dns.fake_ip 必须是对象")
		}
		if err := validateFakeIP(fakeIP); err != nil {
			return nil, err
		}
	}
	return defined, nil
}

func validateNameserver(value any, outbounds map[string]struct{}) error {
	if address, ok := asString(value); ok {
		if strings.TrimSpace(address) == "" {
			return errors.New("dns.nameserver 的地址不能为空")
		}
		return nil
	}
	nameserver, ok := asObject(value)
	if !ok {
		return errors.New("dns.nameserver 的值必须是地址字符串或对象")
	}
	if err := onlyKeys(nameserver, keysOf("address", "via", "ecs", "response_filter"), "dns.nameserver"); err != nil {
		return err
	}
	address, ok := asString(nameserver["address"])
	if !ok || strings.TrimSpace(address) == "" {
		return errors.New("dns.nameserver.address 为必填字段")
	}
	if value, ok := nameserver["via"]; ok {
		via, ok := asString(value)
		if !ok {
			return errors.New("dns.nameserver.via 必须是字符串")
		}
		if _, ok := outbounds[via]; !ok {
			return errors.New("dns.nameserver.via 引用了不存在的出站")
		}
	}
	if value, ok := nameserver["ecs"]; ok {
		ecs, ok := asString(value)
		if !ok {
			return errors.New("dns.nameserver.ecs 必须是字符串")
		}
		if _, err := netip.ParsePrefix(ecs); err != nil {
			return errors.New("dns.nameserver.ecs 必须是 CIDR")
		}
	}
	if value, ok := nameserver["response_filter"]; ok {
		filter, ok := asObject(value)
		if !ok {
			return errors.New("dns.nameserver.response_filter 必须是对象")
		}
		if err := onlyKeys(filter, keysOf("ip_cidrs", "geoip"), "dns.nameserver.response_filter"); err != nil {
			return err
		}
		for _, key := range []string{"ip_cidrs", "geoip"} {
			if err := stringArrayField(filter, key, "dns.nameserver.response_filter"); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateDNSRule(rule map[string]any, nameservers map[string]struct{}) error {
	if err := onlyKeys(rule, keysOf("domains", "domain_suffixes", "domain_keywords", "domain_wildcards", "domain_regexes", "geosite", "rule_set", "nameserver"), "dns.rules"); err != nil {
		return err
	}
	for _, key := range []string{"domains", "domain_suffixes", "domain_keywords", "domain_wildcards", "domain_regexes", "geosite"} {
		if err := stringArrayField(rule, key, "dns.rules"); err != nil {
			return err
		}
	}
	if value, ok := rule["rule_set"]; ok {
		values, ok := stringSlice(value)
		if !ok {
			return errors.New("dns.rules.rule_set 必须是字符串数组")
		}
		if len(values) > 0 {
			return errors.New("dns.rules.rule_set 需要 rule_providers，当前面板策略不支持")
		}
	}
	value, ok := rule["nameserver"]
	if !ok {
		return errors.New("dns.rules.nameserver 为必填字段")
	}
	names, ok := nameserverSelection(value)
	if !ok || len(names) < 1 || len(names) > 8 || !nameserverNamesExist(names, nameservers) {
		return errors.New("dns.rules.nameserver 引用了不存在的 DNS 上游")
	}
	return nil
}

func validateFakeIP(fakeIP map[string]any) error {
	if err := onlyKeys(fakeIP, keysOf("enabled", "ipv4_range", "ipv6_range", "ttl", "max_entries", "exclude"), "dns.fake_ip"); err != nil {
		return err
	}
	if err := boolField(fakeIP, "enabled", "dns.fake_ip"); err != nil {
		return err
	}
	for _, key := range []string{"ipv4_range", "ipv6_range"} {
		if value, ok := fakeIP[key]; ok {
			text, ok := asString(value)
			if !ok {
				return fmt.Errorf("dns.fake_ip.%s 必须是 CIDR 字符串", key)
			}
			if _, err := netip.ParsePrefix(text); err != nil {
				return fmt.Errorf("dns.fake_ip.%s 必须是 CIDR 字符串", key)
			}
		}
	}
	if value, ok := fakeIP["ttl"]; ok {
		if _, ok := asString(value); !ok {
			return errors.New("dns.fake_ip.ttl 必须是字符串")
		}
	}
	if err := intField(fakeIP, "max_entries", "dns.fake_ip", 1, 65536); err != nil {
		return err
	}
	if value, ok := fakeIP["exclude"]; ok {
		exclude, ok := asObject(value)
		if !ok {
			return errors.New("dns.fake_ip.exclude 必须是对象")
		}
		if err := onlyKeys(exclude, keysOf("geosite", "rule_set", "domains", "domain_suffixes", "domain_keywords", "domain_wildcards", "domain_regexes"), "dns.fake_ip.exclude"); err != nil {
			return err
		}
		for _, key := range []string{"geosite", "domains", "domain_suffixes", "domain_keywords", "domain_wildcards", "domain_regexes"} {
			if err := stringArrayField(exclude, key, "dns.fake_ip.exclude"); err != nil {
				return err
			}
		}
		if value, ok := exclude["rule_set"]; ok {
			values, ok := stringSlice(value)
			if !ok {
				return errors.New("dns.fake_ip.exclude.rule_set 必须是字符串数组")
			}
			if len(values) > 0 {
				return errors.New("dns.fake_ip.exclude.rule_set 需要 rule_providers，当前面板策略不支持")
			}
		}
	}
	return nil
}

func nameserverSelection(value any) ([]string, bool) {
	if name, ok := asString(value); ok {
		return []string{name}, true
	}
	return stringSlice(value)
}

func nameserverNamesExist(names []string, defined map[string]struct{}) bool {
	seen := map[string]struct{}{}
	for _, name := range names {
		if strings.TrimSpace(name) == "" {
			return false
		}
		if _, ok := defined[name]; !ok {
			return false
		}
		if _, ok := seen[name]; ok {
			return false
		}
		seen[name] = struct{}{}
	}
	return true
}

func validateGeodata(geodata map[string]any) error {
	if err := onlyKeys(geodata, keysOf("geosite", "geoip", "refresh_interval"), "geodata"); err != nil {
		return err
	}
	if value, ok := geodata["refresh_interval"]; ok {
		if _, ok := asString(value); !ok {
			return errors.New("geodata.refresh_interval 必须是字符串")
		}
	}
	for _, key := range []string{"geosite", "geoip"} {
		value, ok := geodata[key]
		if !ok {
			continue
		}
		if err := validateGeoSource(value); err != nil {
			return err
		}
	}
	return nil
}

func validateGeoSource(value any) error {
	obj, ok := asObject(value)
	if !ok {
		return errors.New("geodata 的数据源必须是对象")
	}
	// Oxrift accepts either one source object or a map of named sources. A
	// single remote source is recognized by its url/file fields; everything else
	// is treated as a named map.
	if url, ok := obj["url"]; ok {
		if _, ok := asString(url); ok {
			return validateRemoteGeoSource(obj, "geodata")
		}
	}
	if _, ok := obj["file"]; ok {
		return errors.New("geodata 只允许 url 数据源，不允许 file")
	}
	if len(obj) == 0 {
		return errors.New("geodata 的命名数据源不能为空")
	}
	for name, source := range obj {
		if strings.TrimSpace(name) == "" || strings.ContainsAny(name, ":@") || strings.ContainsAny(name, " \t\r\n") {
			return errors.New("geodata 的数据源名称不正确")
		}
		sourceObj, ok := asObject(source)
		if !ok {
			return errors.New("geodata 的数据源必须是对象")
		}
		if err := validateRemoteGeoSource(sourceObj, "geodata."+name); err != nil {
			return err
		}
	}
	return nil
}

func validateRemoteGeoSource(obj map[string]any, path string) error {
	if _, ok := obj["file"]; ok {
		return errors.New("geodata 只允许 url 数据源，不允许 file")
	}
	if err := onlyKeys(obj, keysOf("url", "sha256", "refresh_interval"), path); err != nil {
		return err
	}
	url, ok := asString(obj["url"])
	if !ok || strings.TrimSpace(url) == "" {
		return errors.New("geodata 的数据源必须填写 url")
	}
	for _, key := range []string{"sha256", "refresh_interval"} {
		if value, ok := obj[key]; ok {
			if _, ok := asString(value); !ok {
				return fmt.Errorf("%s.%s 必须是字符串", path, key)
			}
		}
	}
	return nil
}
