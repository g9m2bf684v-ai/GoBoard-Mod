package service

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/store/db"
)

func TestMarkSS2022CompatUsesParentMode(t *testing.T) {
	st, mock := newTestStore(t)
	mock.ExpectQuery(`SELECT server_id, ss2022_mode FROM v2node_node WHERE server_id IN \(\?,\?\)`).
		WithArgs(int64(1), int64(2)).
		WillReturnRows(sqlmock.NewRows([]string{"server_id", "ss2022_mode"}).
			AddRow(int64(1), "v2node").AddRow(int64(2), "standard"))
	parent := int64(1)
	servers := []db.Server{{ID: 1}, {ID: 2}, {ID: 3, ParentID: &parent}}
	s := &Subscriptions{store: st}
	if err := s.markSS2022Compat(context.Background(), servers); err != nil {
		t.Fatal(err)
	}
	if !servers[0].SS2022V2Node || servers[1].SS2022V2Node || !servers[2].SS2022V2Node {
		t.Fatalf("compat flags = %v %v %v", servers[0].SS2022V2Node, servers[1].SS2022V2Node, servers[2].SS2022V2Node)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
