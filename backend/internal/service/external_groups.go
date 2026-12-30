package service

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"goboard/internal/httpx"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// ExternalNodeGroup is an admin-managed grouping label for external nodes.
type ExternalNodeGroup struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Sort      int32     `json:"sort"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (s *ExternalNodes) ListGroups(ctx context.Context) ([]ExternalNodeGroup, error) {
	rows, err := s.store.DB.QueryContext(ctx, `SELECT id, name, sort, created_at, updated_at FROM v2_external_node_group ORDER BY sort, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ExternalNodeGroup{}
	for rows.Next() {
		var g ExternalNodeGroup
		if err := rows.Scan(&g.ID, &g.Name, &g.Sort, &g.CreatedAt, &g.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// SaveGroup creates or updates an external node group.
func (s *ExternalNodes) SaveGroup(ctx context.Context, id int64, name string, sort int32) (*ExternalNodeGroup, error) {
	name, err := normalizeName(name)
	if err != nil {
		return nil, err
	}
	if id == 0 {
		res, err := s.store.DB.ExecContext(ctx, `INSERT INTO v2_external_node_group (name, sort) VALUES (?, ?)`, name, sort)
		if err != nil {
			if store.IsDuplicate(err) {
				return nil, httpx.Invalid("外部节点分组名称已存在")
			}
			return nil, err
		}
		id, _ = res.LastInsertId()
	} else {
		res, err := s.store.DB.ExecContext(ctx, `UPDATE v2_external_node_group SET name = ?, sort = ? WHERE id = ?`, name, sort, id)
		if err != nil {
			if store.IsDuplicate(err) {
				return nil, httpx.Invalid("外部节点分组名称已存在")
			}
			return nil, err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			var exists int
			if err := s.store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM v2_external_node_group WHERE id = ?`, id).Scan(&exists); err != nil {
				return nil, err
			}
			if exists == 0 {
				return nil, httpx.ErrNotFound
			}
		}
	}
	var g ExternalNodeGroup
	err = s.store.DB.QueryRowContext(ctx, `SELECT id, name, sort, created_at, updated_at FROM v2_external_node_group WHERE id = ?`, id).
		Scan(&g.ID, &g.Name, &g.Sort, &g.CreatedAt, &g.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, httpx.ErrNotFound
	}
	if err == nil {
		s.invalidateSnapshot()
	}
	return &g, err
}

// DeleteGroup removes a group and clears the group assignment of its nodes.
func (s *ExternalNodes) DeleteGroup(ctx context.Context, id int64) error {
	err := s.store.Tx(ctx, func(tx *sql.Tx, _ *db.Queries) error {
		if _, err := tx.ExecContext(ctx, `UPDATE v2_server_external SET node_group_id = NULL WHERE node_group_id = ?`, id); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM v2_external_node_group WHERE id = ?`, id)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return httpx.ErrNotFound
		}
		return nil
	})
	if err == nil {
		s.invalidateSnapshot()
	}
	return err
}
