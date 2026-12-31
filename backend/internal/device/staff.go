package device

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"goboard/internal/httpx"
)

// StaffDevice is a device row across every customer managed by one staff
// member. EffectiveDeviceLimit is the panel quota (user override then plan);
// OnlineDevices is the number of node-reported online IPs, a different metric.
type StaffDevice struct {
	ID                   int64      `json:"id"`
	UserID               int64      `json:"user_id"`
	UserPubID            int64      `json:"user_pubid"`
	UserEmail            string     `json:"user_email"`
	DeviceID             string     `json:"device_id"`
	Name                 string     `json:"name"`
	Platform             string     `json:"platform"`
	UA                   string     `json:"ua"`
	IP                   string     `json:"ip"`
	Source               string     `json:"source"`
	Status               int        `json:"status"`
	State                string     `json:"state"`
	LoginAt              *time.Time `json:"login_at"`
	LastActiveAt         *time.Time `json:"last_active_at"`
	LogoutAt             *time.Time `json:"logout_at"`
	EffectiveDeviceLimit int64      `json:"effective_device_limit"`
	DeviceCount          int64      `json:"device_count"`
	OnlineDevices        int        `json:"online_devices"`
	AliveIP              int        `json:"alive_ip"`
	CreatedAt            time.Time  `json:"created_at"`
}

// StaffDeviceFilter is the staff device management filter.
type StaffDeviceFilter struct {
	Query  string
	Status string
}

func escapeLike(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

func staffDeviceState(status int, logoutType sql.NullString, cooldown sql.NullTime, now time.Time) string {
	if status == StatusOnline || status == 0 || (cooldown.Valid && cooldown.Time.After(now)) {
		return "active"
	}
	if status == StatusLogout && logoutType.Valid && logoutType.String == logoutIdle {
		return "idle"
	}
	return "revoked"
}

// ListAllForStaff returns devices belonging to customers with
// inviter_id = staffID. Administrator and staff accounts are excluded, and
// zero/negative staff IDs are rejected instead of widening to a global view.
func (s *Service) ListAllForStaff(ctx context.Context, staffID int64, f StaffDeviceFilter, page httpx.Page) ([]StaffDevice, int64, error) {
	if staffID <= 0 {
		return []StaffDevice{}, 0, nil
	}
	where := `u.inviter_id = ? AND u.is_admin = FALSE AND u.is_staff = FALSE`
	args := []any{staffID}
	if q := strings.TrimSpace(f.Query); q != "" {
		like := "%" + escapeLike(q) + "%"
		where += ` AND (u.email LIKE ? OR d.name LIKE ? OR d.device_id LIKE ? OR d.ip LIKE ?)`
		args = append(args, like, like, like, like)
	}
	now := s.now().UTC()
	switch f.Status {
	case "":
	case "active":
		where += ` AND (d.status IN (0, 1) OR (d.cooldown_until IS NOT NULL AND d.cooldown_until > ?))`
		args = append(args, now)
	case "idle":
		where += ` AND d.status = 2 AND d.logout_type = 'idle'`
	case "revoked":
		where += ` AND d.status IN (2, 3, 4) AND (d.logout_type IS NULL OR d.logout_type <> 'idle')`
	default:
		return nil, 0, httpx.Invalid("设备状态不正确")
	}

	var total int64
	if err := s.store.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM v2_user_devices d JOIN user u ON u.id = d.user_id WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	queryArgs := append(append([]any{}, args...), page.Limit, page.Offset)
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT d.id, d.user_id, COALESCE(u.pubid, 0), u.email, d.device_id, d.name, d.platform,
		       d.ua, d.ip, d.source, d.status, d.login_at, d.last_active_at, d.logout_at,
		       d.cooldown_until, d.logout_type, COALESCE(u.device_limit, p.device_limit, 0), d.created_at
		FROM v2_user_devices d JOIN user u ON u.id = d.user_id
		LEFT JOIN plan p ON p.id = u.plan_id
		WHERE `+where+` ORDER BY (d.status = 1) DESC, d.last_active_at DESC, d.id DESC LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]StaffDevice, 0, page.Limit)
	for rows.Next() {
		var item StaffDevice
		var loginAt, lastActiveAt, logoutAt, cooldown sql.NullTime
		var logoutType sql.NullString
		if err := rows.Scan(&item.ID, &item.UserID, &item.UserPubID, &item.UserEmail, &item.DeviceID,
			&item.Name, &item.Platform, &item.UA, &item.IP, &item.Source, &item.Status,
			&loginAt, &lastActiveAt, &logoutAt, &cooldown, &logoutType,
			&item.EffectiveDeviceLimit, &item.CreatedAt); err != nil {
			return nil, 0, err
		}
		item.State = staffDeviceState(item.Status, logoutType, cooldown, now)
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
