package db

import (
	"context"
	"database/sql"
	"strings"
)

// UserIsStaff 读取员工标志。目标生成的 User 查询不包含 is_staff，登录/鉴权按需查询。
func (q *Queries) UserIsStaff(ctx context.Context, userID int64) (bool, error) {
	var staff bool
	err := q.db.QueryRowContext(ctx, `SELECT is_staff FROM user WHERE id = ?`, userID).Scan(&staff)
	return staff, err
}

func (q *Queries) SetUserStaff(ctx context.Context, isStaff bool, userID int64) error {
	_, err := q.db.ExecContext(ctx, `UPDATE user SET is_staff = ? WHERE id = ?`, isStaff, userID)
	return err
}

func (q *Queries) DeleteStaffSessions(ctx context.Context, userID int64) error {
	_, err := q.db.ExecContext(ctx, `DELETE FROM session WHERE user_id = ? AND audience = 'staff'`, userID)
	return err
}

// StaffClient 是员工端客户列表行，ID 字段返回 pubid。
type StaffClient struct {
	ID            int64   `json:"id"`
	Email         string  `json:"email"`
	DisplayName   string  `json:"display_name"`
	Banned        bool    `json:"banned"`
	ExpiredAt     *string `json:"expired_at"`
	ActiveDevices int64   `json:"active_devices"`
}

// ListStaffClients 返回 inviter_id = staffID 的客户；query 可按邮箱或 pubid 搜索。
func (q *Queries) ListStaffClients(ctx context.Context, staffID int64, query string, limit, offset int32) ([]StaffClient, int64, error) {
	where := `u.inviter_id = ? AND u.is_admin = FALSE AND u.is_staff = FALSE`
	args := []any{staffID}
	if q := strings.TrimSpace(query); q != "" {
		where += ` AND (u.email LIKE ? OR CAST(u.pubid AS CHAR) = ?)`
		args = append(args, "%"+q+"%", q)
	}
	var total int64
	if err := q.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user u WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := q.db.QueryContext(ctx, `SELECT u.pubid, u.email, COALESCE(p.name, ''), u.banned, u.expired_at,
		(SELECT COUNT(*) FROM v2_user_devices d WHERE d.user_id = u.id AND (d.status IN (0,1) OR (d.cooldown_until IS NOT NULL AND d.cooldown_until > UTC_TIMESTAMP())))
		FROM user u LEFT JOIN plan p ON p.id = u.plan_id
		WHERE `+where+` ORDER BY u.id DESC LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]StaffClient, 0, limit)
	for rows.Next() {
		var c StaffClient
		var expired sql.NullTime
		if err := rows.Scan(&c.ID, &c.Email, &c.DisplayName, &c.Banned, &expired, &c.ActiveDevices); err != nil {
			return nil, 0, err
		}
		if expired.Valid {
			s := expired.Time.UTC().Format("2006-01-02T15:04:05Z")
			c.ExpiredAt = &s
		}
		out = append(out, c)
	}
	return out, total, rows.Err()
}
