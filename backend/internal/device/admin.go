package device

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"goboard/internal/httpx"
)

// AdminDevice is a global device-list row for administrators.
type AdminDevice struct {
	ID           int64      `json:"id"`
	UserID       int64      `json:"user_id"`
	UserEmail    string     `json:"user_email"`
	DeviceID     string     `json:"device_id"`
	Name         string     `json:"name"`
	Platform     string     `json:"platform"`
	UA           string     `json:"ua"`
	IP           string     `json:"ip"`
	Source       string     `json:"source"`
	Status       int        `json:"status"`
	LoginAt      *time.Time `json:"login_at"`
	LastActiveAt *time.Time `json:"last_active_at"`
	LogoutAt     *time.Time `json:"logout_at"`
	CreatedAt    time.Time  `json:"created_at"`
}

// ListAll returns devices across all users, newest first. q matches the user
// email, device name/id, or IP so support staff can locate a device quickly.
func (s *Service) ListAll(ctx context.Context, q string, page httpx.Page) ([]AdminDevice, int64, error) {
	q = strings.TrimSpace(q)
	where := "1=1"
	args := []any{}
	if q != "" {
		like := "%" + q + "%"
		where = "(u.email LIKE ? OR d.name LIKE ? OR d.device_id LIKE ? OR d.ip LIKE ?)"
		args = append(args, like, like, like, like)
	}
	var total int64
	if err := s.store.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM v2_user_devices d JOIN user u ON u.id = d.user_id WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	queryArgs := append(append([]any{}, args...), page.Limit, page.Offset)
	rows, err := s.store.DB.QueryContext(ctx, `SELECT d.id, d.user_id, u.email, d.device_id, d.name, d.platform,
		d.ua, d.ip, d.source, d.status, d.login_at, d.last_active_at, d.logout_at, d.created_at
		FROM v2_user_devices d JOIN user u ON u.id = d.user_id
		WHERE `+where+` ORDER BY d.id DESC LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]AdminDevice, 0, page.Limit)
	for rows.Next() {
		var item AdminDevice
		var loginAt, lastActiveAt, logoutAt sql.NullTime
		if err := rows.Scan(&item.ID, &item.UserID, &item.UserEmail, &item.DeviceID, &item.Name, &item.Platform,
			&item.UA, &item.IP, &item.Source, &item.Status, &loginAt, &lastActiveAt, &logoutAt, &item.CreatedAt); err != nil {
			return nil, 0, err
		}
		if loginAt.Valid {
			item.LoginAt = &loginAt.Time
		}
		if lastActiveAt.Valid {
			item.LastActiveAt = &lastActiveAt.Time
		}
		if logoutAt.Valid {
			item.LogoutAt = &logoutAt.Time
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}
