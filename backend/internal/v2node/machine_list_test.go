package v2node

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func machineRows() *sqlmock.Rows {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	return sqlmock.NewRows([]string{
		"id", "name", "token_hash", "enroll_hash", "enroll_expires_at", "enrolled_at",
		"hostname", "version", "ip", "last_seen_at", "log_level", "update_version", "update_id", "update_error",
		"node_errors", "sort", "remark", "created_at", "updated_at",
	}).AddRow(
		int64(1), "m1", nil, nil, nil, nil, "", "", "", nil, "info", "", int64(0), "", []byte("[]"), int32(1), "", now, now,
	).AddRow(
		int64(2), "m2", nil, nil, nil, nil, "", "", "", nil, "info", "", int64(0), "", []byte("[]"), int32(2), "", now, now,
	)
}

func TestMachineListUsesOneNodeBatchQuery(t *testing.T) {
	svc, mock := mockService(t)
	mock.ExpectQuery(`(?s)SELECT id, name, token_hash, enroll_hash.*FROM node_machine ORDER BY sort, id`).
		WillReturnRows(machineRows())
	mock.ExpectQuery(`SELECT machine_id, server_id FROM v2node_node WHERE machine_id IN \(\?,\?\) ORDER BY machine_id, sort, server_id`).
		WithArgs(int64(1), int64(2)).
		WillReturnRows(sqlmock.NewRows([]string{"machine_id", "server_id"}).
			AddRow(int64(1), int64(10)).
			AddRow(int64(1), int64(11)).
			AddRow(int64(2), int64(20)))
	machines, err := svc.MachineList(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(machines) != 2 || len(machines[0].ServerIDs) != 2 || machines[0].ServerIDs[1] != 11 || machines[1].ServerIDs[0] != 20 {
		t.Fatalf("machines = %+v", machines)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSortMachinesUsesOneBatchUpdate(t *testing.T) {
	svc, mock := mockService(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE node_machine SET sort = CASE id WHEN ? THEN ? WHEN ? THEN ? END WHERE id IN (?,?)`)).
		WithArgs(int64(4), int64(2), int64(3), int64(1), int64(3), int64(4)).
		WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	if err := svc.SortMachines(context.Background(), []int64{3, 4}); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSortNodesUsesOneBatchUpdate(t *testing.T) {
	svc, mock := mockService(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE v2node_node SET sort = CASE server_id WHEN ? THEN ? WHEN ? THEN ? END WHERE server_id IN (?,?)`)).
		WithArgs(int64(7), int64(2), int64(6), int64(1), int64(6), int64(7)).
		WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	if err := svc.SortNodes(context.Background(), []int64{6, 7}); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
