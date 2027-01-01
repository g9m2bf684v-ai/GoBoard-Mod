package admin

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"

	"goboard/internal/httpx"
	"goboard/internal/service"
	"goboard/internal/store"
	storedb "goboard/internal/store/db"
	"goboard/internal/v2node"
)

type adminJSONArg struct{ want string }

func (a adminJSONArg) Match(value driver.Value) bool {
	var raw []byte
	switch value := value.(type) {
	case []byte:
		raw = value
	case string:
		raw = []byte(value)
	default:
		return false
	}
	var got, want any
	if err := json.Unmarshal(raw, &got); err != nil {
		return false
	}
	if err := json.Unmarshal([]byte(a.want), &want); err != nil {
		return false
	}
	return reflect.DeepEqual(got, want)
}

func adminServerRow() *sqlmock.Rows {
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

func adminNodeSettingsRow(routing, multiplex any) *sqlmock.Rows {
	now := time.Date(2026, 12, 28, 22, 0, 0, 0, time.UTC)
	return sqlmock.NewRows([]string{
		"machine_id", "listen_ip", "trusted_x_forwarded_for", "cert_mode", "cert_file", "key_file",
		"provider", "dns_env", "tls_cert", "tls_key", "reject_unknown_sni", "mtu",
		"server_port_range", "user_hint_is_mandatory", "audit_enable", "ss2022_mode", "sort", "created_at", "updated_at",
		"oxrift_routing", "oxrift_multiplex", "oxrift_tuic",
	}).AddRow(nil, "0.0.0.0", []byte(`[]`), "http", "", "", "", "", nil, nil, false, 0, "", false, false, "standard", 0, now, now, routing, multiplex, nil)
}

func TestV2NodeNodeAdminSavesAndReturnsOxriftFields(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	st := &store.Store{Queries: storedb.New(sqlDB), DB: sqlDB}
	// NewSettingsStore loads the default settings once; no rows is a valid state.
	mock.ExpectQuery(`(?s)-- name: ListSettings :many\s+SELECT name, value, updated_at FROM setting`).
		WillReturnRows(sqlmock.NewRows([]string{"name", "value", "updated_at"}))
	settings, err := service.NewSettingsStore(context.Background(), st)
	if err != nil {
		t.Fatal(err)
	}
	svc := v2node.New(st, settings, nil, nil)
	h := &Handler{V2Node: svc}

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/v1/admin/servers/:id/v2node", httpx.Handler(h.getV2NodeNode).Gin)
	r.PUT("/api/v1/admin/servers/:id/v2node", httpx.Handler(h.saveV2NodeNode).Gin)

	serverQuery := `(?s)-- name: ServerByID :one\s+SELECT id, name, protocol, host, port, rate_percent, speed_limit, sort, visible, enabled, config, client, created_at, updated_at, node_id, parent_id, tags, rate_ranges, upload, download, traffic_limit, stop_on_limit, traffic_reset_day, traffic_reset_at, config_token FROM server WHERE id = \?`
	settingsQuery := `(?s)SELECT machine_id, listen_ip, trusted_x_forwarded_for, cert_mode, cert_file, key_file,\s+provider, dns_env, tls_cert, tls_key, reject_unknown_sni, mtu,\s+server_port_range, user_hint_is_mandatory, audit_enable, ss2022_mode, sort, created_at, updated_at,\s+oxrift_routing, oxrift_multiplex, oxrift_tuic\s+FROM v2node_node WHERE server_id = \?`
	routing := `{"schema_version":1,"outbounds":{"direct":{"protocol":"direct"}},"routing":{"default_outbound":"direct"}}`
	multiplex := `{"enabled":true,"protocols":["h2mux"],"max_streams_per_connection":16}`
	body := `{"listen_ip":"0.0.0.0","trusted_x_forwarded_for":[],"cert_mode":"http",` +
		`"cert_file":"","key_file":"","provider":"","dns_env":"","tls_cert":"","tls_key":"",` +
		`"reject_unknown_sni":false,"mtu":0,"server_port_range":"","user_hint_is_mandatory":false,` +
		`"audit_enable":false,"ss2022_mode":"standard",` +
		`"oxrift_routing":` + routing + `,"oxrift_multiplex":` + multiplex + `}`

	// PUT: load the target, upsert all columns, then return the saved view.
	mock.ExpectQuery(serverQuery).WithArgs(int64(7)).WillReturnRows(adminServerRow())
	mock.ExpectExec(`INSERT INTO v2node_node`).WithArgs(
		sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
		sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
		sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
		sqlmock.AnyArg(), adminJSONArg{routing}, adminJSONArg{multiplex}, nil,
	).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(serverQuery).WithArgs(int64(7)).WillReturnRows(adminServerRow())
	mock.ExpectQuery(settingsQuery).WithArgs(int64(7)).WillReturnRows(adminNodeSettingsRow([]byte(routing), []byte(multiplex)))

	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/servers/7/v2node", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("PUT status=%d body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"oxrift_routing"`) ||
		!strings.Contains(w.Body.String(), `"oxrift_multiplex"`) {
		t.Fatalf("PUT response = %s", w.Body.String())
	}

	// GET: the view must include both documents and not serialize an unset one.
	mock.ExpectQuery(serverQuery).WithArgs(int64(7)).WillReturnRows(adminServerRow())
	mock.ExpectQuery(settingsQuery).WithArgs(int64(7)).WillReturnRows(adminNodeSettingsRow([]byte(routing), []byte(multiplex)))
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/servers/7/v2node", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET status=%d body=%s", w.Code, w.Body.String())
	}
	var response struct {
		Data struct {
			OxriftRouting   map[string]any `json:"oxrift_routing"`
			OxriftMultiplex map[string]any `json:"oxrift_multiplex"`
			OxriftTuic      map[string]any `json:"oxrift_tuic"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Data.OxriftRouting["schema_version"] != float64(1) ||
		response.Data.OxriftMultiplex["enabled"] != true || response.Data.OxriftTuic != nil {
		t.Fatalf("GET data = %+v", response.Data)
	}
	if regexp.MustCompile(`"oxrift_tuic"`).Match(w.Body.Bytes()) {
		t.Fatalf("unset oxrift_tuic was serialized: %s", w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
