package service

import (
	"context"
	"net"
	"strconv"
	"strings"
	"time"
)

// ExternalHealthItem is the compact row used by the DDNS health monitor tab
// and its API. It intentionally exposes only the fields the monitor needs, in
// addition to a few compatibility fields used by the existing admin page.
type ExternalHealthItem struct {
	NodeID              int64               `json:"node_id"`
	Name                string              `json:"name"`
	DDNSDomain          string              `json:"ddns_domain"`
	ProbeType           string              `json:"probe_type"`
	IPMode              string              `json:"ip_mode"`
	IPPort              string              `json:"ip_port"`
	IPPorts             []string            `json:"ip_ports"`
	Status              string              `json:"status"`
	ConsecutiveFailures int32               `json:"consecutive_failures"`
	NextRetryAt         *time.Time          `json:"next_retry_at"`
	LatencyMS           int32               `json:"latency_ms"`
	Uptime24H           *float64            `json:"uptime_24h"`
	Heartbeats          []ExternalHeartbeat `json:"heartbeats"`
	LastCheckedAt       *time.Time          `json:"last_checked_at"`
	LastDOHsyncAt       *time.Time          `json:"last_doh_sync_at"`
	LastError           string              `json:"last_error"`
	// The existing tab also displays the raw state and record type.
	HealthState    string `json:"health_state"`
	HealthEnabled  bool   `json:"health_enabled"`
	DDNSEnabled    bool   `json:"ddns_enabled"`
	HealthAlert    bool   `json:"health_alert"`
	DDNSRecordType string `json:"ddns_record_type"`
	Port           int32  `json:"port"`
	// In-memory metadata from the most recent DDNS proxy-pool check. The label
	// is always masked and never contains UUID/password/token values.
	ActiveProxyIndex int    `json:"active_proxy_index"`
	ActiveProxyLabel string `json:"active_proxy_label,omitempty"`
	ProxyPoolTotal   int    `json:"proxy_pool_total"`
	ProxyPoolHealthy int    `json:"proxy_pool_healthy"`
}

func externalHealthStatus(n *ExternalNode) string {
	if n == nil {
		return "error"
	}
	if n.HealthState == "config_error" || !n.HealthEnabled {
		return "error"
	}
	if n.HealthAlert || n.HealthState == "alert" {
		return "offline"
	}
	if n.HealthState == "retrying" {
		return "retrying"
	}
	if n.HealthState == "online" {
		return "online"
	}
	if n.HealthFailCount > 0 {
		return "retrying"
	}
	return "offline"
}

func externalHealthAddress(raw string, port int32) string {
	raw = strings.Trim(strings.TrimSpace(raw), "[]")
	if raw == "" {
		return ""
	}
	if port <= 0 {
		return raw
	}
	if strings.Contains(raw, ":") {
		// IPv6 literal requires brackets in host:port form.
		return net.JoinHostPort(raw, strconv.Itoa(int(port)))
	}
	return raw + ":" + strconv.Itoa(int(port))
}

func externalHealthAddresses(n *ExternalNode) []string {
	if n == nil {
		return nil
	}
	out := []string{}
	v4, v6 := strings.TrimSpace(n.DDNSLastIP), strings.TrimSpace(n.DDNSLastIPv6)
	switch n.DDNSRecordType {
	case "v6":
		if s := externalHealthAddress(v6, n.Port); s != "" {
			out = append(out, s)
		}
	case "both":
		if s := externalHealthAddress(v4, n.Port); s != "" {
			out = append(out, s)
		}
		if s := externalHealthAddress(v6, n.Port); s != "" {
			out = append(out, s)
		}
	default:
		if s := externalHealthAddress(v4, n.Port); s != "" {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		if s := externalHealthAddress(n.Host, n.Port); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// externalNodeMonitorsDDNS reports whether a node belongs in the DDNS health
// monitor. Hidden/disabled external nodes are excluded, and a node must either
// have DDNS enabled or carry a configured DDNS target domain.
func externalNodeMonitorsDDNS(n *ExternalNode) bool {
	return n != nil && n.Show && (n.DDNSEnabled || strings.TrimSpace(n.DDNSDomain) != "")
}

// HealthItems returns the DDNS health monitor rows. filter is all, online or
// alert; empty means all. The response is stable and ordered like List.
func (s *ExternalNodes) HealthItems(ctx context.Context, filter string) ([]ExternalHealthItem, error) {
	nodes, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	filter = strings.ToLower(strings.TrimSpace(filter))
	visible := make([]*ExternalNode, 0, len(nodes))
	for i := range nodes {
		n := &nodes[i]
		if !externalNodeMonitorsDDNS(n) {
			continue
		}
		status := externalHealthStatus(n)
		if filter == "online" && status != "online" {
			continue
		}
		if filter == "alert" && status == "online" {
			continue
		}
		visible = append(visible, n)
	}
	ids := make([]int64, len(visible))
	for i, n := range visible {
		ids[i] = n.ID
	}
	history, err := s.loadExternalHealthHistory(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]ExternalHealthItem, 0, len(visible))
	for _, n := range visible {
		status := externalHealthStatus(n)
		addresses := externalHealthAddresses(n)
		proxy := s.proxyStatus(n.ID)
		entry := history[n.ID]
		beats := entry.heartbeats
		if beats == nil {
			beats = []ExternalHeartbeat{}
		}
		out = append(out, ExternalHealthItem{
			NodeID:              n.ID,
			Name:                n.Name,
			DDNSDomain:          n.DDNSDomain,
			ProbeType:           normalizedExternalHealthMode(n.HealthMode),
			IPMode:              n.DDNSRecordType,
			IPPort:              strings.Join(addresses, ", "),
			IPPorts:             addresses,
			Status:              status,
			ConsecutiveFailures: n.HealthFailCount,
			NextRetryAt:         n.HealthNextRetryAt,
			LatencyMS:           n.HealthLastLatencyMS,
			Uptime24H:           entry.uptime,
			Heartbeats:          beats,
			LastCheckedAt:       n.HealthLastCheckAt,
			LastDOHsyncAt:       n.DDNSLastSyncAt,
			LastError:           n.HealthLastError,
			HealthState:         n.HealthState,
			HealthEnabled:       n.HealthEnabled,
			DDNSEnabled:         n.DDNSEnabled,
			HealthAlert:         n.HealthAlert,
			DDNSRecordType:      n.DDNSRecordType,
			Port:                n.Port,
			ActiveProxyIndex:    proxy.ActiveIndex,
			ActiveProxyLabel:    proxy.ActiveLabel,
			ProxyPoolTotal:      proxy.Total,
			ProxyPoolHealthy:    proxy.Healthy,
		})
	}
	return out, nil
}
