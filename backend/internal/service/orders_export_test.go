package service

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/httpx"
)

func TestOrdersExportWritesBOMSanitizesCellsAndUsesApprovalFilter(t *testing.T) {
	st, mock := newTestStore(t)
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	mock.ExpectQuery(`(?s)SELECT id FROM orders WHERE TRUE AND approval_source IN \(\?\) AND id > \? ORDER BY id LIMIT \?`).
		WithArgs(ApprovalPayment, int64(0), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(1)))
	columns := make([]string, 34)
	for i := range columns {
		columns[i] = "c" + string(rune('a'+i))
	}
	mock.ExpectQuery(`(?s)SELECT orders.id, orders.order_no.*WHERE orders.id IN \(\?\)`).
		WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows(columns).AddRow(
			int64(1), "ORD-1", int64(7), "u@example.com", int64(9), "=1+1", nil, "new", "monthly", "completed",
			int64(1000), nil, int64(0), int64(0), int64(0), int64(0), int64(0), int64(1000), int64(0), int64(0),
			int64(0), nil, nil, nil, int64(0), int64(0), now, now, nil, nil, nil, "u@example.com", nil, int64(0),
		))
	mock.ExpectQuery(`(?s)SELECT o\.id, COALESCE\(o\.approval_source, ''\), COALESCE\(staff\.email, ''\), COALESCE\(approver\.email, ''\) FROM orders o`).
		WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "source", "staff", "approver"}).
			AddRow(int64(1), string(ApprovalPayment), "staff@example.com", "admin@example.com"))

	write, err := (&Orders{store: st}).Export(context.Background(), OrderFilter{ApprovalSources: []ApprovalSource{ApprovalPayment}})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := write(&buf, func(t httpx.Term) string { return string(t) }); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(buf.Bytes(), []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("CSV is missing the UTF-8 BOM")
	}
	text := buf.String()
	if !strings.Contains(text, "'=1+1") {
		t.Fatalf("formula cell was not neutralized: %q", text)
	}
	if !strings.Contains(text, "支付回调") {
		t.Fatalf("approval source missing: %q", text)
	}
	for _, want := range []string{"所属员工", "审批人", "staff@example.com", "admin@example.com"} {
		if !strings.Contains(text, want) {
			t.Fatalf("export missing %q: %q", want, text)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestOrdersExportShowsStaffCreateApprovalSource(t *testing.T) {
	st, mock := newTestStore(t)
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	mock.ExpectQuery(`(?s)SELECT id FROM orders WHERE TRUE AND approval_source IN \(\?\) AND id > \? ORDER BY id LIMIT \?`).
		WithArgs(ApprovalStaffCreate, int64(0), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(2)))
	columns := make([]string, 34)
	for i := range columns {
		columns[i] = "c" + string(rune('a'+i))
	}
	mock.ExpectQuery(`(?s)SELECT orders.id, orders.order_no.*WHERE orders.id IN \(\?\)`).
		WithArgs(int64(2)).
		WillReturnRows(sqlmock.NewRows(columns).AddRow(
			int64(2), "ORD-2", int64(7), "u@example.com", int64(9), "Plan", nil, "new", "weekly", "completed",
			int64(1000), nil, int64(0), int64(0), int64(0), int64(0), int64(0), int64(1000), int64(0), int64(0),
			int64(0), nil, nil, nil, int64(0), int64(0), now, now, nil, nil, nil, "u@example.com", nil, int64(0),
		))
	mock.ExpectQuery(`(?s)SELECT o\.id, COALESCE\(o\.approval_source, ''\), COALESCE\(staff\.email, ''\), COALESCE\(approver\.email, ''\) FROM orders o`).
		WithArgs(int64(2)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "source", "staff", "approver"}).
			AddRow(int64(2), string(ApprovalStaffCreate), "staff@example.com", "staff@example.com"))
	write, err := (&Orders{store: st}).Export(context.Background(), OrderFilter{ApprovalSources: []ApprovalSource{ApprovalStaffCreate}})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := write(&buf, func(t httpx.Term) string { return string(t) }); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "员工创建") || !strings.Contains(buf.String(), "1周") {
		t.Fatalf("staff_create/week label missing from CSV: %q", buf.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestOrderFilterAdminGroupAndStaff(t *testing.T) {
	staffID := int64(7)
	q, err := (&OrderFilter{
		ApprovalSources: []ApprovalSource{ApprovalSource("admin")}, StaffID: &staffID,
	}).query()
	if err != nil {
		t.Fatal(err)
	}
	sql := q.from()
	if !strings.Contains(sql, "approval_source IN (?,?)") {
		t.Fatalf("admin group was not expanded: %s", sql)
	}
	if !strings.Contains(sql, "orders.approved_by") || !strings.Contains(sql, "staff_owner.inviter_id") {
		t.Fatalf("staff scope filter missing: %s", sql)
	}
	var hasAdminCreate, hasAdminApprove, hasStaffID bool
	for _, arg := range q.args {
		switch v := arg.(type) {
		case ApprovalSource:
			hasAdminCreate = hasAdminCreate || v == ApprovalAdminCreate
			hasAdminApprove = hasAdminApprove || v == ApprovalAdminApprove
		case int64:
			hasStaffID = hasStaffID || v == staffID
		}
	}
	if !hasAdminCreate || !hasAdminApprove || !hasStaffID {
		t.Fatalf("args = %#v", q.args)
	}
}
