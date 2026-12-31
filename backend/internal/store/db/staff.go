package db

import (
	"context"
	"database/sql"
	"strings"
	"time"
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

// StaffClient 是员工端客户列表行，ID 字段返回 pubid。UserID 只在服务端使用，不暴露内部 ID。
type StaffClient struct {
	ID                   int64      `json:"id"`
	UserID               int64      `json:"-"`
	Email                string     `json:"email"`
	DisplayName          string     `json:"display_name"`
	Banned               bool       `json:"banned"`
	ExpiredAt            *time.Time `json:"expired_at"`
	ActiveDevices        int64      `json:"active_devices"`
	OnlineDevices        int        `json:"online_devices"`
	PlanID               *int64     `json:"plan_id"`
	Upload               int64      `json:"upload"`
	Download             int64      `json:"download"`
	TrafficLimit         int64      `json:"traffic_limit"`
	EffectiveDeviceLimit int64      `json:"effective_device_limit"`
	Status               string     `json:"status"`
}

// StaffClientFilter 是员工端客户筛选条件。Status 取 active/expired/traffic/banned。
type StaffClientFilter struct {
	Query  string
	Status string
	PlanID *int64
}

// StaffClientStatus 是客户列表的展示状态，优先级 banned > expired > traffic > active。
func StaffClientStatus(banned bool, expiredAt *time.Time, trafficLimit, upload, download int64, now time.Time) string {
	switch {
	case banned:
		return "banned"
	case expiredAt != nil && !expiredAt.After(now):
		return "expired"
	case trafficLimit > 0 && upload+download >= trafficLimit:
		return "traffic"
	default:
		return "active"
	}
}

// ListStaffClients 返回 inviter_id = staffID 的客户；query 可按邮箱或 pubid 搜索。
func (q *Queries) ListStaffClients(ctx context.Context, staffID int64, query string, limit, offset int32) ([]StaffClient, int64, error) {
	return q.ListStaffClientsFiltered(ctx, staffID, StaffClientFilter{Query: query}, limit, offset)
}

// ListStaffClientsFiltered 返回按状态/套餐筛选后的员工客户。
func (q *Queries) ListStaffClientsFiltered(ctx context.Context, staffID int64, f StaffClientFilter, limit, offset int32) ([]StaffClient, int64, error) {
	where := `u.is_admin = FALSE AND u.is_staff = FALSE`
	args := []any{}
	if staffID > 0 {
		where = `u.inviter_id = ? AND ` + where
		args = append(args, staffID)
	}
	if query := strings.TrimSpace(f.Query); query != "" {
		where += ` AND (u.email LIKE ? OR CAST(u.pubid AS CHAR) = ?)`
		args = append(args, "%"+query+"%", query)
	}
	if f.PlanID != nil {
		where += ` AND u.plan_id = ?`
		args = append(args, *f.PlanID)
	}
	switch f.Status {
	case "banned":
		where += ` AND u.banned = TRUE`
	case "expired":
		where += ` AND NOT u.banned AND u.expired_at IS NOT NULL AND u.expired_at <= UTC_TIMESTAMP()`
	case "traffic":
		where += ` AND NOT u.banned AND (u.expired_at IS NULL OR u.expired_at > UTC_TIMESTAMP()) AND u.traffic_limit > 0 AND u.upload + u.download >= u.traffic_limit`
	case "active":
		where += ` AND NOT u.banned AND (u.expired_at IS NULL OR u.expired_at > UTC_TIMESTAMP()) AND (u.traffic_limit = 0 OR u.upload + u.download < u.traffic_limit)`
	}
	var total int64
	if err := q.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user u WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := q.db.QueryContext(ctx, `SELECT u.id, u.pubid, u.email, COALESCE(p.name, ''), u.banned, u.expired_at,
		(SELECT COUNT(*) FROM v2_user_devices d WHERE d.user_id = u.id AND (d.status IN (0,1) OR (d.cooldown_until IS NOT NULL AND d.cooldown_until > UTC_TIMESTAMP()))),
		u.plan_id, u.upload, u.download, u.traffic_limit, COALESCE(u.device_limit, p.device_limit, 0)
		FROM user u LEFT JOIN plan p ON p.id = u.plan_id
		WHERE `+where+` ORDER BY u.id DESC LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]StaffClient, 0, limit)
	now := time.Now().UTC()
	for rows.Next() {
		var c StaffClient
		var expired sql.NullTime
		if err := rows.Scan(&c.UserID, &c.ID, &c.Email, &c.DisplayName, &c.Banned, &expired, &c.ActiveDevices,
			&c.PlanID, &c.Upload, &c.Download, &c.TrafficLimit, &c.EffectiveDeviceLimit); err != nil {
			return nil, 0, err
		}
		if expired.Valid {
			t := expired.Time
			c.ExpiredAt = &t
		}
		c.Status = StaffClientStatus(c.Banned, c.ExpiredAt, c.TrafficLimit, c.Upload, c.Download, now)
		out = append(out, c)
	}
	return out, total, rows.Err()
}
