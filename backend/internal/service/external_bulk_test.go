package service

import (
	"context"
	"database/sql/driver"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func bulkService(t *testing.T) (*ExternalNodes, sqlmock.Sqlmock) {
	t.Helper()
	st, mock := newTestStore(t)
	return NewExternalNodes(st, &SettingsStore{}), mock
}

func expectBulkCount(mock sqlmock.Sqlmock, args ...driver.Value) {
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM v2_server_external WHERE id IN (?,?)`)).
		WithArgs(args...).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(2)))
}

func expectBulkUpdate(mock sqlmock.Sqlmock, query string, args ...driver.Value) {
	mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(args...).WillReturnResult(sqlmock.NewResult(0, 2))
}

func TestExternalBulkDDNSEnabled(t *testing.T) {
	s, mock := bulkService(t)
	s.snapshotValid = true
	mock.ExpectBegin()
	expectBulkCount(mock, int64(1), int64(2))
	mock.ExpectQuery(`(?s)SELECT COUNT\(\*\) FROM v2_server_external WHERE id IN \(\?,\?\).*ddns_domain.*`).
		WithArgs(int64(1), int64(2)).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(0)))
	expectBulkUpdate(mock, `UPDATE v2_server_external SET ddns_enabled = ? WHERE id IN (?,?)`, true, int64(1), int64(2))
	mock.ExpectCommit()
	n, err := s.BatchSetDDNSEnabled(context.Background(), []int64{1, 2}, true)
	if err != nil || n != 2 {
		t.Fatalf("enable = %d, %v", n, err)
	}
	if s.snapshotValid {
		t.Fatal("snapshot was not invalidated after commit")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}

	s, mock = bulkService(t)
	mock.ExpectBegin()
	expectBulkCount(mock, int64(1), int64(2))
	expectBulkUpdate(mock, `UPDATE v2_server_external SET ddns_enabled = ? WHERE id IN (?,?)`, false, int64(1), int64(2))
	mock.ExpectCommit()
	if n, err := s.BatchSetDDNSEnabled(context.Background(), []int64{1, 2}, false); err != nil || n != 2 {
		t.Fatalf("disable = %d, %v", n, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestExternalBulkDDNSEnabledRejectsIncompleteNodes(t *testing.T) {
	s, mock := bulkService(t)
	mock.ExpectBegin()
	expectBulkCount(mock, int64(1), int64(2))
	mock.ExpectQuery(`(?s)SELECT COUNT\(\*\) FROM v2_server_external WHERE id IN \(\?,\?\).*ddns_domain.*`).
		WithArgs(int64(1), int64(2)).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(1)))
	mock.ExpectRollback()
	if _, err := s.BatchSetDDNSEnabled(context.Background(), []int64{1, 2}, true); err == nil {
		t.Fatal("incomplete node was enabled")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestExternalBulkIntervals(t *testing.T) {
	s, mock := bulkService(t)
	s.snapshotValid = true
	mock.ExpectBegin()
	expectBulkCount(mock, int64(1), int64(2))
	expectBulkUpdate(mock, `UPDATE v2_server_external SET ddns_interval = ? WHERE id IN (?,?)`, int64(60), int64(1), int64(2))
	mock.ExpectCommit()
	if n, err := s.BatchSetDDNSInterval(context.Background(), []int64{1, 2}, 60); err != nil || n != 2 {
		t.Fatalf("ddns interval = %d, %v", n, err)
	}
	if s.snapshotValid {
		t.Fatal("snapshot was not invalidated after interval update")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	for _, value := range []int{0, -1, 525601} {
		if _, err := s.BatchSetDDNSInterval(context.Background(), []int64{1}, value); err == nil {
			t.Fatalf("invalid DDNS interval %d was accepted", value)
		}
	}
	for _, value := range []int{14, 3601} {
		if _, err := s.BatchSetHealthInterval(context.Background(), []int64{1}, value); err == nil {
			t.Fatalf("invalid health interval %d was accepted", value)
		}
	}
}

func TestExternalBulkHealthInterval(t *testing.T) {
	s, mock := bulkService(t)
	mock.ExpectBegin()
	expectBulkCount(mock, int64(1), int64(2))
	expectBulkUpdate(mock, `UPDATE v2_server_external SET health_interval = ? WHERE id IN (?,?)`, int64(30), int64(1), int64(2))
	mock.ExpectCommit()
	if n, err := s.BatchSetHealthInterval(context.Background(), []int64{1, 2}, 30); err != nil || n != 2 {
		t.Fatalf("health interval = %d, %v", n, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestExternalBulkRecordType(t *testing.T) {
	s, mock := bulkService(t)
	mock.ExpectBegin()
	expectBulkCount(mock, int64(1), int64(2))
	expectBulkUpdate(mock, `UPDATE v2_server_external SET ddns_record_type = ? WHERE id IN (?,?)`, "both", int64(1), int64(2))
	mock.ExpectCommit()
	if n, err := s.BatchSetRecordType(context.Background(), []int64{1, 2}, "both"); err != nil || n != 2 {
		t.Fatalf("record type = %d, %v", n, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.BatchSetRecordType(context.Background(), []int64{1}, "v5"); err == nil {
		t.Fatal("invalid record type was accepted")
	}
}

func TestExternalBulkHealthMode(t *testing.T) {
	s, mock := bulkService(t)
	mock.ExpectBegin()
	expectBulkCount(mock, int64(1), int64(2))
	expectBulkUpdate(mock, `UPDATE v2_server_external SET health_mode = ? WHERE id IN (?,?)`, "url", int64(1), int64(2))
	mock.ExpectCommit()
	if n, err := s.BatchSetHealthMode(context.Background(), []int64{1, 2}, "url_test"); err != nil || n != 2 {
		t.Fatalf("health mode = %d, %v", n, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.BatchSetHealthMode(context.Background(), []int64{1}, "ftp"); err == nil {
		t.Fatal("invalid health mode was accepted")
	}
}

func TestExternalBulkDoHURLs(t *testing.T) {
	s, mock := bulkService(t)
	proxy := "https://doh.example.com/dns-query"
	update := ""
	mock.ExpectBegin()
	expectBulkCount(mock, int64(1), int64(2))
	expectBulkUpdate(mock, `UPDATE v2_server_external SET proxy_dns_url = ?, ddns_update_url = ? WHERE id IN (?,?)`,
		proxy, "", int64(1), int64(2))
	mock.ExpectCommit()
	if n, err := s.BatchSetDoH(context.Background(), []int64{1, 2}, &proxy, nil, &update); err != nil || n != 2 {
		t.Fatalf("DoH URLs = %d, %v", n, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"http://doh.example.com/dns-query", "https://127.0.0.1/dns-query", "https://localhost/dns-query", "not-a-url"} {
		if _, err := s.BatchSetDoH(context.Background(), []int64{1}, &bad, nil, nil); err == nil {
			t.Fatalf("unsafe URL %q was accepted", bad)
		}
	}
}

func TestExternalBulkCloudflareCredentials(t *testing.T) {
	s, mock := bulkService(t)
	mock.ExpectBegin()
	expectBulkCount(mock, int64(1), int64(2))
	expectBulkUpdate(mock, `UPDATE v2_server_external SET cf_zone_id = ? WHERE id IN (?,?)`, "zone-new", int64(1), int64(2))
	mock.ExpectCommit()
	if n, err := s.BatchSetCF(context.Background(), []int64{1, 2}, "", false, "zone-new"); err != nil || n != 2 {
		t.Fatalf("zone-only update = %d, %v", n, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}

	s, mock = bulkService(t)
	mock.ExpectBegin()
	expectBulkCount(mock, int64(1), int64(2))
	expectBulkUpdate(mock, `UPDATE v2_server_external SET cf_api_token = '' WHERE id IN (?,?)`, int64(1), int64(2))
	mock.ExpectCommit()
	if n, err := s.BatchSetCF(context.Background(), []int64{1, 2}, "", true, ""); err != nil || n != 2 {
		t.Fatalf("token clear = %d, %v", n, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.BatchSetCF(context.Background(), []int64{1}, "", false, ""); err == nil {
		t.Fatal("empty Cloudflare update was accepted")
	}

	s, mock = bulkService(t)
	mock.ExpectBegin()
	expectBulkCount(mock, int64(1), int64(2))
	expectBulkUpdate(mock, `UPDATE v2_server_external SET cf_api_token = ? WHERE id IN (?,?)`, "cf-new", int64(1), int64(2))
	mock.ExpectCommit()
	if n, err := s.BatchSetCF(context.Background(), []int64{1, 2}, "cf-new", false, ""); err != nil || n != 2 {
		t.Fatalf("token update = %d, %v", n, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestExternalBulkRejectsMissingNodes(t *testing.T) {
	s, mock := bulkService(t)
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM v2_server_external WHERE id IN (?,?)`)).
		WithArgs(int64(1), int64(2)).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(1)))
	mock.ExpectRollback()
	if _, err := s.BatchSetRecordType(context.Background(), []int64{1, 2}, "v4"); err == nil {
		t.Fatal("missing node was accepted")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
