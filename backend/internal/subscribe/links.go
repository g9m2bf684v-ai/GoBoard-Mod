package subscribe

import (
	"cmp"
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

// links 返回 base64 编码的通用链接，每行一个节点。
func (r *Request) links() []byte {
	entries := collect(r, anyName, func(e endpoint) (string, bool, error) {
		line, err := link{e}.render()
		return line, true, err
	})
	lines := make([]string, len(entries))
	for i, e := range entries {
		lines[i] = e.value
	}
	return encodeBase64(strings.Join(lines, "\n"))
}

func encodeBase64(s string) []byte {
	return base64.StdEncoding.AppendEncode(nil, []byte(s))
}

type link struct{ endpoint }

func (l link) render() (string, error) {
	c := l.server.Config
	switch l.server.Protocol {
	case node.VMess:
		return l.vmess()
	case node.VLess:
		q := l.stream()
		q.Set("encryption", "none")
		if l.server.Client.Encryption != "" {
			q.Set("encryption", l.server.Client.Encryption)
		}
		if c.Flow != "" {
			q.Set("flow", c.Flow)
		}
		return l.withSecurity("vless", q)
	case node.Trojan:
		return l.withSecurity("trojan", l.stream())
	case node.AnyTLS:
		return l.withSecurity("anytls", url.Values{})
	case node.Hysteria:
		return l.hysteria(url.Values{})
	case node.Hysteria1:
		return l.hysteria1(), nil
	case node.TUIC:
		return l.tuic(), nil
	case node.Naive:
		return l.naive(), nil
	case node.SSR:
		return l.ssr()
	case node.Shadowsocks:
		return l.shadowsocks(), nil
	case node.Socks:
		info := l.username() + ":" + l.password()
		return l.url("socks", base64.RawURLEncoding.EncodeToString([]byte(info)), nil), nil
	case node.Mieru:
		return "", errors.New("mieru 没有通用链接格式")
	case node.WireGuard:
		return "", errors.New("WireGuard 没有通用分享链接")
	default:
		return "", fmt.Errorf("未知节点协议：%s", l.server.Protocol)
	}
}

// hysteria 返回 Hysteria 2 的链接，q 是客户端特有的参数。
func (l link) hysteria(q url.Values) (string, error) {
	c, client := l.server.Config, l.server.Client
	q.Set("sni", client.SNI)
	if client.AllowInsecure {
		q.Set("insecure", "1")
	}
	if client.Ports != "" {
		q.Set("mport", client.Ports)
	}
	if err := l.setECH(q); err != nil {
		return "", err
	}
	if c.Obfs == node.ObfsSalamander {
		q.Set("obfs", c.Obfs)
		q.Set("obfs-password", c.ObfsPassword)
	}
	return l.url("hysteria2", l.password(), q), nil
}

func (l link) tuic() string {
	c, client := l.server.Config, l.server.Client
	q := url.Values{"alpn": {"h3"}, "congestion_control": {c.CongestionControl}, "udp_relay_mode": {c.UDPRelayMode}}
	if c.ZeroRTTHandshake {
		q.Set("zero_rtt_handshake", "1")
	}
	if c.DisableSNI {
		q.Set("disable_sni", "1")
	}
	q.Set("sni", client.SNI)
	if client.AllowInsecure {
		q.Set("allow_insecure", "1")
	}
	return l.url("tuic", url.UserPassword(l.uuid(), l.password()).String(), q)
}

func (l link) naive() string {
	c, client := l.server.Config, l.server.Client
	scheme := "naive+https"
	if c.Transport == node.TransportUDP {
		scheme = "naive+quic"
	}
	q := url.Values{}
	if client.SNI != "" {
		q.Set("sni", client.SNI)
	}
	if client.AllowInsecure {
		q.Set("insecure", "1")
	}
	return l.url(scheme, url.UserPassword(l.username(), l.password()).String(), q)
}

func (l link) hysteria1() string {
	c, client := l.server.Config, l.server.Client
	q := url.Values{"protocol": {"udp"}, "auth": {l.password()}, "peer": {client.SNI}}
	if client.AllowInsecure {
		q.Set("insecure", "1")
	}
	up, down := client.UpMbps, client.DownMbps
	if up == 0 {
		up = c.UpMbps
	}
	if down == 0 {
		down = c.DownMbps
	}
	if up > 0 {
		q.Set("upmbps", strconv.Itoa(up))
	}
	if down > 0 {
		q.Set("downmbps", strconv.Itoa(down))
	}
	if c.Obfs == "xplus" && c.ObfsPassword != "" {
		q.Set("obfs", "xplus")
		q.Set("obfsParam", c.ObfsPassword)
	}
	if client.Ports != "" {
		q.Set("mport", client.Ports)
	}
	host := net.JoinHostPort(l.server.Host, strconv.Itoa(int(l.port())))
	return "hysteria://" + host + "/?" + spaceAsPercent.Replace(q.Encode()) + "#" + escape(l.name)
}

func (l link) ssr() (string, error) {
	c := l.server.Config
	if c.SSRProtocol == "" || c.Cipher == "" || c.SSRObfs == "" {
		return "", errors.New("SSR 缺少 protocol、method 或 obfs")
	}
	password := base64.RawURLEncoding.EncodeToString([]byte(l.password()))
	raw := net.JoinHostPort(l.server.Host, strconv.Itoa(int(l.port()))) + ":" +
		c.SSRProtocol + ":" + c.Cipher + ":" + c.SSRObfs + ":" + password
	params := []string{"remarks=" + base64.RawURLEncoding.EncodeToString([]byte(l.name))}
	if c.SSRObfsParam != "" {
		params = append(params, "obfsparam="+base64.RawURLEncoding.EncodeToString([]byte(c.SSRObfsParam)))
	}
	if c.SSRProtocolParam != "" {
		params = append(params, "protoparam="+base64.RawURLEncoding.EncodeToString([]byte(c.SSRProtocolParam)))
	}
	return "ssr://" + base64.RawURLEncoding.EncodeToString([]byte(raw+"/?"+strings.Join(params, "&"))), nil
}

// url 拼接链接，user 是已编码的用户信息。
func (l link) url(scheme, user string, q url.Values) string {
	u := scheme + "://" + user + "@" + net.JoinHostPort(l.server.Host, strconv.Itoa(int(l.port())))
	if len(q) > 0 {
		u += "?" + spaceAsPercent.Replace(q.Encode())
	}
	return u + "#" + escape(l.name)
}

// 标准库按表单规则把空格编码为 +，部分客户端会原样保留，原有的 + 此时已是 %2B
var spaceAsPercent = strings.NewReplacer("+", "%20")

// escape 编码字母、数字和 -_.~ 以外的全部字符。url.User 会保留 + 和 =，部分客户端会把 + 解成空格。
func escape(s string) string { return spaceAsPercent.Replace(url.QueryEscape(s)) }

// stream 返回传输方式参数。
func (l link) stream() url.Values {
	c := l.server.Config
	q := url.Values{"type": {c.StreamType}}
	switch c.StreamType {
	case node.StreamTCP:
	case node.StreamHTTP:
		// 分享链接里 type=http 指 HTTP/2，HTTP/1.1 伪装是 tcp 的头部类型
		q.Set("type", "tcp")
		q.Set("headerType", "http")
		q.Set("path", c.Path)
		q.Set("host", l.host())
	case node.StreamH2:
		q.Set("type", "http")
		q.Set("path", c.Path)
		q.Set("host", l.host())
	case node.StreamWS:
		q.Set("path", c.Path)
		q.Set("host", l.host())
	case node.StreamGRPC:
		q.Set("serviceName", c.ServiceName)
	case node.StreamXHTTP:
		q.Set("path", c.XHTTPSettings.Path)
		q.Set("mode", c.XHTTPSettings.Mode)
		if c.XHTTPSettings.Host != "" {
			q.Set("host", c.XHTTPSettings.Host)
		}
		if c.XHTTPSettings.Extra != nil {
			if extra, err := json.Marshal(c.XHTTPSettings.Extra); err == nil {
				q.Set("extra", string(extra))
			}
		}
	default:
		// Unknown transports are rejected before rendering; keep the link valid.
	}
	return q
}

func (l link) setECH(q url.Values) error {
	ech, err := l.server.Config.ECHConfigList()
	if ech != nil {
		q.Set("ech", base64.StdEncoding.EncodeToString(ech))
	}
	return err
}

func (l link) withSecurity(scheme string, q url.Values) (string, error) {
	c, client := l.server.Config, l.server.Client
	switch {
	case c.UsesTLS(l.server.Protocol):
		q.Set("security", "tls")
		q.Set("sni", client.SNI)
		if fingerprint := client.UTLS(); fingerprint != "" {
			q.Set("fp", fingerprint)
		}
		if len(client.ALPN) > 0 {
			q.Set("alpn", strings.Join(client.ALPN, ","))
		}
		if client.AllowInsecure {
			// 各客户端读取的参数名不同
			q.Set("allowInsecure", "1")
			q.Set("insecure", "1")
		}
		if err := l.setECH(q); err != nil {
			return "", err
		}
	case c.TLSType == node.TLSReality:
		key, shortID, err := l.reality()
		if err != nil {
			return "", err
		}
		q.Set("security", "reality")
		q.Set("sni", client.ServerName(c))
		q.Set("fp", client.UTLS())
		q.Set("pbk", key)
		q.Set("sid", shortID)
	default:
		q.Set("security", "none")
	}
	account := l.password()
	if scheme == "vless" {
		account = l.uuid()
	}
	return l.url(scheme, account, q), nil
}

func (l link) vmess() (string, error) {
	c, client := l.server.Config, l.server.Client
	// 该格式没有 ECH 字段，不带 ECH 的连接 soga 同样接受
	q := l.stream()
	v := map[string]string{
		"v": "2", "ps": l.name, "add": l.server.Host, "port": strconv.Itoa(int(l.port())),
		"id": l.uuid(), "aid": "0", "scy": "auto", "net": c.StreamType, "type": cmp.Or(q.Get("headerType"), "none"),
		"host": "", "path": "", "tls": "", "sni": "",
	}
	if c.StreamType == node.StreamHTTP {
		v["net"] = "tcp"
	}
	v["host"], v["path"] = q.Get("host"), q.Get("path")
	if c.StreamType == node.StreamGRPC {
		v["path"] = c.ServiceName
	}
	if c.TLSType == node.TLS {
		v["tls"], v["sni"], v["fp"], v["alpn"] = "tls", client.SNI, client.UTLS(), strings.Join(client.ALPN, ",")
		if client.AllowInsecure {
			v["allowInsecure"] = "1"
		}
	}
	b, err := json.Marshal(v)
	return "vmess://" + base64.StdEncoding.EncodeToString(b), err
}

func (l link) shadowsocks() string {
	c := l.server.Config
	password := l.shadowsocksPassword()
	// SIP002 规定 AEAD 用 base64 编码用户信息，SIP022（2022 系列）规定用百分号编码
	user := base64.RawURLEncoding.EncodeToString([]byte(c.Cipher + ":" + password))
	if c.Is2022() {
		user = escape(c.Cipher) + ":" + escape(password)
	}
	var q url.Values
	if options := simpleObfs(c); options != "" {
		q = url.Values{"plugin": {"obfs-local;" + options}}
	}
	return l.url("ss", user, q)
}
