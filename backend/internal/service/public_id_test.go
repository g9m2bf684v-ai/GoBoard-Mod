package service

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/store"
	storedb "goboard/internal/store/db"
)

func testPublishStore(t *testing.T) (*store.Store, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return &store.Store{Queries: storedb.New(db), DB: db}, mock
}

func TestPublicIDExisting(t *testing.T) {
	st, mock := testPublishStore(t)
	mock.ExpectQuery(`SELECT pubid FROM user WHERE id = \?`).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"pubid"}).AddRow(int64(123456789)))
	a := &Accounts{store: st}
	got, err := a.PublicID(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if got != 123456789 {
		t.Fatalf("pubid = %d", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPublicIDGeneratedForLegacyUser(t *testing.T) {
	st, mock := testPublishStore(t)
	mock.ExpectQuery(`SELECT pubid FROM user WHERE id = \?`).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"pubid"}).AddRow(nil))
	mock.ExpectExec(`UPDATE user SET pubid = \? WHERE id = \? AND pubid IS NULL`).
		WithArgs(sqlmock.AnyArg(), int64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
	a := &Accounts{store: st}
	got, err := a.PublicID(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if got < 1 || got > 1<<31-1 {
		t.Fatalf("pubid out of range: %d", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestResolveUserIDFromPubID(t *testing.T) {
	st, mock := testPublishStore(t)
	mock.ExpectQuery(`SELECT id FROM user WHERE pubid = \?`).WithArgs(int64(123456789)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(7)))
	a := &Accounts{store: st}
	got, err := a.ResolveUserID(context.Background(), 123456789)
	if err != nil {
		t.Fatal(err)
	}
	if got != 7 {
		t.Fatalf("user id = %d", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPublicUserByIDDisplayName(t *testing.T) {
	st, mock := testPublishStore(t)
	pid := int64(5)
	user := &storedb.User{ID: 7, PlanID: &pid}
	mock.ExpectQuery(`SELECT pubid FROM user WHERE id = \?`).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"pubid"}).AddRow(int64(123456789)))
	mock.ExpectQuery(`(?s)-- name: PlanByID :one.*SELECT id, name, group_id, traffic_limit, speed_limit, device_limit, reset_method, created_at, updated_at, prices, visible, sellable, renewable, capacity, tags, description, sort FROM plan WHERE id = \?`).
		WithArgs(int64(5)).WillReturnRows(sqlmock.NewRows([]string{
		"id", "name", "group_id", "traffic_limit", "speed_limit", "device_limit", "reset_method",
		"created_at", "updated_at", "prices", "visible", "sellable", "renewable", "capacity", "tags", "description", "sort",
	}).AddRow(int64(5), "Pro", int64(1), int64(100), nil, nil, "monthly_first",
		time.Now(), time.Now(), []byte(`{}`), true, true, true, nil, []byte(`[]`), "desc", int64(1)))
	a := &Accounts{store: st}
	got, err := a.PublicUserByID(context.Background(), user)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != 123456789 || got.DisplayName != "Pro" {
		t.Fatalf("public user = %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
