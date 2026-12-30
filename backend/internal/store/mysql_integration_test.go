package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
)

// TestMySQLPhase2MigrationsAndCRUD is enabled in CI with GOBOARD_TEST_DSN pointing
// at a disposable MySQL 8.0.19+ database. It runs every migration (including
// 00059-00074), then exercises the phase 2A/2B/2C, external-node, and phase 3 tables.
func TestMySQLPhase2MigrationsAndCRUD(t *testing.T) {
	dsn := os.Getenv("GOBOARD_TEST_DSN")
	if dsn == "" {
		t.Skip("GOBOARD_TEST_DSN is not set")
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ParseTime = true
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	s, err := Open(ctx, cfg, 5)
	if err != nil {
		t.Fatal(err)
	}
	defer s.DB.Close()

	var version int64
	if err := s.DB.QueryRowContext(ctx, `SELECT MAX(version_id) FROM goose_db_version`).Scan(&version); err != nil {
		t.Fatalf("read goose version: %v", err)
	}
	if version < 75 {
		t.Fatalf("migration version = %d, want >= 75", version)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	staffEmail := "staff-" + suffix + "@example.test"
	clientEmail := "client-" + suffix + "@example.test"
	adminEmail := "admin-" + suffix + "@example.test"
	peerEmail := "peer-" + suffix + "@example.test"
	insertUser := func(email string, isAdmin, isStaff bool, inviter any, pubid int64) int64 {
		res, err := s.DB.ExecContext(ctx, `INSERT INTO user
			(email, password_hash, uuid, subscribe_token, is_admin, is_staff, pubid, version, token_version, banned)
			VALUES (?, 'x', UUID(), REPLACE(UUID(), '-', ''), ?, ?, ?, 1, 0, FALSE)`,
			email, isAdmin, isStaff, pubid)
		if err != nil {
			t.Fatalf("insert user %s: %v", email, err)
		}
		id, _ := res.LastInsertId()
		if inviter != nil {
			if _, err := s.DB.ExecContext(ctx, `UPDATE user SET inviter_id = ? WHERE id = ?`, inviter, id); err != nil {
				t.Fatalf("set inviter: %v", err)
			}
		}
		return id
	}
	staffID := insertUser(staffEmail, false, true, nil, 1000001)
	clientID := insertUser(clientEmail, false, false, staffID, 1000002)
	insertUser(adminEmail, true, false, staffID, 1000003)
	insertUser(peerEmail, false, true, staffID, 1000004)

	clients, total, err := s.ListStaffClients(ctx, staffID, clientEmail, 20, 0)
	if err != nil {
		t.Fatalf("list staff clients: %v", err)
	}
	if total != 1 || len(clients) != 1 || clients[0].ID != 1000002 || clients[0].Email != clientEmail {
		t.Fatalf("staff clients = %+v total=%d", clients, total)
	}
	var isStaff bool
	if err := s.DB.QueryRowContext(ctx, `SELECT is_staff FROM user WHERE id = ?`, staffID).Scan(&isStaff); err != nil || !isStaff {
		t.Fatalf("is_staff = %v, %v", isStaff, err)
	}

	// Device + session mapping CRUD.
	dev, err := s.DB.ExecContext(ctx, `INSERT INTO v2_user_devices
		(user_id, device_id, name, platform, ua, ip, source, status)
		VALUES (?, ?, 'MacBook', 'macos', 'Clash/1.0', '127.0.0.1', 'login', 1)`,
		clientID, "device-"+suffix)
	if err != nil {
		t.Fatalf("insert device: %v", err)
	}
	deviceID, _ := dev.LastInsertId()
	session, err := s.DB.ExecContext(ctx, `INSERT INTO session
		(user_id, audience, user_agent, ip, created_at, last_seen_at, expires_at)
		VALUES (?, 'user', 'Clash/1.0', '127.0.0.1', NOW(), NOW(), DATE_ADD(NOW(), INTERVAL 1 DAY))`, clientID)
	if err != nil {
		t.Fatalf("insert session: %v", err)
	}
	sessionID, _ := session.LastInsertId()
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO v2_user_device_sessions (session_id, device_row_id, user_id) VALUES (?, ?, ?)`,
		sessionID, deviceID, clientID); err != nil {
		t.Fatalf("insert device session: %v", err)
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE v2_user_devices SET session_id = ? WHERE id = ?`, sessionID, deviceID); err != nil {
		t.Fatalf("link device session: %v", err)
	}
	var deviceStatus int
	if err := s.DB.QueryRowContext(ctx, `SELECT status FROM v2_user_devices WHERE id = ?`, deviceID).Scan(&deviceStatus); err != nil || deviceStatus != 1 {
		t.Fatalf("device status = %d, %v", deviceStatus, err)
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM v2_user_device_sessions WHERE session_id = ?`, sessionID); err != nil {
		t.Fatalf("delete device session: %v", err)
	}

	// Blacklist and activity CRUD.
	blacklist, err := s.DB.ExecContext(ctx, `INSERT INTO v2_ip_blacklist (ip, source, reason) VALUES (?, 'manual', 'test')`,
		"203.0.113."+suffix[len(suffix)-2:])
	if err != nil {
		t.Fatalf("insert blacklist: %v", err)
	}
	blacklistID, _ := blacklist.LastInsertId()
	if _, err := s.DB.ExecContext(ctx, `UPDATE v2_ip_blacklist SET reason = 'updated' WHERE id = ?`, blacklistID); err != nil {
		t.Fatalf("update blacklist: %v", err)
	}
	var blacklistReason string
	if err := s.DB.QueryRowContext(ctx, `SELECT reason FROM v2_ip_blacklist WHERE id = ?`, blacklistID).Scan(&blacklistReason); err != nil || blacklistReason != "updated" {
		t.Fatalf("blacklist reason = %q, %v", blacklistReason, err)
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM v2_ip_blacklist WHERE id = ?`, blacklistID); err != nil {
		t.Fatalf("delete blacklist: %v", err)
	}
	activity, err := s.DB.ExecContext(ctx, `INSERT INTO v2_risk_activity
		(user_id, event_type, ip_address, ip_region, raw_ua, ua_hash, hour_start, times, first_at, last_at)
		VALUES (?, 'login', '203.0.113.9', 'Test', 'Clash/1.0', SHA2('Clash/1.0', 256), NOW(), 1, NOW(), NOW())`,
		clientID)
	if err != nil {
		t.Fatalf("insert risk activity: %v", err)
	}
	activityID, _ := activity.LastInsertId()
	if _, err := s.DB.ExecContext(ctx, `UPDATE v2_risk_activity SET times = times + 1, last_at = NOW() WHERE id = ?`, activityID); err != nil {
		t.Fatalf("update risk activity: %v", err)
	}
	var times int64
	if err := s.DB.QueryRowContext(ctx, `SELECT times FROM v2_risk_activity WHERE id = ?`, activityID).Scan(&times); err != nil || times != 2 {
		t.Fatalf("activity times = %d, %v", times, err)
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM v2_risk_activity WHERE id = ?`, activityID); err != nil {
		t.Fatalf("delete risk activity: %v", err)
	}

	// v2node machine/node settings CRUD.
	server, err := s.DB.ExecContext(ctx, `INSERT INTO server (name, protocol, host, port, config, client)
		VALUES (?, 'vmess', '127.0.0.1', 443, JSON_OBJECT(), JSON_OBJECT())`,
		"it-server-"+suffix)
	if err != nil {
		t.Fatalf("insert server: %v", err)
	}
	serverID, _ := server.LastInsertId()
	machine, err := s.DB.ExecContext(ctx, `INSERT INTO node_machine (name) VALUES (?)`, "it-machine-"+suffix)
	if err != nil {
		t.Fatalf("insert machine: %v", err)
	}
	machineID, _ := machine.LastInsertId()
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO v2node_node (server_id, machine_id, listen_ip) VALUES (?, ?, '0.0.0.0')`,
		serverID, machineID); err != nil {
		t.Fatalf("insert v2node node: %v", err)
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE node_machine SET enrolled_at = NOW(), hostname = 'it' WHERE id = ?`, machineID); err != nil {
		t.Fatalf("update machine: %v", err)
	}
	var machineHost string
	if err := s.DB.QueryRowContext(ctx, `SELECT hostname FROM node_machine WHERE id = ?`, machineID).Scan(&machineHost); err != nil || machineHost != "it" {
		t.Fatalf("machine hostname = %q, %v", machineHost, err)
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE v2node_node SET listen_ip = '127.0.0.1', sort = 9 WHERE server_id = ?`, serverID); err != nil {
		t.Fatalf("update v2node node: %v", err)
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM v2node_node WHERE server_id = ?`, serverID); err != nil {
		t.Fatalf("delete v2node node: %v", err)
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM node_machine WHERE id = ?`, machineID); err != nil {
		t.Fatalf("delete machine: %v", err)
	}

	// External-node groups and the reserved-word-safe visibility column.
	groupRes, err := s.DB.ExecContext(ctx, `INSERT INTO v2_external_node_group (name, sort) VALUES (?, 0)`,
		"it-external-group-"+suffix)
	if err != nil {
		t.Fatalf("insert external group: %v", err)
	}
	groupID, _ := groupRes.LastInsertId()
	externalRes, err := s.DB.ExecContext(ctx, `INSERT INTO v2_server_external
		(name, group_ids, plan_ids, config, node_group_id) VALUES (?, '[]', '[]', '{}', ?)`,
		"it-external-"+suffix, groupID)
	if err != nil {
		t.Fatalf("insert external node: %v", err)
	}
	externalID, _ := externalRes.LastInsertId()
	var externalVisible bool
	var externalGroup sql.NullInt64
	if err := s.DB.QueryRowContext(ctx, `SELECT visible, node_group_id FROM v2_server_external WHERE id = ?`, externalID).
		Scan(&externalVisible, &externalGroup); err != nil || !externalVisible || !externalGroup.Valid || externalGroup.Int64 != groupID {
		t.Fatalf("external node = visible %v group %v err %v", externalVisible, externalGroup, err)
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE v2_server_external SET visible = FALSE WHERE id = ?`, externalID); err != nil {
		t.Fatalf("update external visibility: %v", err)
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT visible FROM v2_server_external WHERE id = ?`, externalID).Scan(&externalVisible); err != nil || externalVisible {
		t.Fatalf("external node after hide = %v, %v", externalVisible, err)
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM v2_external_node_group WHERE id = ?`, groupID); err != nil {
		t.Fatalf("delete external group: %v", err)
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT node_group_id FROM v2_server_external WHERE id = ?`, externalID).Scan(&externalGroup); err != nil || externalGroup.Valid {
		t.Fatalf("external node group after group delete = %v, %v", externalGroup, err)
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM v2_server_external WHERE id = ?`, externalID); err != nil {
		t.Fatalf("delete external node: %v", err)
	}

	// 00065 added these order columns.
	if _, err := s.DB.ExecContext(ctx, `SELECT source, raw_ua, refund_amount FROM orders LIMIT 0`); err != nil {
		t.Fatalf("order columns: %v", err)
	}

	// Phase 3: period history, sub-sites, and the v2node SS2022 compatibility flag.
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO new_period_log
		(user_id, type, order_id, plan_id, new_plan_id, old_expired_at, new_expired_at, u, d, transfer_enable)
		VALUES (?, 2, NULL, NULL, NULL, 100, 200, 10, 20, 1000)`, clientID); err != nil {
		t.Fatalf("insert period log: %v", err)
	}
	var periodUser int64
	if err := s.DB.QueryRowContext(ctx, `SELECT user_id FROM new_period_log WHERE user_id = ? ORDER BY id DESC LIMIT 1`, clientID).Scan(&periodUser); err != nil || periodUser != clientID {
		t.Fatalf("period log user = %d, %v", periodUser, err)
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM new_period_log WHERE user_id = ?`, clientID); err != nil {
		t.Fatalf("delete period log: %v", err)
	}

	pathSuffix := suffix[len(suffix)-6:]
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO staff_site
		(staff_id, domain, staff_path, enabled, commission_percent, permissions)
		VALUES (?, ?, ?, TRUE, 10, JSON_OBJECT())`,
		staffID, "sub-"+suffix+".example.test", "s"+pathSuffix); err != nil {
		t.Fatalf("insert staff site: %v", err)
	}
	var staffSiteEmail string
	if err := s.DB.QueryRowContext(ctx, `SELECT u.email FROM staff_site ss JOIN user u ON u.id = ss.staff_id WHERE ss.staff_path = ?`, "s"+pathSuffix).Scan(&staffSiteEmail); err != nil || staffSiteEmail != staffEmail {
		t.Fatalf("staff site email = %q, %v", staffSiteEmail, err)
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM staff_site WHERE staff_id = ?`, staffID); err != nil {
		t.Fatalf("delete staff site: %v", err)
	}

	if _, err := s.DB.ExecContext(ctx, `INSERT INTO v2node_node (server_id, listen_ip, ss2022_mode)
		VALUES (?, '0.0.0.0', 'v2node')`, serverID); err != nil {
		t.Fatalf("insert v2node SS2022 mode: %v", err)
	}
	var ss2022Mode string
	if err := s.DB.QueryRowContext(ctx, `SELECT ss2022_mode FROM v2node_node WHERE server_id = ?`, serverID).Scan(&ss2022Mode); err != nil || ss2022Mode != "v2node" {
		t.Fatalf("ss2022 mode = %q, %v", ss2022Mode, err)
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM v2node_node WHERE server_id = ?`, serverID); err != nil {
		t.Fatalf("delete v2node node after SS2022 mode: %v", err)
	}
}
