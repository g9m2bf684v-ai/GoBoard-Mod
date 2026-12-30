package service

import (
	"context"
	"database/sql/driver"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

// stringArg verifies that a JSON column argument is bound as text, not []byte.
// MySQL rejects []byte JSON parameters with Error 3144 (CHARACTER SET 'binary').
type stringArg struct{}

func (stringArg) Match(value driver.Value) bool {
	text, ok := value.(string)
	return ok && text != ""
}

func externalNodeWriteArgs(total int) []driver.Value {
	args := []driver.Value{stringArg{}, stringArg{}, stringArg{}, stringArg{}}
	for len(args) < total {
		args = append(args, sqlmock.AnyArg())
	}
	return args
}

func TestExternalNodeImportLinks(t *testing.T) {
	st, mock := newTestStore(t)
	mock.ExpectQuery(`SELECT cf_api_token FROM v2_server_external WHERE id = \?`).
		WithArgs(int64(0)).WillReturnRows(sqlmock.NewRows([]string{"cf_api_token"}))
	mock.ExpectExec(`(?s)INSERT INTO v2_server_external`).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery(`(?s)SELECT .* FROM v2_server_external WHERE id = \?`).
		WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows(externalNodeTestColumns).
			AddRow(externalNodeTestRow(t, 1, "VLESS", nil, nil, true, false, "v.example.com")...))
	s := NewExternalNodes(st, &SettingsStore{})
	result, err := s.Import(context.Background(), "links",
		"vless://11111111-1111-1111-1111-111111111111@v.example.com:443?security=tls&sni=v.example.com#VLESS",
		ExternalImportOptions{Show: true, HealthEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if result.Imported != 1 || result.Skipped != 0 || len(result.Errors) != 0 {
		t.Fatalf("result = %+v", result)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestExternalNodeImportClash(t *testing.T) {
	st, mock := newTestStore(t)
	mock.ExpectQuery(`SELECT cf_api_token FROM v2_server_external WHERE id = \?`).
		WithArgs(int64(0)).WillReturnRows(sqlmock.NewRows([]string{"cf_api_token"}))
	mock.ExpectExec(`(?s)INSERT INTO v2_server_external`).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery(`(?s)SELECT .* FROM v2_server_external WHERE id = \?`).
		WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows(externalNodeTestColumns).
			AddRow(externalNodeTestRow(t, 1, "clash-ss", nil, nil, true, false, "ss.example.com")...))
	s := NewExternalNodes(st, &SettingsStore{})
	result, err := s.Import(context.Background(), "clash", `proxies:
  - name: clash-ss
    type: ss
    server: ss.example.com
    port: 8388
    cipher: aes-128-gcm
    password: sspass
`, ExternalImportOptions{Show: true, HealthEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if result.Imported != 1 || result.Skipped != 0 || len(result.Errors) != 0 {
		t.Fatalf("result = %+v", result)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestExternalNodeGroupCRUD(t *testing.T) {
	st, mock := newTestStore(t)
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	columns := []string{"id", "name", "sort", "created_at", "updated_at"}
	mock.ExpectQuery(`SELECT id, name, sort, created_at, updated_at FROM v2_external_node_group ORDER BY sort, id`).
		WillReturnRows(sqlmock.NewRows(columns).AddRow(int64(1), "core", int32(0), now, now))
	mock.ExpectExec(`INSERT INTO v2_external_node_group`).WithArgs("core", int32(1)).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery(`SELECT id, name, sort, created_at, updated_at FROM v2_external_node_group WHERE id = \?`).
		WithArgs(int64(1)).WillReturnRows(sqlmock.NewRows(columns).AddRow(int64(1), "core", int32(1), now, now))
	mock.ExpectExec(`UPDATE v2_external_node_group SET name = \?, sort = \? WHERE id = \?`).
		WithArgs("renamed", int32(2), int64(1)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT id, name, sort, created_at, updated_at FROM v2_external_node_group WHERE id = \?`).
		WithArgs(int64(1)).WillReturnRows(sqlmock.NewRows(columns).AddRow(int64(1), "renamed", int32(2), now, now))
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE v2_server_external SET node_group_id = NULL WHERE node_group_id = \?`).
		WithArgs(int64(1)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`DELETE FROM v2_external_node_group WHERE id = \?`).
		WithArgs(int64(1)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	s := NewExternalNodes(st, &SettingsStore{})
	groups, err := s.ListGroups(context.Background())
	if err != nil || len(groups) != 1 || groups[0].Name != "core" {
		t.Fatalf("groups = %+v, %v", groups, err)
	}
	s.snapshotValid = true
	created, err := s.SaveGroup(context.Background(), 0, "core", 1)
	if err != nil || created.ID != 1 || created.Name != "core" {
		t.Fatalf("created = %+v, %v", created, err)
	}
	if s.snapshotValid {
		t.Fatal("SaveGroup did not invalidate the snapshot")
	}
	s.snapshotValid = true
	updated, err := s.SaveGroup(context.Background(), 1, "renamed", 2)
	if err != nil || updated.Name != "renamed" || updated.Sort != 2 {
		t.Fatalf("updated = %+v, %v", updated, err)
	}
	if err := s.DeleteGroup(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestExternalNodeImportClashFlowBatchKeepsEmojiAndLongNames(t *testing.T) {
	const count = 20
	var yaml strings.Builder
	yaml.WriteString("proxies:\n")
	for i := 1; i <= count; i++ {
		name := fmt.Sprintf("🇭🇰 HongKong %02d %s", i, strings.Repeat("•", 55))
		fmt.Fprintf(&yaml, "  - { name: '%s', type: vless, server: n%02d.example.com, port: %d, uuid: 22718e80-9af1-4041-bba2-b441b5e6adba, udp: true, flow: xtls-rprx-vision, tls: true, skip-cert-verify: false, client-fingerprint: chrome, servername: cdn-dynmedia-1.microsoft.com, reality-opts: { public-key: CZ6z3kTBbzB2-u1DyAQNXqLgXxgJPflECa395fsnyzE, short-id: 0123abcd } }\n", name, i, 16600+i)
	}
	st, mock := newTestStore(t)
	for i := 1; i <= count; i++ {
		mock.ExpectQuery(`SELECT cf_api_token FROM v2_server_external WHERE id = \?`).
			WithArgs(int64(0)).WillReturnRows(sqlmock.NewRows([]string{"cf_api_token"}))
		mock.ExpectExec(`(?s)INSERT INTO v2_server_external`).
			WithArgs(externalNodeWriteArgs(24)...).
			WillReturnResult(sqlmock.NewResult(int64(i), 1))
		mock.ExpectQuery(`(?s)SELECT .* FROM v2_server_external WHERE id = \?`).
			WithArgs(int64(i)).
			WillReturnRows(sqlmock.NewRows(externalNodeTestColumns).
				AddRow(externalNodeTestRow(t, int64(i), fmt.Sprintf("imported-%02d", i), nil, nil, true, false, fmt.Sprintf("n%02d.example.com", i))...))
	}
	s := NewExternalNodes(st, &SettingsStore{})
	result, err := s.Import(context.Background(), "clash", yaml.String(), ExternalImportOptions{Show: true, HealthEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("imported=%d skipped=%d errors=%d", result.Imported, result.Skipped, len(result.Errors))
	if result.Imported != count || result.Skipped != 0 || len(result.Errors) != 0 {
		t.Fatalf("result = %+v; first error = %v", result, func() string {
			if len(result.Errors) > 0 {
				return result.Errors[0]
			}
			return ""
		}())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
