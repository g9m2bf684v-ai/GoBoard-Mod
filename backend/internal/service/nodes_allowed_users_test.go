package service

import (
	"context"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestAllowedUsersFiltersByPermissionGroup(t *testing.T) {
	st, mock := newTestStore(t)
	n := &Nodes{store: st}
	items := []Traffic{{ID: 1, Upload: 1}, {ID: 2, Upload: 1}}
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, plan_id IN (SELECT id FROM plan WHERE group_id IN (?)`)).
		WithArgs(int64(3), int64(1), int64(2)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "allowed"}).
			AddRow(int64(1), true).
			AddRow(int64(2), false))
	allowed, err := n.allowedUsers(context.Background(), []int64{3}, items, func(item Traffic) int64 { return item.ID })
	if err != nil {
		t.Fatal(err)
	}
	if !allowed[1] || allowed[2] {
		t.Fatalf("allowed = %v", allowed)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
