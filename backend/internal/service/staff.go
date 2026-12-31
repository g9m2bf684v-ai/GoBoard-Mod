package service

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"goboard/internal/httpx"
	"goboard/internal/store/db"
)

// SetStaff 允许管理员给用户开启/关闭员工角色。关闭时立即注销该账号的员工会话；
// 用户端/管理端会话不受影响，客户范围仍由 user.inviter_id 硬隔离。
func (a *Accounts) SetStaff(ctx context.Context, operator Actor, id int64, isStaff bool) error {
	return a.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if _, err := lockByAdmin(ctx, q, operator, id); err != nil {
			return err
		}
		if err := q.SetUserStaff(ctx, isStaff, id); err != nil {
			return err
		}
		if !isStaff {
			return q.DeleteStaffSessions(ctx, id)
		}
		return nil
	})
}

// StaffIsStaff 读取一个用户是否仍有员工角色，供管理端详情和测试使用。
func (a *Accounts) StaffIsStaff(ctx context.Context, id int64) (bool, error) {
	staff, err := a.store.UserIsStaff(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, httpx.ErrNotFound
	}
	return staff, err
}

// StaffOption is a Staff account option for admin filters.
type StaffOption struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
}

// StaffOptions returns real Staff accounts for Admin filters. Administrators
// are excluded even when they also have the Staff flag.
func (a *Accounts) StaffOptions(ctx context.Context) ([]StaffOption, error) {
	rows, err := a.store.DB.QueryContext(ctx, `
		SELECT id, email FROM user
		WHERE is_staff = TRUE AND is_admin = FALSE
		ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StaffOption{}
	for rows.Next() {
		var item StaffOption
		if err := rows.Scan(&item.ID, &item.Email); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// StaffClients 是员工端客户列表服务，范围永远限定 inviter_id = staffID。
func (a *Accounts) StaffClients(ctx context.Context, staffID int64, query string, limit, offset int32) ([]db.StaffClient, int64, error) {
	if staffID < 0 {
		return []db.StaffClient{}, 0, nil
	}
	return a.store.ListStaffClients(ctx, staffID, strings.TrimSpace(query), limit, offset)
}
