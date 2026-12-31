package device

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"goboard/internal/httpx"
)

// AdminDevice is a global device-list row for administrators. IP Online
// (AliveIP) comes from the node tracker; DeviceCount/EffectiveDeviceLimit are
// the panel-level v2_user_devices quota and must stay independent.
type AdminDevice struct {
	ID                   int64      `json:"id"`
	UserID               int64      `json:"user_id"`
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
	CooldownUntil        *time.Time `json:"cooldown_until"`
	EffectiveDeviceLimit int64      `json:"effective_device_limit"`
	DeviceCount          int64      `json:"device_count"`
	OnlineDevices        int        `json:"online_devices"`
	AliveIP              int        `json:"alive_ip"`
	CreatedAt            time.Time  `json:"created_at"`
}

// AdminDeviceFilter is the global device-management filter. User, Device and
// IP are independent contains filters; Query remains the legacy all-fields
// search. Status is active / idle / revoked.
type AdminDeviceFilter struct {
	Query  string
	User   string
	Device string
	IP     string
	Status string
}

// ListAll keeps the old all-fields search signature.
func (s *Service) ListAll(ctx context.Context, q string, page httpx.Page) ([]AdminDevice, int64, error) {
	return s.ListAllFiltered(ctx, AdminDeviceFilter{Query: q}, page)
}

// ListAllFiltered returns devices across all users, newest first.
func (s *Service) ListAllFiltered(ctx context.Context, f AdminDeviceFilter, page httpx.Page) ([]AdminDevice, int64, error) {
	where := "1=1"
	args := []any{}
	add := func(condition string, values ...any) {
		where += " AND " + condition
		args = append(args, values...)
	}
	like := func(value string) string { return "%" + escapeLike(strings.TrimSpace(value)) + "%" }
	if q := strings.TrimSpace(f.Query); q != "" {
		p := like(q)
		add("(u.email LIKE ? OR d.name LIKE ? OR d.device_id LIKE ? OR d.ip LIKE ?)", p, p, p, p)
	}
	if user := strings.TrimSpace(f.User); user != "" {
		add("u.email LIKE ?", like(user))
	}
	if dev := strings.TrimSpace(f.Device); dev != "" {
		p := like(dev)
		add("(d.name LIKE ? OR d.device_id LIKE ?)", p, p)
	}
	if ip := strings.TrimSpace(f.IP); ip != "" {
		add("d.ip LIKE ?", like(ip))
	}
	now := s.now().UTC()
	switch f.Status {
	case "":
	case "active":
		add(`(d.status IN (0, 1) OR (d.cooldown_until IS NOT NULL AND d.cooldown_until > ?))`, now)
	case "idle":
		add("d.status = 2 AND d.logout_type = 'idle'")
	case "revoked":
		add("d.status IN (2, 3, 4) AND (d.logout_type IS NULL OR d.logout_type <> 'idle')")
	default:
		return nil, 0, httpx.Invalid("设备状态不正确")
	}
	var total int64
	if err := s.store.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM v2_user_devices d JOIN user u ON u.id = d.user_id WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	queryArgs := append(append([]any{}, args...), page.Limit, page.Offset)
	rows, err := s.store.DB.QueryContext(ctx, `SELECT d.id, d.user_id, u.email, d.device_id, d.name, d.platform,
		d.ua, d.ip, d.source, d.status, d.login_at, d.last_active_at, d.logout_at, d.cooldown_until, d.logout_type,
		COALESCE(u.device_limit, p.device_limit, 0), d.created_at
		FROM v2_user_devices d JOIN user u ON u.id = d.user_id
		LEFT JOIN plan p ON p.id = u.plan_id
		WHERE `+where+` ORDER BY d.id DESC LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]AdminDevice, 0, page.Limit)
	for rows.Next() {
		var item AdminDevice
		var loginAt, lastActiveAt, logoutAt, cooldown sql.NullTime
		var logoutType sql.NullString
		if err := rows.Scan(&item.ID, &item.UserID, &item.UserEmail, &item.DeviceID, &item.Name, &item.Platform,
			&item.UA, &item.IP, &item.Source, &item.Status, &loginAt, &lastActiveAt, &logoutAt, &cooldown,
			&logoutType, &item.EffectiveDeviceLimit, &item.CreatedAt); err != nil {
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
		if cooldown.Valid {
			item.CooldownUntil = &cooldown.Time
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// KickDevice is the Admin row-ID entry point used by /admin/devices/:id/kick.
// The row's owner is resolved first; Kick then locks and verifies ownership.
func (s *Service) KickDevice(ctx context.Context, rowID int64) error {
	if s == nil || s.store == nil || rowID <= 0 {
		return httpx.ErrNotFound
	}
	var userID int64
	err := s.store.DB.QueryRowContext(ctx, `SELECT user_id FROM v2_user_devices WHERE id = ?`, rowID).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	return s.Kick(ctx, userID, rowID)
}
