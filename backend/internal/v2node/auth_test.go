package v2node

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/service"
	"goboard/internal/store"
	storedb "goboard/internal/store/db"
)

type fakeSettings struct{ s *service.Settings }

func (f fakeSettings) Get() *service.Settings { return f.s }

func testSettings() *service.Settings {
	return &service.Settings{Server: service.ServerSettings{
		NodeKey: "secret", PullInterval: 60, PushInterval: 60,
	}}
}

func mockService(t *testing.T) (*Service, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return &Service{
		store:    &store.Store{Queries: storedb.New(db), DB: db},
		settings: fakeSettings{s: testSettings()},
		now:      time.Now,
	}, mock
}

func serverRow() *sqlmock.Rows {
	now := time.Date(2026, 12, 28, 22, 0, 0, 0, time.UTC)
	return sqlmock.NewRows([]string{
		"id", "name", "protocol", "host", "port", "rate_percent", "speed_limit", "sort", "visible", "enabled",
		"config", "client", "created_at", "updated_at", "node_id", "parent_id", "tags", "rate_ranges",
		"upload", "download", "traffic_limit", "stop_on_limit", "traffic_reset_day", "traffic_reset_at", "config_token",
	}).AddRow(
		int64(7), "hk-1", "vless", "v.example.com", int32(443), int32(100), nil, int32(0), true, true,
		[]byte(`{"port":443,"stream_type":"tcp","tls_type":"tls","server_names":["v.example.com"]}`),
		[]byte(`{"sni":"v.example.com"}`), now, now, nil, nil, []byte(`[]`), []byte(`[]`),
		int64(0), int64(0), nil, false, nil, nil, "cfg-token",
	)
}

func nodeSettingsRow() *sqlmock.Rows {
	now := time.Date(2026, 12, 28, 22, 0, 0, 0, time.UTC)
	return sqlmock.NewRows([]string{
		"machine_id", "listen_ip", "trusted_x_forwarded_for", "cert_mode", "cert_file", "key_file",
		"provider", "dns_env", "tls_cert", "tls_key", "reject_unknown_sni", "mtu",
		"server_port_range", "user_hint_is_mandatory", "audit_enable", "ss2022_mode", "sort", "created_at", "updated_at",
		"oxrift_routing", "oxrift_multiplex", "oxrift_tuic",
	}).AddRow(nil, "0.0.0.0", []byte(`[]`), "http", "", "", "", "", nil, nil, false, 0, "", false, false, "standard", 0, now, now, nil, nil, nil)
}

func expectServerAndNode(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(`(?s)-- name: ServerByID :one\s+SELECT id, name, protocol, host, port, rate_percent, speed_limit, sort, visible, enabled, config, client, created_at, updated_at, node_id, parent_id, tags, rate_ranges, upload, download, traffic_limit, stop_on_limit, traffic_reset_day, traffic_reset_at, config_token FROM server WHERE id = \?`).
		WithArgs(int64(7)).WillReturnRows(serverRow())
	mock.ExpectQuery(`SELECT machine_id, listen_ip, trusted_x_forwarded_for, cert_mode, cert_file, key_file,\s+provider, dns_env, tls_cert, tls_key, reject_unknown_sni, mtu,\s+server_port_range, user_hint_is_mandatory, audit_enable, ss2022_mode, sort, created_at, updated_at,\s+oxrift_routing, oxrift_multiplex, oxrift_tuic\s+FROM v2node_node WHERE server_id = \?`).
		WithArgs(int64(7)).WillReturnRows(nodeSettingsRow())
}

func TestAuthenticateNodeNodeToken(t *testing.T) {
	svc, mock := mockService(t)
	expectServerAndNode(mock)
	token := NodeToken("secret", 7)
	auth, err := svc.AuthenticateNode(context.Background(), 7, "v2node", token, "1.2.3.4")
	if err != nil {
		t.Fatal(err)
	}
	if auth.Server.ID != 7 || auth.MachineID != nil {
		t.Fatalf("auth = %+v", auth)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAuthenticateNodeEnforcesTypeAndToken(t *testing.T) {
	svc, mock := mockService(t)
	if _, err := svc.AuthenticateNode(context.Background(), 7, "vmess", NodeToken("secret", 7), "1.2.3.4"); err != ErrUnauthorized {
		t.Fatalf("wrong node type error = %v", err)
	}
	expectServerAndNode(mock)
	if _, err := svc.AuthenticateNode(context.Background(), 7, "v2node", NodeToken("other", 7), "1.2.3.4"); err != ErrUnauthorized {
		t.Fatalf("wrong node token error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAuthenticateNodeMachineToken(t *testing.T) {
	svc, mock := mockService(t)
	expectServerAndNode(mock)
	token := "gvm_machine"
	hash := TokenHash(token)
	now := time.Date(2026, 12, 28, 22, 0, 0, 0, time.UTC)
	mock.ExpectQuery(`SELECT id, name, token_hash, enroll_hash, enroll_expires_at, enrolled_at,\s+hostname, version, ip, last_seen_at, log_level, update_version, update_id, update_error,\s+node_errors, sort, remark, created_at, updated_at FROM node_machine WHERE token_hash = \?`).
		WithArgs(hash).WillReturnRows(sqlmock.NewRows([]string{
		"id", "name", "token_hash", "enroll_hash", "enroll_expires_at", "enrolled_at",
		"hostname", "version", "ip", "last_seen_at", "log_level", "update_version", "update_id", "update_error",
		"node_errors", "sort", "remark", "created_at", "updated_at",
	}).AddRow(int64(3), "machine-1", hash, nil, nil, now, "h", "v1", "1.2.3.4", now, "info", "", int64(0), "", nil, int32(0), "", now, now))
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM v2node_node WHERE server_id = \? AND machine_id = \?`).
		WithArgs(int64(7), int64(3)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	auth, err := svc.AuthenticateNode(context.Background(), 7, "v2node", token, "1.2.3.4")
	if err != nil {
		t.Fatal(err)
	}
	if auth.MachineID == nil || *auth.MachineID != 3 {
		t.Fatalf("auth machine = %v", auth.MachineID)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestMachineTokenMustOwnNode(t *testing.T) {
	svc, mock := mockService(t)
	expectServerAndNode(mock)
	hash := TokenHash("gvm_machine")
	now := time.Date(2026, 12, 28, 22, 0, 0, 0, time.UTC)
	mock.ExpectQuery(`SELECT id, name, token_hash, enroll_hash, enroll_expires_at, enrolled_at,\s+hostname, version, ip, last_seen_at, log_level, update_version, update_id, update_error,\s+node_errors, sort, remark, created_at, updated_at FROM node_machine WHERE token_hash = \?`).
		WithArgs(hash).WillReturnRows(sqlmock.NewRows([]string{
		"id", "name", "token_hash", "enroll_hash", "enroll_expires_at", "enrolled_at",
		"hostname", "version", "ip", "last_seen_at", "log_level", "update_version", "update_id", "update_error",
		"node_errors", "sort", "remark", "created_at", "updated_at",
	}).AddRow(int64(9), "other", hash, nil, nil, now, "h", "v1", "1.2.3.4", now, "info", "", int64(0), "", nil, int32(0), "", now, now))
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM v2node_node WHERE server_id = \? AND machine_id = \?`).
		WithArgs(int64(7), int64(9)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	if _, err := svc.AuthenticateNode(context.Background(), 7, "v2node", "gvm_machine", "1.2.3.4"); err != ErrUnauthorized {
		t.Fatalf("foreign machine error = %v", err)
	}
}

func TestAuthenticateNodeLegacySharedToken(t *testing.T) {
	svc, mock := mockService(t)
	expectServerAndNode(mock)
	if _, err := svc.AuthenticateNode(context.Background(), 7, "v2node", "secret", "1.2.3.4"); err != ErrUnauthorized {
		t.Fatalf("legacy shared token accepted by default: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	svc.settings = fakeSettings{s: &service.Settings{Server: service.ServerSettings{
		NodeKey: "secret", AllowLegacySharedToken: true, PullInterval: 60, PushInterval: 60,
	}}}
	expectServerAndNode(mock)
	if _, err := svc.AuthenticateNode(context.Background(), 7, "v2node", "secret", "1.2.3.4"); err != nil {
		t.Fatalf("legacy shared token rejected while enabled: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
