package v2node

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"

	"goboard/internal/node"
	"goboard/internal/store/db"
)

// Config builds the v2node /api/v2/server/config body for one node. It maps
// GoBoard's typed soga config to the gvboard v2node contract. Protocols the
// v2node core cannot run (socks5, Hysteria 1, NaiveProxy, SSR, WireGuard,
// AmneziaWG) are rejected while enabling the node, not silently emitted with
// missing fields. TUIC is supported by the v2node core and is emitted here.
func (s *Service) Config(ctx context.Context, server *db.Server) (*NodeConfig, error) {
	settings, err := s.nodeSettingsRow(ctx, server.ID)
	if err != nil {
		if errors.Is(err, ErrUnauthorized) {
			return nil, ErrUnauthorized
		}
		return nil, err
	}
	out, err := buildNodeConfig(server, settings, s.settings.Get().Server.PushInterval, s.settings.Get().Server.PullInterval)
	if err != nil {
		return nil, err
	}
	if s.nodes != nil {
		routes, routeErr := s.nodes.V2NodeRoutes(ctx, server)
		if routeErr != nil {
			return nil, routeErr
		}
		if len(routes) > 0 {
			out.Routes = routes
		}
	}
	if s.tracker != nil {
		s.tracker.Pulled(server.ID)
	}
	return out, nil
}

func buildNodeConfig(server *db.Server, settings *NodeSettings, pushInterval, pullInterval int32) (*NodeConfig, error) {
	protocol, ok := protocolName(server)
	if !ok {
		return nil, ErrUnauthorized
	}
	cfg := server.Config
	client := server.Client
	obfs, obfsPassword := cfg.Obfs, cfg.ObfsPassword
	if server.Protocol == node.Hysteria && obfs == node.ObfsPlain {
		obfs, obfsPassword = "", ""
	}
	if server.Protocol != node.Hysteria {
		obfs, obfsPassword = "", ""
	}
	out := &NodeConfig{
		Protocol:              protocol,
		ListenIP:              settings.ListenIP,
		ServerPort:            cfg.Port,
		TLS:                   nodeTLSMode(server),
		NetworkSettings:       nil,
		TrustedXForwardedFor:  append([]string{}, settings.TrustedXForwardedFor...),
		Flow:                  cfg.Flow,
		Cipher:                cfg.Cipher,
		PaddingScheme:         append([]string{}, cfg.PaddingScheme...),
		UpMbps:                int64(cfg.UpMbps),
		DownMbps:              int64(cfg.DownMbps),
		Obfs:                  obfs,
		ObfsPassword:          obfsPassword,
		IgnoreClientBandwidth: cfg.UpMbps == 0 && cfg.DownMbps == 0,
		BaseConfig: BaseConfig{
			PushInterval: pushInterval,
			PullInterval: pullInterval,
		},
	}
	if server.Protocol == node.VLess && cfg.Decryption != "" && cfg.Decryption != "none" {
		parts, ok := splitVLessEncryption(cfg.Decryption)
		if !ok || len(parts.keys) != 1 {
			return nil, ErrUnauthorized
		}
	}
	if cfg.Is2022() {
		out.ServerKey = cfg.Password
	}
	if server.Protocol == node.VLess {
		out.Encryption, out.EncryptionSettings = buildVLessEncryption(cfg.Decryption)
	}
	if server.Protocol == node.TUIC {
		out.CongestionControl, out.ZeroRTTHandshake = cfg.CongestionControl, cfg.ZeroRTTHandshake
	}
	out.TLSSettings = buildTLSSettings(server, settings, out.TLS)
	out.Network, out.NetworkSettings = buildNetwork(server)
	if server.Protocol == node.Mieru {
		out.PaddingScheme = nil
		out.ServerKey = ""
		out.Cipher = ""
		out.Flow = ""
		out.Encryption = ""
		out.Network = strings.ToLower(cfg.Transport)
		mtu := settings.MTU
		if mtu == 0 {
			mtu = 1400
		}
		multiplexing := client.Multiplexing
		if multiplexing == "" {
			multiplexing = "MULTIPLEXING_LOW"
		}
		rangeValue := settings.ServerPortRange
		out.MTU = int(mtu)
		out.TrafficPattern = cfg.TrafficPattern
		out.UserHintIsMandatory = settings.UserHintIsMandatory
		pb := []PortBinding{{Protocol: strings.ToUpper(out.Network)}}
		if rangeValue != "" {
			pb[0].PortRange = rangeValue
		} else {
			pb[0].Port = cfg.Port
		}
		out.PortBindings = pb
		out.NetworkSettings = map[string]any{
			"mtu":                    mtu,
			"multiplexing":           multiplexing,
			"handshake_mode":         "HANDSHAKE_STANDARD",
			"traffic_pattern":        cfg.TrafficPattern,
			"server_traffic_pattern": cfg.TrafficPattern,
			"server_port_range":      rangeValue,
			"user_hint_is_mandatory": settings.UserHintIsMandatory,
		}
	}
	// Only emit the Oxrift policy fields when configured. Nil fields must remain
	// absent so nodes without a policy keep the previous config and ETag.
	if len(settings.OxriftRouting) > 0 {
		out.OxriftRouting = settings.OxriftRouting
	}
	if len(settings.OxriftMultiplex) > 0 {
		out.OxriftMultiplex = settings.OxriftMultiplex
	}
	if len(settings.OxriftTuic) > 0 {
		out.OxriftTuic = settings.OxriftTuic
	}
	return out, nil
}

// buildVLessEncryption converts GoBoard's VLESS server decryption string
// into the v2node top-level method and encryption_settings object. The
// v2node server expects "mlkem768x25519plus" plus its mode/ticket/padding/key,
// not GoBoard's already joined decryption string.
func buildVLessEncryption(decryption string) (string, any) {
	parts, ok := splitVLessEncryption(decryption)
	if !ok || len(parts.keys) == 0 {
		return "", nil
	}
	// GoBoard allows several keys, while the gvboard v2node
	// encryption_settings has a single private_key field. supportsV2Node rejects
	// multi-key nodes before they can be enabled, so this always has one.
	settings := map[string]any{
		"mode":           parts.mode,
		"ticket":         parts.ticket,
		"private_key":    parts.keys[0],
		"server_padding": strings.Join(parts.padding, "."),
	}
	return "mlkem768x25519plus", settings
}

type vlessEncryptionParts struct {
	mode, ticket string
	padding      []string
	keys         []string
}

func splitVLessEncryption(decryption string) (vlessEncryptionParts, bool) {
	var out vlessEncryptionParts
	if decryption == "" || decryption == "none" || !strings.HasPrefix(decryption, "mlkem768x25519plus.") {
		return out, false
	}
	parts := strings.Split(decryption, ".")
	if len(parts) < 4 || len(parts) > 64 || !slices.Contains([]string{"native", "xorpub", "random"}, parts[1]) {
		return out, false
	}
	out.mode, out.ticket = parts[1], parts[2]
	seenKey := false
	for _, part := range parts[3:] {
		if len(part) >= 20 {
			seenKey = true
			out.keys = append(out.keys, part)
		} else if seenKey {
			return vlessEncryptionParts{}, false
		} else {
			out.padding = append(out.padding, part)
		}
	}
	return out, len(out.keys) > 0
}

func nodeTLSMode(server *db.Server) int {
	if server.Protocol == node.Hysteria {
		return 1
	}
	switch server.Config.TLSType {
	case node.TLS:
		return 1
	case node.TLSReality:
		return 2
	}
	if server.Protocol == node.Trojan || server.Protocol == node.AnyTLS || server.Protocol == node.TUIC {
		return 1
	}
	return 0
}

func buildTLSSettings(server *db.Server, settings *NodeSettings, mode int) TLSSettings {
	cfg, client := server.Config, server.Client
	out := TLSSettings{
		PrivateKey: cfg.PrivateKey,
		ShortIDs:   append([]string{}, cfg.ShortIDs...),
		ECHKey:     cfg.ECHKey,
	}
	if cfg.Dest != "" {
		// GoBoard stores REALITY as host:port. v2node expects Dest (host) and
		// ServerPort separately because it reconstructs "dest:server_port".
		if host, port, err := net.SplitHostPort(cfg.Dest); err == nil {
			out.Dest, out.ServerPort = host, port
		} else {
			out.Dest = cfg.Dest
		}
	}
	if len(cfg.ShortIDs) > 0 {
		out.ShortID = cfg.ShortIDs[0]
	}
	if len(cfg.ServerNames) > 0 {
		out.ServerNames = append([]string{}, cfg.ServerNames...)
		out.ServerName = cfg.ServerNames[0]
	}
	if strings.TrimSpace(client.SNI) != "" {
		out.ServerName = client.SNI
	}
	if out.ServerName == "" {
		out.ServerName = server.Host
	}
	if mode == 1 {
		out.CertMode = settings.CertMode
		out.CertFile = settings.CertFile
		out.KeyFile = settings.KeyFile
		out.Provider = settings.Provider
		out.DNSEnv = settings.DNSEnv
		out.TLSCert = settings.TLSCert
		out.TLSKey = settings.TLSKey
		if settings.RejectUnknownSNI {
			out.RejectUnknownSNI = "1"
		} else {
			out.RejectUnknownSNI = "0"
		}
		if len(out.ServerNames) == 0 && out.ServerName != "" {
			out.ServerNames = []string{out.ServerName}
		}
	}
	return out
}

func buildNetwork(server *db.Server) (string, any) {
	cfg, client := server.Config, server.Client
	path := cfg.Path
	if path == "" {
		path = "/"
	}
	host := strings.TrimSpace(client.Host)
	if host == "" {
		host = strings.TrimSpace(client.SNI)
	}
	if host == "" {
		host = server.Host
	}
	switch server.Protocol {
	case node.TUIC:
		return "", nil
	case node.Shadowsocks:
		if cfg.Obfs == node.ObfsHTTP {
			if cfg.Host != "" {
				host = cfg.Host
			}
			return "http", map[string]any{"path": path, "Host": host, "acceptProxyProtocol": false}
		}
		return "tcp", nil
	case node.Hysteria:
		return "", nil
	case node.Mieru:
		return strings.ToLower(cfg.Transport), nil
	case node.AnyTLS:
		return "tcp", nil
	case node.VMess, node.VLess, node.Trojan:
		network := cfg.StreamType
		if network == "" {
			network = "tcp"
		}
		switch network {
		case node.StreamWS:
			return network, map[string]any{"path": path, "headers": map[string]string{"Host": host}}
		case node.StreamGRPC:
			return network, map[string]any{"serviceName": cfg.ServiceName}
		case node.StreamHTTP, node.StreamH2:
			return network, map[string]any{"path": path, "host": host}
		case node.StreamXHTTP:
			if cfg.XHTTPSettings != nil {
				return network, cfg.XHTTPSettings
			}
			return network, map[string]any{"path": path, "host": host, "mode": "auto"}
		default:
			return network, nil
		}
	default:
		return "", nil
	}
}
