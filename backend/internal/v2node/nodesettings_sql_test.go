package v2node

import (
	"bytes"
	"database/sql/driver"
	"encoding/json"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/node"
)

const serverByIDQuery = `(?s)-- name: ServerByID :one\s+SELECT id, name, protocol, host, port, rate_percent, speed_limit, sort, visible, enabled, config, client, created_at, updated_at, node_id, parent_id, tags, rate_ranges, upload, download, traffic_limit, stop_on_limit, traffic_reset_day, traffic_reset_at, config_token FROM server WHERE id = \?`

const nodeSettingsQuery = `SELECT machine_id, listen_ip, trusted_x_forwarded_for, cert_mode, cert_file, key_file,\s+provider, dns_env, tls_cert, tls_key, reject_unknown_sni, mtu,\s+server_port_range, user_hint_is_mandatory, audit_enable, ss2022_mode, sort, created_at, updated_at,\s+oxrift_routing, oxrift_multiplex, oxrift_tuic\s+FROM v2node_node WHERE server_id = \?`

// jsonArg compares a driver value with a JSON document semantically. The SQL
// stores compact JSON, but the assertion should not depend on whitespace or key
// order.
type jsonArg struct{ want string }

func (a jsonArg) Match(value driver.Value) bool {
	var raw []byte
	switch value := value.(type) {
	case []byte:
		raw = value
	case string:
		raw = []byte(value)
	default:
		return false
	}
	var got, want bytes.Buffer
	if err := json.Compact(&got, raw); err != nil {
		return false
	}
	if err := json.Compact(&want, []byte(a.want)); err != nil {
		return false
	}
	return bytes.Equal(got.Bytes(), want.Bytes())
}

func nodeSettingsRowWithOxrift(routing, multiplex, tuic any) *sqlmock.Rows {
	now := time.Date(2026, 12, 28, 22, 0, 0, 0, time.UTC)
	return sqlmock.NewRows([]string{
		"machine_id", "listen_ip", "trusted_x_forwarded_for", "cert_mode", "cert_file", "key_file",
		"provider", "dns_env", "tls_cert", "tls_key", "reject_unknown_sni", "mtu",
		"server_port_range", "user_hint_is_mandatory", "audit_enable", "ss2022_mode", "sort", "created_at", "updated_at",
		"oxrift_routing", "oxrift_multiplex", "oxrift_tuic",
	}).AddRow(nil, "0.0.0.0", []byte(`[]`), "http", "", "", "", "", nil, nil, false, 0, "", false, false, "standard", 0, now, now, routing, multiplex, tuic)
}

func TestSaveNodeSettingsPersistsOxriftFields(t *testing.T) {
	svc, mock := mockService(t)
	in := NodeSettingsInput{
		ListenIP: "0.0.0.0", CertMode: "http",
		OxriftRouting:   json.RawMessage(`{"schema_version":1,"outbounds":{"direct":{"protocol":"direct"}},"routing":{"default_outbound":"direct"}}`),
		OxriftMultiplex: json.RawMessage(`{"enabled":true,"protocols":["h2mux"],"max_streams_per_connection":16}`),
	}
	server := testServer(node.VLess, node.Config{Port: 443, StreamType: node.StreamTCP, TLSType: node.TLS})
	expected, err := normalizeNodeSettings(server, in)
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery(serverByIDQuery).WithArgs(int64(7)).WillReturnRows(serverRow())
	mock.ExpectExec(`INSERT INTO v2node_node`).WithArgs(
		int64(7), expected.ListenIP, "[]", expected.CertMode, expected.CertFile, expected.KeyFile,
		expected.Provider, expected.DNSEnv, expected.TLSCert, expected.TLSKey, expected.RejectUnknownSNI,
		expected.MTU, expected.ServerPortRange, expected.UserHintIsMandatory, expected.AuditEnable, expected.SS2022Mode,
		jsonArg{string(expected.OxriftRouting)}, jsonArg{string(expected.OxriftMultiplex)}, nil,
	).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(serverByIDQuery).WithArgs(int64(7)).WillReturnRows(serverRow())
	mock.ExpectQuery(nodeSettingsQuery).WithArgs(int64(7)).WillReturnRows(
		nodeSettingsRowWithOxrift([]byte(expected.OxriftRouting), []byte(expected.OxriftMultiplex), nil))
	view, err := svc.SaveNodeSettings(t.Context(), 7, in)
	if err != nil {
		t.Fatal(err)
	}
	if !(jsonArg{string(expected.OxriftRouting)}).Match([]byte(view.OxriftRouting)) ||
		!(jsonArg{string(expected.OxriftMultiplex)}).Match([]byte(view.OxriftMultiplex)) || view.OxriftTuic != nil {
		t.Fatalf("saved oxrift fields = %s / %s / %s", view.OxriftRouting, view.OxriftMultiplex, view.OxriftTuic)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestGetNodeSettingsOmitsUnsetOxriftFields(t *testing.T) {
	svc, mock := mockService(t)
	mock.ExpectQuery(serverByIDQuery).WithArgs(int64(7)).WillReturnRows(serverRow())
	mock.ExpectQuery(nodeSettingsQuery).WithArgs(int64(7)).WillReturnRows(nodeSettingsRowWithOxrift(nil, nil, nil))
	view, err := svc.GetNodeSettings(t.Context(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if view.OxriftRouting != nil || view.OxriftMultiplex != nil || view.OxriftTuic != nil {
		t.Fatalf("unset oxrift fields = %s / %s / %s", view.OxriftRouting, view.OxriftMultiplex, view.OxriftTuic)
	}
	body, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"oxrift_routing", "oxrift_multiplex", "oxrift_tuic"} {
		if regexp.MustCompile(`"` + field + `"`).Match(body) {
			t.Fatalf("unset %s was serialized: %s", field, body)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
