package service

import (
	"context"
	"log/slog"
	"strings"
	"time"
)

const (
	externalHealthUptimeWindow      = 24 * time.Hour
	externalHealthHeartbeatLimit    = 60
	externalDDNSCheckRetention      = 48 * time.Hour
	externalDDNSHistoryRetention    = 30 * 24 * time.Hour
	externalDDNSHistoryDefaultLimit = 50
	externalDDNSHistoryMaxLimit     = 200
)

const (
	externalDDNSTriggerManual     = "manual"
	externalDDNSTriggerAutoHealth = "auto_health"
	externalDDNSTriggerSchedule   = "schedule"
)

// ExternalHeartbeat is one check in the 24-hour heartbeat history. It is
// intentionally small; the UI only needs the result, status and latency.
type ExternalHeartbeat struct {
	CheckedAt time.Time `json:"checked_at"`
	OK        bool      `json:"ok"`
	Status    string    `json:"status"`
	LatencyMS int32     `json:"latency_ms"`
	Error     string    `json:"error,omitempty"`
}

// ExternalDDNSHistoryItem is one row of the "变更历史" dialog.
type ExternalDDNSHistoryItem struct {
	ID            int64     `json:"id"`
	NodeID        int64     `json:"node_id"`
	RecordType    string    `json:"record_type"`
	OldIP         string    `json:"old_ip"`
	NewIP         string    `json:"new_ip"`
	Port          int32     `json:"port"`
	TriggerSource string    `json:"trigger_source"`
	ChangedAt     time.Time `json:"changed_at"`
}

type externalHealthHistory struct {
	uptime     *float64
	heartbeats []ExternalHeartbeat
}

func normalizeExternalDDNSTrigger(value string) string {
	switch strings.TrimSpace(value) {
	case externalDDNSTriggerManual, externalDDNSTriggerAutoHealth:
		return strings.TrimSpace(value)
	default:
		return externalDDNSTriggerSchedule
	}
}

func normalizeExternalHistoryRecordType(value string) string {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case "AAAA":
		return "AAAA"
	default:
		return "A"
	}
}

func (s *ExternalNodes) recordHealthCheck(ctx context.Context, nodeID int64, checkedAt time.Time, ok bool, status string, latencyMS int32, errText string) {
	if nodeID <= 0 {
		return
	}
	if _, err := s.store.DB.ExecContext(ctx, `INSERT INTO v2_external_ddns_check
		(node_id, checked_at, ok, status, latency_ms, error) VALUES (?, ?, ?, ?, ?, ?)`,
		nodeID, checkedAt, ok, status, latencyMS, errText); err != nil {
		slog.WarnContext(ctx, "外部节点健康检查历史保存失败", "node", nodeID, "err", err)
	}
}

func (s *ExternalNodes) recordDDNSIPHistory(ctx context.Context, nodeID int64, recordType, oldIP, newIP string, port int32, trigger string, changedAt time.Time) {
	oldIP, newIP = strings.TrimSpace(oldIP), strings.TrimSpace(newIP)
	if nodeID <= 0 || newIP == "" || oldIP == newIP {
		return
	}
	if changedAt.IsZero() {
		changedAt = s.now().UTC()
	}
	if _, err := s.store.DB.ExecContext(ctx, `INSERT INTO v2_external_ddns_ip_history
		(node_id, record_type, old_ip, new_ip, port, trigger_source, changed_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		nodeID, normalizeExternalHistoryRecordType(recordType), oldIP, newIP, port,
		normalizeExternalDDNSTrigger(trigger), changedAt); err != nil {
		slog.WarnContext(ctx, "外部节点 DDNS IP 变更历史保存失败", "node", nodeID, "err", err)
	}
}

// loadExternalHealthHistory returns the 24-hour uptime and the latest checks
// for the given nodes. Configuration errors are excluded from uptime because
// they describe the panel/probe runtime, not node availability.
func (s *ExternalNodes) loadExternalHealthHistory(ctx context.Context, ids []int64) (map[int64]externalHealthHistory, error) {
	out := make(map[int64]externalHealthHistory, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	since := s.now().UTC().Add(-externalHealthUptimeWindow)
	args := make([]any, 0, len(ids)+1)
	for _, id := range ids {
		args = append(args, id)
	}
	args = append(args, since)
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT node_id, COUNT(*), SUM(CASE WHEN ok = 1 THEN 1 ELSE 0 END)
		FROM v2_external_ddns_check
		WHERE node_id IN (`+placeholders(len(ids))+`) AND checked_at >= ? AND status <> 'config_error'
		GROUP BY node_id`, args...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, total, okCount int64
		if err := rows.Scan(&id, &total, &okCount); err != nil {
			rows.Close()
			return nil, err
		}
		entry := out[id]
		if total > 0 {
			pct := float64(okCount) / float64(total) * 100
			entry.uptime = &pct
		}
		out[id] = entry
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range ids {
		beatRows, err := s.store.DB.QueryContext(ctx, `
			SELECT checked_at, ok, status, latency_ms, error
			FROM v2_external_ddns_check
			WHERE node_id = ? AND checked_at >= ?
			ORDER BY checked_at DESC, id DESC LIMIT ?`, id, since, externalHealthHeartbeatLimit)
		if err != nil {
			return nil, err
		}
		beats := make([]ExternalHeartbeat, 0, 16)
		for beatRows.Next() {
			var beat ExternalHeartbeat
			if err := beatRows.Scan(&beat.CheckedAt, &beat.OK, &beat.Status, &beat.LatencyMS, &beat.Error); err != nil {
				beatRows.Close()
				return nil, err
			}
			beats = append(beats, beat)
		}
		if err := beatRows.Close(); err != nil {
			return nil, err
		}
		if err := beatRows.Err(); err != nil {
			return nil, err
		}
		for i, j := 0, len(beats)-1; i < j; i, j = i+1, j-1 {
			beats[i], beats[j] = beats[j], beats[i]
		}
		entry := out[id]
		entry.heartbeats = beats
		out[id] = entry
	}
	return out, nil
}

// DDNSIPHistory returns a node's IP change history, newest first. limit is
// clamped to the same defaults as the YouyiBoard dialog (50 / max 200).
func (s *ExternalNodes) DDNSIPHistory(ctx context.Context, nodeID int64, limit int) ([]ExternalDDNSHistoryItem, error) {
	if limit <= 0 {
		limit = externalDDNSHistoryDefaultLimit
	}
	if limit > externalDDNSHistoryMaxLimit {
		limit = externalDDNSHistoryMaxLimit
	}
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT id, node_id, record_type, old_ip, new_ip, port, trigger_source, changed_at
		FROM v2_external_ddns_ip_history
		WHERE node_id = ?
		ORDER BY changed_at DESC, id DESC LIMIT ?`, nodeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ExternalDDNSHistoryItem, 0)
	for rows.Next() {
		var item ExternalDDNSHistoryItem
		if err := rows.Scan(&item.ID, &item.NodeID, &item.RecordType, &item.OldIP, &item.NewIP,
			&item.Port, &item.TriggerSource, &item.ChangedAt); err != nil {
			return nil, err
		}
		item.RecordType = normalizeExternalHistoryRecordType(item.RecordType)
		item.TriggerSource = normalizeExternalDDNSTrigger(item.TriggerSource)
		out = append(out, item)
	}
	return out, rows.Err()
}

// CleanupExternalDDNSHistory removes check/heartbeat rows outside the 48-hour
// window and IP history older than 30 days. Registered as an hourly task.
func (s *ExternalNodes) CleanupExternalDDNSHistory(ctx context.Context) error {
	now := s.now().UTC()
	if _, err := s.store.DB.ExecContext(ctx,
		`DELETE FROM v2_external_ddns_check WHERE checked_at < ?`,
		now.Add(-externalDDNSCheckRetention)); err != nil {
		return err
	}
	_, err := s.store.DB.ExecContext(ctx,
		`DELETE FROM v2_external_ddns_ip_history WHERE changed_at < ?`,
		now.Add(-externalDDNSHistoryRetention))
	return err
}
