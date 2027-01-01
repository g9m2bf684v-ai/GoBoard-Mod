package v2node

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"strconv"
	"strings"

	"goboard/internal/httpx"
	"goboard/internal/node"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

var (
	certModes = map[string]bool{"": true, "none": true, "http": true, "dns": true, "self": true, "file": true, "remote": true}
	portRange = regexp.MustCompile(`^([0-9]{1,5})(?:-([0-9]{1,5}))?$`)
)

// protocolName maps GoBoard's protocol names to the v2node config protocol.
// Socks5 is not implemented by v2node and must stay on soga/GoBoardNode.
func protocolName(server *db.Server) (string, bool) {
	switch server.Protocol {
	case node.VMess, node.VLess, node.Trojan, node.Shadowsocks, node.AnyTLS, node.Mieru, node.TUIC:
		return string(server.Protocol), true
	case node.Hysteria:
		return "hysteria2", true
	default:
		return "", false
	}
}

func supportsV2Node(server *db.Server) bool {
	if _, ok := protocolName(server); !ok {
		return false
	}
	if server.ParentID != nil {
		return false
	}
	if server.Protocol == node.VLess && server.Config.Decryption != "" && server.Config.Decryption != "none" {
		parts, ok := splitVLessEncryption(server.Config.Decryption)
		if !ok || len(parts.keys) != 1 {
			return false
		}
	}
	switch server.Protocol {
	case node.Shadowsocks:
		// v2node SS supports tcp and HTTP obfuscation only. Target's SS TLS
		// obfs has no equivalent in the gvboard v2node contract.
		if server.Config.Obfs == node.ObfsTLS {
			return false
		}
		// SS2022 is supported when the per-node compatibility flag selects
		// v2node's base64(uuid[:n]) derivation. normalizeNodeSettings enforces
		// that mode, and subscription rendering follows the same switch.
		return true
	case node.VMess, node.VLess:
		switch server.Config.StreamType {
		case "", node.StreamTCP, node.StreamWS, node.StreamGRPC, node.StreamXHTTP:
			return true
		default:
			// h2/http exist in soga but not in the v2node inbound builder.
			return false
		}
	case node.Trojan:
		switch server.Config.StreamType {
		case "", node.StreamTCP, node.StreamWS, node.StreamGRPC:
			return true
		default:
			return false
		}
	case node.Hysteria, node.TUIC, node.AnyTLS, node.Mieru:
		return true
	}
	return false
}

func needsCertificate(server *db.Server) bool {
	if server.Protocol == node.Hysteria {
		return true
	}
	return server.Config.UsesTLS(server.Protocol)
}

// GetNodeSettings returns the v2node settings of a server. It also works for a
// server that has not been enabled yet, returning enabled=false.
func (s *Service) GetNodeSettings(ctx context.Context, serverID int64) (*NodeSettingsView, error) {
	row, err := s.store.ServerByID(ctx, serverID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, httpx.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	out := &NodeSettingsView{NodeID: serverID, Name: row.Name, Protocol: string(row.Protocol), NodeToken: s.NodeToken(serverID)}
	settings, err := s.nodeSettingsRowAdmin(ctx, serverID)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	out.Enabled = true
	out.NodeSettings = *settings
	return out, nil
}

// nodeSettingsRowAdmin is like nodeSettingsRow but distinguishes a missing
// row from an invalid disabled node. Admin listing must still work for
// disabled servers.
func (s *Service) nodeSettingsRowAdmin(ctx context.Context, serverID int64) (*NodeSettings, error) {
	row := &NodeSettings{ServerID: serverID}
	var machineID sql.NullInt64
	var trustedJSON, cert, key, tlsCert, tlsKey sql.NullString
	var oxriftRouting, oxriftMultiplex, oxriftTuic sql.NullString
	err := s.store.DB.QueryRowContext(ctx, `
		SELECT machine_id, listen_ip, trusted_x_forwarded_for, cert_mode, cert_file, key_file,
		       provider, dns_env, tls_cert, tls_key, reject_unknown_sni, mtu,
		       server_port_range, user_hint_is_mandatory, audit_enable, ss2022_mode, sort, created_at, updated_at,
		       oxrift_routing, oxrift_multiplex, oxrift_tuic
		FROM v2node_node WHERE server_id = ?`, serverID).Scan(
		&machineID, &row.ListenIP, &trustedJSON, &row.CertMode, &cert, &key,
		&row.Provider, &row.DNSEnv, &tlsCert, &tlsKey, &row.RejectUnknownSNI, &row.MTU,
		&row.ServerPortRange, &row.UserHintIsMandatory, &row.AuditEnable, &row.SS2022Mode, &row.Sort, &row.CreatedAt, &row.UpdatedAt,
		&oxriftRouting, &oxriftMultiplex, &oxriftTuic,
	)
	if err != nil {
		return nil, err
	}
	if machineID.Valid {
		id := machineID.Int64
		row.MachineID = &id
	}
	if trustedJSON.Valid {
		if err := json.Unmarshal([]byte(trustedJSON.String), &row.TrustedXForwardedFor); err != nil {
			return nil, err
		}
	}
	row.CertFile, row.KeyFile = cert.String, key.String
	row.TLSCert, row.TLSKey = tlsCert.String, tlsKey.String
	row.OxriftRouting = rawJSONColumn(oxriftRouting)
	row.OxriftMultiplex = rawJSONColumn(oxriftMultiplex)
	row.OxriftTuic = rawJSONColumn(oxriftTuic)
	return row, nil
}

// SaveNodeSettings validates and upserts the v2node settings of one server.
// Machine assignment is intentionally untouched (only the machine API can
// change it).
func (s *Service) SaveNodeSettings(ctx context.Context, serverID int64, in NodeSettingsInput) (*NodeSettingsView, error) {
	row, err := s.store.ServerByID(ctx, serverID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, httpx.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if !supportsV2Node(&row) {
		return nil, httpx.Invalid("该节点协议或传输方式不能由 v2node 运行")
	}
	settings, err := normalizeNodeSettings(&row, in)
	if err != nil {
		return nil, err
	}
	trusted, _ := json.Marshal(settings.TrustedXForwardedFor)
	_, err = s.store.DB.ExecContext(ctx, `
		INSERT INTO v2node_node (server_id, listen_ip, trusted_x_forwarded_for, cert_mode, cert_file, key_file,
			provider, dns_env, tls_cert, tls_key, reject_unknown_sni, mtu, server_port_range,
			user_hint_is_mandatory, audit_enable, ss2022_mode,
			oxrift_routing, oxrift_multiplex, oxrift_tuic)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE listen_ip = VALUES(listen_ip), trusted_x_forwarded_for = VALUES(trusted_x_forwarded_for),
			cert_mode = VALUES(cert_mode), cert_file = VALUES(cert_file), key_file = VALUES(key_file),
			provider = VALUES(provider), dns_env = VALUES(dns_env), tls_cert = VALUES(tls_cert), tls_key = VALUES(tls_key),
			reject_unknown_sni = VALUES(reject_unknown_sni), mtu = VALUES(mtu),
			server_port_range = VALUES(server_port_range), user_hint_is_mandatory = VALUES(user_hint_is_mandatory),
			audit_enable = VALUES(audit_enable), ss2022_mode = VALUES(ss2022_mode),
			oxrift_routing = VALUES(oxrift_routing), oxrift_multiplex = VALUES(oxrift_multiplex),
			oxrift_tuic = VALUES(oxrift_tuic)`,
		serverID, settings.ListenIP, string(trusted), settings.CertMode, settings.CertFile, settings.KeyFile,
		settings.Provider, settings.DNSEnv, settings.TLSCert, settings.TLSKey, settings.RejectUnknownSNI,
		settings.MTU, settings.ServerPortRange, settings.UserHintIsMandatory, settings.AuditEnable, settings.SS2022Mode,
		rawJSONValue(settings.OxriftRouting), rawJSONValue(settings.OxriftMultiplex), rawJSONValue(settings.OxriftTuic))
	if err != nil {
		if store.IsDuplicate(err) {
			return nil, httpx.Conflict("该节点已配置 v2node")
		}
		return nil, err
	}
	return s.GetNodeSettings(ctx, serverID)
}

func normalizeNodeSettings(server *db.Server, in NodeSettingsInput) (NodeSettings, error) {
	out := NodeSettings{
		ServerID: server.ID, ListenIP: strings.TrimSpace(in.ListenIP), CertMode: strings.ToLower(strings.TrimSpace(in.CertMode)),
		CertFile: strings.TrimSpace(in.CertFile), KeyFile: strings.TrimSpace(in.KeyFile), Provider: strings.TrimSpace(in.Provider),
		DNSEnv: strings.TrimSpace(in.DNSEnv), TLSCert: in.TLSCert, TLSKey: in.TLSKey,
		RejectUnknownSNI: in.RejectUnknownSNI, MTU: in.MTU, ServerPortRange: strings.TrimSpace(in.ServerPortRange),
		UserHintIsMandatory: in.UserHintIsMandatory, AuditEnable: in.AuditEnable,
		SS2022Mode: strings.ToLower(strings.TrimSpace(in.SS2022Mode)),
	}
	if out.ListenIP == "" {
		out.ListenIP = "0.0.0.0"
	}
	if ip, err := netip.ParseAddr(out.ListenIP); err != nil || ip.Zone() != "" {
		return out, httpx.Invalid("监听地址不是正确的 IP")
	}
	if len(in.TrustedXForwardedFor) > 64 {
		return out, httpx.Invalid("信任的转发头最多 64 项")
	}
	for _, raw := range in.TrustedXForwardedFor {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if strings.Contains(raw, "/") {
			if _, err := netip.ParsePrefix(raw); err != nil {
				return out, httpx.Invalidf("信任的转发头 %q 不是合法的 CIDR", raw)
			}
		} else if _, err := netip.ParseAddr(raw); err != nil {
			return out, httpx.Invalidf("信任的转发头 %q 不是合法的 IP", raw)
		}
		out.TrustedXForwardedFor = append(out.TrustedXForwardedFor, raw)
	}
	out.TrustedXForwardedFor = append([]string{}, out.TrustedXForwardedFor...)
	if !certModes[out.CertMode] {
		return out, httpx.Invalid("证书模式只能是 none、http、dns、self、file 或 remote")
	}
	tls := needsCertificate(server)
	if tls && out.CertMode == "" {
		out.CertMode = "http"
	}
	if out.CertMode == "file" && (out.CertFile == "" || out.KeyFile == "") {
		return out, httpx.Invalid("证书模式为 file 时必须填写证书与私钥路径")
	}
	if out.CertMode == "dns" && out.Provider == "" {
		return out, httpx.Invalid("证书模式为 dns 时必须填写 DNS 服务商")
	}
	if out.CertMode == "remote" && tls && (out.TLSCert == "" || out.TLSKey == "") {
		return out, httpx.Invalid("证书模式为 remote 时必须填写证书与私钥")
	}
	if server.Config.Is2022() {
		// The v2node core derives SS2022 user keys as base64(uuid[:n]). The
		// default is chosen automatically for SS2022 nodes; lower-case standard
		// is rejected so a node can never authenticate no clients silently.
		if out.SS2022Mode == "" {
			out.SS2022Mode = "v2node"
		}
		if out.SS2022Mode != "v2node" {
			return out, httpx.Invalid("SS2022 节点必须使用 v2node 兼容派生模式")
		}
	} else {
		if out.SS2022Mode != "" && out.SS2022Mode != "standard" {
			return out, httpx.Invalid("只有 SS2022 节点需要选择派生模式")
		}
		out.SS2022Mode = "standard"
	}
	if server.Protocol == node.Mieru {
		if out.MTU == 0 {
			out.MTU = 1400
		}
		if out.MTU < 1280 || out.MTU > 1500 {
			return out, httpx.Invalid("MTU 必须在 1280 到 1500 之间")
		}
	} else {
		out.MTU = 0
	}
	if out.ServerPortRange != "" {
		from, to, ok := parsePortPair(out.ServerPortRange)
		if !ok {
			return out, httpx.Invalid("端口段格式应为 2012-2022，且范围为 1 到 65535")
		}
		out.ServerPortRange = fmt.Sprintf("%d-%d", from, to)
	}
	routing, err := normalizeOxriftRouting(in.OxriftRouting)
	if err != nil {
		return out, err
	}
	multiplex, err := normalizeOxriftMultiplex(server, in.OxriftMultiplex)
	if err != nil {
		return out, err
	}
	tuic, err := normalizeOxriftTuic(server, in.OxriftTuic)
	if err != nil {
		return out, err
	}
	out.OxriftRouting, out.OxriftMultiplex, out.OxriftTuic = routing, multiplex, tuic
	return out, nil
}

// DeleteNodeSettings removes the v2node marker from a node. Nodes owned by a
// machine must be removed from the machine first.
func (s *Service) DeleteNodeSettings(ctx context.Context, serverID int64) error {
	var machine sql.NullInt64
	err := s.store.DB.QueryRowContext(ctx, `SELECT machine_id FROM v2node_node WHERE server_id = ?`, serverID).Scan(&machine)
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if machine.Valid {
		return httpx.Conflict("节点仍属于节点机，请先从节点机移除")
	}
	_, err = s.store.DB.ExecContext(ctx, `DELETE FROM v2node_node WHERE server_id = ?`, serverID)
	return err
}

func parsePortPair(value string) (int, int, bool) {
	m := portRange.FindStringSubmatch(strings.TrimSpace(value))
	if m == nil {
		return 0, 0, false
	}
	from, err := strconv.Atoi(m[1])
	if err != nil || from < 1 || from > 65535 {
		return 0, 0, false
	}
	to := from
	if m[2] != "" {
		to, err = strconv.Atoi(m[2])
		if err != nil || to < 1 || to > 65535 || to < from {
			return 0, 0, false
		}
	}
	return from, to, true
}

// Nodes lists every server that is configured as a v2node node. It is used by
// the admin machine form; the normal server list remains the soga list.
func (s *Service) Nodes(ctx context.Context) ([]NodeSummary, error) {
	rows, err := s.store.DB.QueryContext(ctx, `SELECT s.id, s.name, s.protocol, v.machine_id, s.enabled, v.sort
		FROM v2node_node v JOIN server s ON s.id = v.server_id ORDER BY v.sort, s.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NodeSummary{}
	for rows.Next() {
		var n NodeSummary
		var machine sql.NullInt64
		if err := rows.Scan(&n.ID, &n.Name, &n.Protocol, &machine, &n.Enabled, &n.Sort); err != nil {
			return nil, err
		}
		if machine.Valid {
			id := machine.Int64
			n.MachineID = &id
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// SortNodes persists the admin display order of v2node-enabled nodes.
func (s *Service) SortNodes(ctx context.Context, ids []int64) error {
	return s.store.Tx(ctx, func(tx *sql.Tx, _ *queryer) error {
		return batchUpdateSort(ctx, tx, "v2node_node", "server_id", ids)
	})
}
