package v2node

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"goboard/internal/httpx"
	"goboard/internal/store"
)

const machineColumns = `id, name, token_hash, enroll_hash, enroll_expires_at, enrolled_at,
	hostname, version, ip, last_seen_at, log_level, update_version, update_id, update_error,
	node_errors, sort, remark, created_at, updated_at`

type scanner interface{ Scan(dest ...any) error }

func scanMachine(row scanner) (*Machine, error) {
	m := &Machine{}
	var tokenHash, enrollHash, errorsJSON sql.NullString
	var enrollExp, enrolledAt, lastSeen sql.NullTime
	if err := row.Scan(&m.ID, &m.Name, &tokenHash, &enrollHash, &enrollExp, &enrolledAt,
		&m.Hostname, &m.Version, &m.IP, &lastSeen, &m.LogLevel, &m.UpdateVersion, &m.UpdateID, &m.UpdateError,
		&errorsJSON, &m.Sort, &m.Remark, &m.CreatedAt, &m.UpdatedAt); err != nil {
		return nil, err
	}
	if tokenHash.Valid {
		m.Enrolled = true
		text := tokenHash.String
		m.TokenHash = &text
	}
	if enrollHash.Valid {
		text := enrollHash.String
		m.EnrollHash = &text
	}
	if enrollExp.Valid {
		t := enrollExp.Time
		m.EnrollExpiresAt = &t
	}
	if enrolledAt.Valid {
		t := enrolledAt.Time
		m.EnrolledAt = &t
	}
	if lastSeen.Valid {
		t := lastSeen.Time
		m.LastSeenAt = &t
	}
	m.NodeErrors = []NodeError{}
	if errorsJSON.Valid && strings.TrimSpace(errorsJSON.String) != "" {
		_ = json.Unmarshal([]byte(errorsJSON.String), &m.NodeErrors)
	}
	if m.NodeErrors == nil {
		m.NodeErrors = []NodeError{}
	}
	return m, nil
}

// MachineList returns machines with their node ids and computed online state.
func (s *Service) MachineList(ctx context.Context) ([]Machine, error) {
	rows, err := s.store.DB.QueryContext(ctx, `SELECT `+machineColumns+` FROM node_machine ORDER BY sort, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Machine{}
	for rows.Next() {
		m, err := scanMachine(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	machineIDs := make([]int64, len(out))
	for i := range out {
		machineIDs[i] = out[i].ID
	}
	nodeIDs, err := s.machineNodeIDsBatch(ctx, machineIDs)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if ids, ok := nodeIDs[out[i].ID]; ok {
			out[i].ServerIDs = ids
		} else {
			out[i].ServerIDs = []int64{}
		}
		out[i].Online = out[i].LastSeenAt != nil && s.timeNow().Sub(*out[i].LastSeenAt) <= s.machineWindow()
	}
	return out, nil
}

func (s *Service) machineNodeIDsBatch(ctx context.Context, machineIDs []int64) (map[int64][]int64, error) {
	out := make(map[int64][]int64, len(machineIDs))
	if len(machineIDs) == 0 {
		return out, nil
	}
	args := make([]any, len(machineIDs))
	for i, id := range machineIDs {
		args[i] = id
	}
	rows, err := s.store.DB.QueryContext(ctx,
		`SELECT machine_id, server_id FROM v2node_node WHERE machine_id IN (`+placeholders(len(machineIDs))+`) ORDER BY machine_id, sort, server_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var machineID, serverID int64
		if err := rows.Scan(&machineID, &serverID); err != nil {
			return nil, err
		}
		out[machineID] = append(out[machineID], serverID)
	}
	return out, rows.Err()
}

func (s *Service) machineNodeIDs(ctx context.Context, machineID int64) ([]int64, error) {
	rows, err := s.store.DB.QueryContext(ctx, `SELECT server_id FROM v2node_node WHERE machine_id = ? ORDER BY sort, server_id`, machineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func normalizeMachineInput(in MachineInput) (MachineInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len([]rune(in.Name)) > 64 {
		return in, invalid("节点机名称不能为空且不能超过 64 个字符")
	}
	in.LogLevel = strings.TrimSpace(in.LogLevel)
	if in.LogLevel == "" {
		in.LogLevel = "info"
	}
	if in.LogLevel == "warn" {
		// v2node 同时接受 warn 和 warning；面板统一存 warning。
		in.LogLevel = "warning"
	}
	switch in.LogLevel {
	case "debug", "info", "warning", "error", "none":
	default:
		return in, invalid("日志级别只能是 debug、info、warning、error、none")
	}
	in.Remark = strings.TrimSpace(in.Remark)
	if len([]rune(in.Remark)) > 255 {
		return in, invalid("备注不能超过 255 个字符")
	}
	out := make([]int64, 0, len(in.ServerIDs))
	for _, id := range in.ServerIDs {
		if id <= 0 {
			continue
		}
		seen := false
		for _, x := range out {
			if x == id {
				seen = true
				break
			}
		}
		if !seen {
			out = append(out, id)
		}
	}
	if len(out) > 200 {
		return in, invalid("节点机最多关联 200 个节点")
	}
	in.ServerIDs = out
	return in, nil
}

// checkMachinelessNodes verifies that all nodes are v2node nodes and that none
// is already owned by a different machine.
func (s *Service) lockNodes(ctx context.Context, tx *sql.Tx, machineID int64, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	args := make([]any, len(ids))
	for i := range ids {
		args[i] = ids[i]
	}
	rows, err := tx.QueryContext(ctx, `SELECT server_id, machine_id FROM v2node_node WHERE server_id IN (`+placeholders(len(ids))+`) FOR UPDATE`, args...)
	if err != nil {
		return err
	}
	found := map[int64]bool{}
	for rows.Next() {
		var id int64
		var owner sql.NullInt64
		if err := rows.Scan(&id, &owner); err != nil {
			rows.Close()
			return err
		}
		if owner.Valid && owner.Int64 != machineID {
			rows.Close()
			return httpx.Conflict(fmt.Sprintf("节点 %d 已属于其他节点机", id))
		}
		found[id] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if len(found) != len(ids) {
		return invalid("所选节点不存在或不是 v2node 节点")
	}
	return nil
}

// CreateMachine inserts a machine and binds its nodes. The returned code is
// the only time the enrollment code is visible.
func (s *Service) CreateMachine(ctx context.Context, in MachineInput) (*CreatedMachine, error) {
	in, err := normalizeMachineInput(in)
	if err != nil {
		return nil, err
	}
	code := NewSecret(16)
	expires := s.timeNow().Add(enrollTTL)
	hash := TokenHash(code)
	var machineID int64
	err = s.store.TxReadCommitted(ctx, func(tx *sql.Tx, _ *queryer) error {
		var sort int32
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(sort), 0) + 1 FROM node_machine`).Scan(&sort); err != nil {
			return err
		}
		if err := s.lockNodes(ctx, tx, 0, in.ServerIDs); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO node_machine (name, enroll_hash, enroll_expires_at, log_level, remark, sort) VALUES (?, ?, ?, ?, ?, ?)`,
			in.Name, hash, expires, in.LogLevel, in.Remark, sort)
		if err != nil {
			if store.IsDuplicate(err) {
				return httpx.Conflict("节点机名称已存在")
			}
			return err
		}
		machineID, err = res.LastInsertId()
		if err != nil {
			return err
		}
		if err := s.setMachineNodes(ctx, tx, machineID, in.ServerIDs); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	m, err := s.machineByID(ctx, machineID)
	if err != nil {
		return nil, err
	}
	return &CreatedMachine{Machine: m, Code: code, ExpiresAt: expires.Unix()}, nil
}

func (s *Service) setMachineNodes(ctx context.Context, tx *sql.Tx, machineID int64, ids []int64) error {
	if _, err := tx.ExecContext(ctx, `UPDATE v2node_node SET machine_id = NULL WHERE machine_id = ?`, machineID); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	args := []any{machineID}
	for _, id := range ids {
		args = append(args, id)
	}
	res, err := tx.ExecContext(ctx, `UPDATE v2node_node SET machine_id = ? WHERE server_id IN (`+placeholders(len(ids))+`) AND (machine_id IS NULL OR machine_id = ?)`, append(args, machineID)...)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if int(n) != len(ids) {
		return httpx.Conflict("节点已属于其他节点机")
	}
	return nil
}

func (s *Service) machineByID(ctx context.Context, id int64) (*Machine, error) {
	row := s.store.DB.QueryRowContext(ctx, `SELECT `+machineColumns+` FROM node_machine WHERE id = ?`, id)
	m, err := scanMachine(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, httpx.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	ids, err := s.machineNodeIDs(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	m.ServerIDs = ids
	m.Online = m.LastSeenAt != nil && s.timeNow().Sub(*m.LastSeenAt) <= s.machineWindow()
	return m, nil
}

// UpdateMachine changes a machine's metadata and node set.
func (s *Service) UpdateMachine(ctx context.Context, id int64, in MachineInput) (*Machine, error) {
	in, err := normalizeMachineInput(in)
	if err != nil {
		return nil, err
	}
	err = s.store.TxReadCommitted(ctx, func(tx *sql.Tx, _ *queryer) error {
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM node_machine WHERE id = ? FOR UPDATE`, id).Scan(&exists); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return httpx.ErrNotFound
			}
			return err
		}
		if err := s.lockNodes(ctx, tx, id, in.ServerIDs); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE node_machine SET name = ?, log_level = ?, remark = ? WHERE id = ?`,
			in.Name, in.LogLevel, in.Remark, id); err != nil {
			if store.IsDuplicate(err) {
				return httpx.Conflict("节点机名称已存在")
			}
			return err
		}
		return s.setMachineNodes(ctx, tx, id, in.ServerIDs)
	})
	if err != nil {
		return nil, err
	}
	return s.machineByID(ctx, id)
}

// ReenrollMachine invalidates the old machine token and creates a new code.
func (s *Service) ReenrollMachine(ctx context.Context, id int64) (*CreatedMachine, error) {
	code := NewSecret(16)
	expires := s.timeNow().Add(enrollTTL)
	err := s.store.TxReadCommitted(ctx, func(tx *sql.Tx, _ *queryer) error {
		res, err := tx.ExecContext(ctx, `UPDATE node_machine SET token_hash = NULL, enroll_hash = ?, enroll_expires_at = ?, enrolled_at = NULL, node_errors = NULL WHERE id = ?`,
			TokenHash(code), expires, id)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return httpx.ErrNotFound
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	m, err := s.machineByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return &CreatedMachine{Machine: m, Code: code, ExpiresAt: expires.Unix()}, nil
}

func (s *Service) RevokeMachine(ctx context.Context, id int64) error {
	res, err := s.store.DB.ExecContext(ctx, `UPDATE node_machine SET token_hash = NULL, enroll_hash = NULL, enroll_expires_at = NULL, node_errors = NULL WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return httpx.ErrNotFound
	}
	return nil
}

func (s *Service) DeleteMachine(ctx context.Context, id int64) error {
	res, err := s.store.DB.ExecContext(ctx, `DELETE FROM node_machine WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return httpx.ErrNotFound
	}
	return nil
}

// Enroll exchanges a one-time code for a machine credential.
func (s *Service) Enroll(ctx context.Context, code, hostname, version, ip string) (*EnrollResult, error) {
	code = strings.TrimSpace(code)
	if code == "" || len(code) > 128 {
		return nil, ErrUnauthorized
	}
	now := s.timeNow()
	token := TokenPrefix + NewSecret(32)
	var machineID int64
	err := s.store.TxReadCommitted(ctx, func(tx *sql.Tx, _ *queryer) error {
		err := tx.QueryRowContext(ctx, `SELECT id FROM node_machine WHERE enroll_hash = ? AND enroll_expires_at >= ? FOR UPDATE`, TokenHash(code), now).Scan(&machineID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrUnauthorized
		}
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE node_machine SET token_hash = ?, enroll_hash = NULL, enroll_expires_at = NULL,
			enrolled_at = ?, hostname = ?, version = ?, ip = ?, last_seen_at = ? WHERE id = ? AND enroll_hash = ?`,
			TokenHash(token), now, clip(hostname, 255), clip(version, 64), clip(ip, 64), now, machineID, TokenHash(code))
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return ErrUnauthorized
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &EnrollResult{MachineID: machineID, Token: token}, nil
}

// MachineConfig returns the machine configuration and touches its heartbeat.
func (s *Service) MachineConfig(ctx context.Context, m *Machine, ip, version, hostname string) (*MachineConfig, error) {
	if m == nil || m.ID <= 0 {
		return nil, ErrUnauthorized
	}
	now := s.timeNow()
	// The machine row has been authenticated already. Keep metadata fresh;
	// the actual node list is read after the touch.
	update := false
	if m.LastSeenAt == nil || now.Sub(*m.LastSeenAt) >= touchEvery || (ip != "" && m.IP != ip) ||
		(version != "" && m.Version != version) || (hostname != "" && m.Hostname != hostname) {
		update = true
	}
	if update {
		if _, err := s.store.DB.ExecContext(ctx, `UPDATE node_machine SET ip = ?, version = ?, hostname = ?, last_seen_at = ? WHERE id = ?`,
			clip(ip, 64), clip(version, 64), clip(hostname, 255), now, m.ID); err != nil {
			return nil, err
		}
	}
	rows, err := s.store.DB.QueryContext(ctx, `SELECT s.id, s.name, v.audit_enable FROM v2node_node v JOIN server s ON s.id = v.server_id
		WHERE v.machine_id = ? AND s.enabled ORDER BY s.id`, m.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	nodes := []MachineNode{}
	for rows.Next() {
		var n MachineNode
		if err := rows.Scan(&n.NodeID, &n.Name, &n.AuditEnable); err != nil {
			return nil, err
		}
		nodes = append(nodes, n)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := &MachineConfig{
		LogLevel:     m.LogLevel,
		PullInterval: s.settings.Get().Server.PullInterval,
		Nodes:        nodes,
	}
	if out.LogLevel == "" {
		out.LogLevel = "info"
	}
	if m.UpdateVersion != "" {
		out.Update = &MachineUpdate{Version: m.UpdateVersion, ID: m.UpdateID}
	}
	return out, nil
}

// ReportNodeErrors stores the latest skipped-node report for a machine.
func (s *Service) ReportNodeErrors(ctx context.Context, m *Machine, list []NodeError) error {
	if m == nil || m.ID <= 0 {
		return ErrUnauthorized
	}
	if len(list) > 50 {
		list = list[:50]
	}
	owned, err := s.machineNodeIDs(ctx, m.ID)
	if err != nil {
		return err
	}
	allow := make(map[int64]bool, len(owned))
	for _, id := range owned {
		allow[id] = true
	}
	clean := make([]NodeError, 0, len(list))
	for _, e := range list {
		if e.NodeID <= 0 || !allow[e.NodeID] {
			continue
		}
		clean = append(clean, NodeError{NodeID: e.NodeID, Error: clip(strings.TrimSpace(e.Error), 200)})
	}
	body, err := json.Marshal(clean)
	if err != nil {
		return err
	}
	_, err = s.store.DB.ExecContext(ctx, `UPDATE node_machine SET node_errors = ? WHERE id = ?`, string(body), m.ID)
	return err
}

func clip(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 || len([]rune(s)) <= max {
		return s
	}
	return string([]rune(s)[:max])
}

// sortMachines is reserved for the admin drag-sort API in phase 2C. It is
// kept here so the schema and service do not need another migration later.
func (s *Service) SortMachines(ctx context.Context, ids []int64) error {
	return s.store.Tx(ctx, func(tx *sql.Tx, _ *queryer) error {
		return batchUpdateSort(ctx, tx, "node_machine", "id", ids)
	})
}
