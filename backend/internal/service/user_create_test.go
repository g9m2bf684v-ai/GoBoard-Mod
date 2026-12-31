package service

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/store/db"
)

func TestRandomEmailLocalUsesLowercaseAndDigits(t *testing.T) {
	for range 100 {
		local, err := randomEmailLocal()
		if err != nil {
			t.Fatal(err)
		}
		if len(local) < 8 || len(local) > 12 {
			t.Fatalf("local length = %d", len(local))
		}
		for _, r := range local {
			if !strings.ContainsRune(emailLocalAlphabet, r) {
				t.Fatalf("invalid character %q in %q", r, local)
			}
		}
	}
}

func TestNormalizeEmailSuffix(t *testing.T) {
	for _, raw := range []string{"example.com", "@example.com", " example.com "} {
		got, err := normalizeEmailSuffix(raw)
		if err != nil || got != "@example.com" {
			t.Fatalf("normalizeEmailSuffix(%q) = %q, %v", raw, got, err)
		}
	}
	for _, raw := range []string{"", "@", "bad domain", "localhost", "@example"} {
		if _, err := normalizeEmailSuffix(raw); err == nil {
			t.Fatalf("normalizeEmailSuffix(%q) should fail", raw)
		}
	}
}

func TestRandomEmailsRetriesDatabaseCollision(t *testing.T) {
	a, mock := newStaffAccountsTest(t)
	mock.ExpectQuery(`SELECT email FROM user WHERE email IN \(\?,\?\) ORDER BY email`).
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"email"}).AddRow("taken@example.com"))
	mock.ExpectQuery(`SELECT email FROM user WHERE email IN \(\?,\?\) ORDER BY email`).
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"email"}))
	emails, err := a.randomEmails(context.Background(), a.store.Queries, "@example.com", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(emails) != 2 || emails[0] == emails[1] {
		t.Fatalf("emails = %v", emails)
	}
	for _, email := range emails {
		if !strings.HasSuffix(email, "@example.com") {
			t.Fatalf("email = %q", email)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestStaffBatchRandomEmailsReturnQuota(t *testing.T) {
	a, mock := newStaffAccountsTest(t)
	operator := Actor{UserID: 7, SessionID: 100}
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT id FROM user WHERE id = \? AND is_staff = TRUE FOR UPDATE`).
		WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(7)))
	expectShareSession(mock, 7, 100)
	mock.ExpectQuery(`(?s)SELECT COUNT\(\*\) FROM user\s+WHERE inviter_id = \? AND is_admin = FALSE AND is_staff = FALSE AND created_at >= \?`).
		WithArgs(int64(7), sqlmock.AnyArg()).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(0)))
	mock.ExpectQuery(`SELECT email FROM user WHERE email IN \(\?\) ORDER BY email`).
		WithArgs(sqlmock.AnyArg()).WillReturnRows(sqlmock.NewRows([]string{"email"}))
	mock.ExpectExec(`(?s)INSERT INTO user \(email, password_hash, is_admin.*`).
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), false, sqlmock.AnyArg(), sqlmock.AnyArg(),
			nil, int64(0), nil, nil, nil, nil, true, true, int64(7), nil, "").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`UPDATE user SET pubid = \? WHERE id = \? AND pubid IS NULL`).
		WithArgs(sqlmock.AnyArg(), int64(1)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`(?s)SELECT COUNT\(\*\) FROM user\s+WHERE inviter_id = \? AND is_admin = FALSE AND is_staff = FALSE AND created_at >= \?`).
		WithArgs(int64(7), sqlmock.AnyArg()).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(1)))
	mock.ExpectCommit()

	result, err := a.StaffCreateUsers(context.Background(), operator, 7, StaffBatchCreateInput{
		EmailSuffix: "@example.com", Count: 1, Password: "Password123!",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Items) != 1 || !strings.HasSuffix(result.Items[0].Email, "@example.com") {
		t.Fatalf("items = %+v", result.Items)
	}
	if result.Quota.UsedToday != 1 || result.Quota.RemainingToday != 99 {
		t.Fatalf("quota = %+v", result.Quota)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestStaffCreateUserRequiresPeriodWithPlan(t *testing.T) {
	plan := int64(9)
	_, err := (&Accounts{}).StaffCreateUser(context.Background(), Actor{}, 7, StaffCreateUserInput{
		Email: "x@example.com", Password: "Password123!", PlanID: &plan,
	})
	if err == nil || !strings.Contains(httpx.Text(err), "套餐周期") {
		t.Fatalf("error = %v", err)
	}
	_, err = (&Accounts{}).StaffCreateUser(context.Background(), Actor{}, 7, StaffCreateUserInput{
		Email: "x@example.com", Password: "Password123!", Period: billing.Monthly,
	})
	if err == nil {
		t.Fatal("period without plan should fail")
	}
}

func TestAdminBatchIsNotBlockedAtStaffDailyLimit(t *testing.T) {
	a, mock := newStaffAccountsTest(t)
	operator := Actor{UserID: 99, SessionID: 200}
	mock.ExpectBegin()
	expectShareSession(mock, 99, 200)
	args := make([]driver.Value, 0, 101)
	for range 101 {
		args = append(args, sqlmock.AnyArg())
	}
	mock.ExpectQuery(`SELECT email FROM user WHERE email IN \(\?(?:,\?)*\) ORDER BY email`).
		WithArgs(args...).
		WillReturnError(errors.New("stop after validation"))
	mock.ExpectRollback()
	_, err := a.AdminBatchCreateUsers(context.Background(), operator, AdminBatchCreateInput{
		EmailSuffix: "@example.com", Count: 101, Password: "Password123!",
	})
	if err == nil || !strings.Contains(err.Error(), "stop after validation") {
		t.Fatalf("error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestStaffCreateUserWithPlanCreatesOrderWithStaffSource(t *testing.T) {
	a, mock := newStaffAccountsTest(t)
	operator := Actor{UserID: 7, SessionID: 100}
	plan := int64(9)
	var got assignOrderSpec
	a.orderAssignTx = func(_ context.Context, _ *sql.Tx, _ *db.Queries, spec assignOrderSpec) (string, *CreatedOrderInfo, error) {
		got = spec
		return "ORD-1", &CreatedOrderInfo{
			ID: 77, OrderNo: "ORD-1", Status: billing.OrderCompleted,
			ApprovalSource: spec.Source, PlanID: spec.PlanID, PlanName: "Plan", Period: spec.Period,
		}, nil
	}
	mock.ExpectQuery(`SELECT email FROM user WHERE email IN \(\?\) ORDER BY email`).
		WithArgs("plan@example.com").WillReturnRows(sqlmock.NewRows([]string{"email"}))
	expectStaffQuotaLock(mock, 7, 100, 0)
	mock.ExpectExec(`(?s)INSERT INTO user \(email, password_hash, is_admin.*`).
		WithArgs("plan@example.com", sqlmock.AnyArg(), false, sqlmock.AnyArg(), sqlmock.AnyArg(),
			nil, int64(0), nil, nil, nil, nil, true, true, int64(7), nil, "").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`UPDATE user SET pubid = \? WHERE id = \? AND pubid IS NULL`).
		WithArgs(sqlmock.AnyArg(), int64(1)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	result, err := a.StaffCreateUser(context.Background(), operator, 7, StaffCreateUserInput{
		Email: "plan@example.com", Password: "Password123!", PlanID: &plan, Period: billing.Weekly,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.UserID != 1 || got.Source != ApprovalStaffCreate || got.ApprovedBy != 7 ||
		got.ScopeStaffID != 7 || got.Period != billing.Weekly || got.PlanID != plan {
		t.Fatalf("order spec = %+v", got)
	}
	if result.Order == nil || result.Order.ID != 77 || result.Order.Status != billing.OrderCompleted {
		t.Fatalf("result = %+v", result)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAdminCreateWithPlanCreatesOrderWithAdminSource(t *testing.T) {
	a, mock := newStaffAccountsTest(t)
	operator := Actor{UserID: 99, SessionID: 200}
	plan := int64(9)
	var got assignOrderSpec
	a.orderAssignTx = func(_ context.Context, _ *sql.Tx, _ *db.Queries, spec assignOrderSpec) (string, *CreatedOrderInfo, error) {
		got = spec
		return "ORD-2", &CreatedOrderInfo{
			ID: 88, OrderNo: "ORD-2", Status: billing.OrderCompleted,
			ApprovalSource: spec.Source, PlanID: spec.PlanID, PlanName: "Plan", Period: spec.Period,
		}, nil
	}
	mock.ExpectBegin()
	expectShareSession(mock, 99, 200)
	mock.ExpectExec(`(?s)INSERT INTO user \(email, password_hash, is_admin.*`).
		WithArgs("adminplan@example.com", sqlmock.AnyArg(), false, sqlmock.AnyArg(), sqlmock.AnyArg(),
			nil, int64(0), nil, nil, nil, nil, true, true, nil, nil, "").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`UPDATE user SET pubid = \? WHERE id = \? AND pubid IS NULL`).
		WithArgs(sqlmock.AnyArg(), int64(1)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	result, err := a.CreateDetailed(context.Background(), operator, CreateUserInput{
		Email: "adminplan@example.com", Password: "Password123!", PlanID: &plan, Period: billing.Monthly,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.UserID != 1 || got.Source != ApprovalAdminCreate || got.ApprovedBy != 99 ||
		got.ScopeStaffID != 0 || got.Period != billing.Monthly {
		t.Fatalf("order spec = %+v", got)
	}
	if result.Order == nil || result.Order.ID != 88 || result.UserID != 1 {
		t.Fatalf("result = %+v", result)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAdminCreateGeneratesPasswordWhenBlank(t *testing.T) {
	a, mock := newStaffAccountsTest(t)
	operator := Actor{UserID: 99, SessionID: 200}
	mock.ExpectBegin()
	expectShareSession(mock, 99, 200)
	mock.ExpectExec(`(?s)INSERT INTO user \(email, password_hash, is_admin.*`).
		WithArgs("blankpass@example.com", sqlmock.AnyArg(), false, sqlmock.AnyArg(), sqlmock.AnyArg(),
			nil, int64(0), nil, nil, nil, nil, true, true, nil, nil, "").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`UPDATE user SET pubid = \? WHERE id = \? AND pubid IS NULL`).
		WithArgs(sqlmock.AnyArg(), int64(1)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	result, err := a.CreateDetailed(context.Background(), operator, CreateUserInput{
		Email: "blankpass@example.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Password == "" || len(result.Password) < 8 {
		t.Fatalf("generated password = %q", result.Password)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
