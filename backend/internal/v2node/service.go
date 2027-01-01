package v2node

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"net/netip"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"goboard/internal/httpx"
	"goboard/internal/online"
	"goboard/internal/service"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

const (
	enrollTTL = 30 * time.Minute
	// touchEvery mirrors the source panel: avoid writing the machine row on
	// every config poll from every node.
	touchEvery = time.Minute
	// defaultPullWindow keeps the online indicator visible even when the
	// configured pull interval is very short.
	onlineWindow = 180 * time.Second
)

// Service is the v2node/machine service. It uses the panel's existing
// database, settings, traffic service and online tracker rather than adding
// another store or a Redis dependency.
type settingsSource interface {
	Get() *service.Settings
}

type Service struct {
	store    *store.Store
	settings settingsSource
	nodes    *service.Nodes
	tracker  *online.Tracker
	loads    *service.Loads
	now      func() time.Time

	usersMu     sync.Mutex
	usersCache  map[string]userCacheEntry
	usersFlight singleflight.Group
}

func New(s *store.Store, settings *service.SettingsStore, nodes *service.Nodes, tracker *online.Tracker, loads ...*service.Loads) *Service {
	out := &Service{store: s, settings: settings, nodes: nodes, tracker: tracker, now: time.Now}
	if len(loads) > 0 {
		out.loads = loads[0]
	}
	return out
}

func (s *Service) timeNow() time.Time {
	if s.now == nil {
		return time.Now().UTC()
	}
	return s.now().UTC()
}

// NodeToken returns the current node-scoped token for the admin UI. The raw
// shared node key is never returned.
func (s *Service) NodeToken(nodeID int64) string {
	return NodeToken(string(s.settings.Get().Server.NodeKey), nodeID)
}

func (s *Service) machineWindow() time.Duration {
	return max(time.Duration(s.settings.Get().Server.PullInterval)*3*time.Second, onlineWindow)
}

func (s *Service) getServer(ctx context.Context, id int64) (*db.Server, error) {
	if id <= 0 {
		return nil, ErrUnauthorized
	}
	row, err := s.store.ServerByID(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUnauthorized
	}
	if err != nil {
		return nil, err
	}
	if !row.Enabled || row.ParentID != nil {
		return nil, ErrUnauthorized
	}
	return &row, nil
}

// nodeSettingsRow returns the v2node-only settings and verifies the server is
// enabled for v2node. A missing row means the node was never enabled.
func (s *Service) nodeSettingsRow(ctx context.Context, serverID int64) (*NodeSettings, error) {
	row, err := s.nodeSettingsRowAdmin(ctx, serverID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUnauthorized
	}
	return row, err
}

// AuthenticateNode validates a v2node node request. It accepts either the
// per-node HMAC token or a machine credential restricted to the same machine
// that owns the node. node_type must be v2node; other node protocols keep
// using the soga API.
func (s *Service) AuthenticateNode(ctx context.Context, nodeID int64, nodeType, token, ip string) (*NodeAuth, error) {
	if !strings.EqualFold(strings.TrimSpace(nodeType), "v2node") || nodeID <= 0 || token == "" {
		return nil, ErrUnauthorized
	}
	server, err := s.getServer(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	if _, err := s.nodeSettingsRow(ctx, nodeID); err != nil {
		if errors.Is(err, ErrUnauthorized) {
			return nil, ErrUnauthorized
		}
		return nil, err
	}
	if !supportsV2Node(server) {
		return nil, ErrUnauthorized
	}
	if isMachineToken(token) {
		m, err := s.machineByToken(ctx, token)
		if err != nil {
			return nil, err
		}
		var owned int
		if err := s.store.DB.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM v2node_node WHERE server_id = ? AND machine_id = ?`, nodeID, m.ID).Scan(&owned); err != nil {
			return nil, err
		}
		if owned == 0 {
			return nil, ErrUnauthorized
		}
		id := m.ID
		return &NodeAuth{Server: server, MachineID: &id}, nil
	}
	if !tokenMatches(s.NodeToken(nodeID), token) {
		if !s.settings.Get().Server.AllowLegacySharedToken ||
			!tokenMatches(string(s.settings.Get().Server.NodeKey), token) {
			return nil, ErrUnauthorized
		}
	}
	return &NodeAuth{Server: server}, nil
}

// AuthenticateMachine validates a machine credential from the machine config
// endpoint. Only credentials with the gvm_ prefix are considered.
func (s *Service) AuthenticateMachine(ctx context.Context, token string) (*Machine, error) {
	if !isMachineToken(token) {
		return nil, ErrUnauthorized
	}
	return s.machineByToken(ctx, token)
}

func (s *Service) machineByToken(ctx context.Context, token string) (*Machine, error) {
	if !isMachineToken(token) {
		return nil, ErrUnauthorized
	}
	hash := TokenHash(token)
	row := s.store.DB.QueryRowContext(ctx, `SELECT `+machineColumns+` FROM node_machine WHERE token_hash = ?`, hash)
	m, err := scanMachine(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUnauthorized
	}
	if err != nil {
		return nil, err
	}
	m.Enrolled = true
	m.Online = m.LastSeenAt != nil && s.timeNow().Sub(*m.LastSeenAt) <= s.machineWindow()
	return m, nil
}

func decodeStringList(raw string, out *[]string) error {
	if strings.TrimSpace(raw) == "" {
		*out = []string{}
		return nil
	}
	return jsonUnmarshal(raw, out)
}

func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.Repeat("?,", n-1) + "?"
}

// splitHostPortNode strips the optional "_nodeID" suffix sent by Soga/v2node
// alive reports. It returns the pure IP or the original string on failure.
func splitHostPortNode(raw string) string {
	raw = strings.TrimSpace(raw)
	if ip, _, ok := strings.Cut(raw, "_"); ok {
		return strings.TrimSpace(ip)
	}
	return raw
}

// maxAliveIPsPerUser 与 soga 的 IPList 解码上限一致，避免一个节点用超大
// alive 列表占满在线状态内存。
const maxAliveIPsPerUser = 256

func parseAliveIPs(items []string) []netip.Addr {
	out := make([]netip.Addr, 0, min(len(items), maxAliveIPsPerUser))
	seen := make(map[netip.Addr]struct{}, min(len(items), maxAliveIPsPerUser))
	for _, raw := range items {
		if len(out) >= maxAliveIPsPerUser {
			break
		}
		ip, err := netip.ParseAddr(splitHostPortNode(raw))
		if err != nil {
			continue
		}
		ip = ip.Unmap().WithZone("")
		if _, ok := seen[ip]; ok {
			continue
		}
		seen[ip] = struct{}{}
		out = append(out, ip)
	}
	return out
}

type queryer = db.Queries

func invalid(message string) error { return httpx.Invalid(message) }

// AuditRules returns the block rules a v2node node should load.
func (s *Service) AuditRules(ctx context.Context, server *db.Server) ([]AuditRule, error) {
	rules, err := s.nodes.AuditRulesForV2(ctx, server)
	if err != nil {
		return nil, err
	}
	out := make([]AuditRule, len(rules))
	for i, rule := range rules {
		out[i] = AuditRule{ID: rule.ID, Action: rule.Action, Match: rule.Match}
	}
	return out, nil
}

// ReportAudit records audit hits. The existing audit_log store aggregates by
// user, node, rule and day; v2node record fields such as target/IP are not
// persisted because the soga audit log schema has no detail columns.
func (s *Service) ReportAudit(ctx context.Context, server *db.Server, records []AuditRecord) error {
	if len(records) > 20000 {
		records = records[:20000]
	}
	events := make([]service.AuditEvent, len(records))
	for i, record := range records {
		events[i] = service.AuditEvent{
			UserID: record.UserID, AuditID: record.RuleID, Count: record.Count,
			Action: service.RouteAction(strings.ToLower(strings.TrimSpace(record.Action))),
		}
	}
	return s.nodes.AddAuditEvents(ctx, server, events)
}

// ReportMetrics records the host metrics sent on node and machine config
// heartbeats. Metrics are best-effort telemetry: a malformed value is ignored
// by the HTTP handler, not stored as zero and never logged.
func (s *Service) ReportMetrics(_ context.Context, serverID int64, metrics *Metrics) error {
	if serverID <= 0 || metrics == nil {
		return nil
	}
	cpu := math.Min(math.Max(metrics.CPU, 0), 100)
	status := online.Status{
		CPU:       cpu,
		MemUsed:   metrics.MemUsed,
		MemTotal:  metrics.MemTotal,
		DiskUsed:  metrics.DiskUsed,
		DiskTotal: metrics.DiskTotal,
		Uptime:    metrics.Uptime,
	}
	if s.tracker != nil {
		s.tracker.SetStatus(serverID, status)
	}
	if s.loads != nil {
		s.loads.RecordID(serverID, status)
	}
	return nil
}
