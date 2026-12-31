package device

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	"goboard/internal/httpx"
	"goboard/internal/service"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// 设备状态与 youyiboard 保持兼容：1 在线、2 主动退出、3 被踢出、4 等待。
// 1.0.63+ 不再产生新的冷却；cooldown_until 只用于读取遗留行。
const (
	StatusOnline   = 1
	StatusLogout   = 2
	StatusKicked   = 3
	StatusWaiting  = 4
	logoutManual   = "manual"
	logoutAdmin    = "admin"
	logoutIdle     = "idle"
	maxDeviceIDLen = 191
)

// deviceIdleTimeout 是订阅设备没有活跃请求后释放名额的时长。节点仍在报告该用户
// 在线 IP 时不会释放（见 SweepIdle），避免正在使用 VPN、但客户端还没刷新订阅的设备
// 被误判为空闲。默认与旧面板 1.0.63+ 的 24 小时空闲窗口一致。
const defaultDeviceIdleTimeout = 24 * time.Hour

var deviceIdleTimeout = deviceIdleTimeoutFromEnv(os.Getenv("GOBOARD_DEVICE_IDLE_TTL"))

func deviceIdleTimeoutFromEnv(raw string) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultDeviceIdleTimeout
	}
	if d, err := time.ParseDuration(raw); err == nil && d > 0 {
		return d
	}
	if n, err := strconv.Atoi(raw); err == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	return defaultDeviceIdleTimeout
}

// Service 管理设备表和配额。并发登记在用户行 FOR UPDATE 下串行化。
type Service struct {
	store *store.Store
	now   func() time.Time
	// online 返回节点此刻仍在线的用户 IP 数；为 nil 时无法判断节点活跃。
	online func() map[int64]int
}

// New 创建设备服务。now 为 nil 时使用系统时间。
func New(s *store.Store) *Service { return &Service{store: s, now: time.Now} }

// SetOnlineCounter 注入节点在线 IP 计数，供空闲清理跳过仍有连接的用户。
func (s *Service) SetOnlineCounter(fn func() map[int64]int) {
	if s != nil {
		s.online = fn
	}
}

// Decision 是订阅接口的结果。Blocked 为 true 时调用方下发 8 条设备超限提示节点。
type Decision struct {
	Blocked bool
	Limit   int64
}

// Device 是管理端/用户端展示的设备行。
type Device struct {
	ID            int64      `json:"id"`
	UserID        int64      `json:"-"`
	DeviceID      string     `json:"device_id"`
	Name          string     `json:"name"`
	Platform      string     `json:"platform"`
	UA            string     `json:"ua"`
	IP            string     `json:"ip"`
	Source        string     `json:"source"`
	Status        int        `json:"status"`
	LoginAt       *time.Time `json:"login_at"`
	LastActiveAt  *time.Time `json:"last_active_at"`
	LogoutAt      *time.Time `json:"logout_at"`
	LogoutType    *string    `json:"logout_type"`
	CooldownUntil *time.Time `json:"cooldown_until"`
	Current       bool       `json:"current"`
	CreatedAt     time.Time  `json:"created_at"`
}

// List 返回用户的设备上限、在线数量与设备列表。
type List struct {
	Limit  int64    `json:"device_limit"`
	Active int64    `json:"active_devices"`
	Items  []Device `json:"items"`
}

// BindLogin 在登录后登记设备。登录始终成功；无论此处是否因为名额已满而跳过，
// 用户稍后拉订阅都会得到提示节点。
func (s *Service) BindLogin(ctx context.Context, userID, sessionID int64, client service.Client) error {
	if s == nil || s.store == nil || userID <= 0 {
		return nil
	}
	ident := identityFromClient(client)
	if ident.Browser && !ident.Explicit {
		return nil
	}
	if ident.ID == "" {
		return nil
	}
	return s.store.TxReadCommitted(ctx, func(tx *sql.Tx, _ *db.Queries) error {
		// 锁定用户，使同一用户的并发登记依次计算名额。
		if err := lockUser(ctx, tx, userID); err != nil {
			return err
		}
		limit, err := deviceLimit(ctx, tx, userID)
		if err != nil {
			return err
		}
		row, found, err := findDevice(ctx, tx, userID, ident.ID, true)
		if err != nil {
			return err
		}
		now := s.now().UTC().Truncate(time.Second)
		if found {
			// 在线设备直接刷新；历史退出/踢出设备仅在仍有名额时复活。
			if row.Status == StatusOnline {
				if err := touchDevice(ctx, tx, row.ID, now, ident, client, sessionID); err != nil {
					return err
				}
				return bindSession(ctx, tx, sessionID, row.ID, userID)
			}
			if limit > 0 {
				active, err := countActive(ctx, tx, userID, now)
				if err != nil {
					return err
				}
				if active >= limit {
					return nil
				}
			}
			if err := reviveDevice(ctx, tx, row.ID, now, ident, client, sessionID, logoutManual); err != nil {
				return err
			}
			return bindSession(ctx, tx, sessionID, row.ID, userID)
		}
		if limit > 0 {
			active, err := countActive(ctx, tx, userID, now)
			if err != nil {
				return err
			}
			if active >= limit {
				return nil
			}
		}
		id, err := insertDevice(ctx, tx, userID, sessionID, ident, client, now)
		if err != nil {
			return err
		}
		return bindSession(ctx, tx, sessionID, id, userID)
	})
}

// CheckSubscription 判断当前设备是否能拿到真实订阅。浏览器不登记设备。
// 因空闲超时或会话过期被释放的设备可以凭订阅令牌自动恢复；用户主动退出和管理员
// 踢出的设备仍必须重新登录。
func (s *Service) CheckSubscription(ctx context.Context, userID int64, ident Identity, ip, ua string) (Decision, error) {
	if s == nil || s.store == nil || userID <= 0 {
		return Decision{}, nil
	}
	// 纯浏览器（没有显式设备标识）不登记，避免用户被自己的设备管理页挡住。
	// App/Electron 等显式上报设备 ID 的请求即使 UA 像浏览器也按设备处理。
	if ident.Browser && !ident.Explicit {
		limit, err := s.limitFor(ctx, userID)
		return Decision{Blocked: true, Limit: limit}, err
	}
	if ident.ID == "" {
		return Decision{}, nil
	}
	var out Decision
	err := s.store.TxReadCommitted(ctx, func(tx *sql.Tx, _ *db.Queries) error {
		if err := lockUser(ctx, tx, userID); err != nil {
			return err
		}
		limit, err := deviceLimit(ctx, tx, userID)
		if err != nil {
			return err
		}
		out.Limit = limit
		row, found, err := findDevice(ctx, tx, userID, ident.ID, true)
		if err != nil {
			return err
		}
		now := s.now().UTC().Truncate(time.Second)
		if found {
			if row.Status != StatusOnline {
				// 空闲释放（含登录会话自然过期）的行不占用名额，名额仍够时恢复。
				// 主动退出和管理员踢出保留阻断，必须重新登录。
				if row.Status != StatusLogout || !row.LogoutType.Valid || row.LogoutType.String != logoutIdle {
					out.Blocked = true
					return nil
				}
				if limit > 0 {
					active, err := countActive(ctx, tx, userID, now)
					if err != nil {
						return err
					}
					if active >= limit {
						out.Blocked = true
						return nil
					}
				}
				if err := reviveDevice(ctx, tx, row.ID, now, ident, service.Client{UserAgent: ua, IP: ip}, 0, logoutIdle); err != nil {
					return err
				}
				return nil
			}
			// 心跳只刷新最近活跃，不创建/复活名额。
			if _, err := tx.ExecContext(ctx, `UPDATE v2_user_devices SET last_active_at = ? WHERE id = ?`, now, row.ID); err != nil {
				return err
			}
			return nil
		}
		if limit > 0 {
			active, err := countActive(ctx, tx, userID, now)
			if err != nil {
				return err
			}
			if active >= limit {
				out.Blocked = true
				return nil
			}
		}
		_, err = insertDevice(ctx, tx, userID, 0, ident, service.Client{UserAgent: ua, IP: ip}, now)
		return err
	})
	return out, err
}

// EffectiveLimit returns the quota used by enforcement: user override, then
// plan fallback, then 0 (unlimited). The raw user field is intentionally kept
// separately for admin editing and backwards-compatible API fields.
func (s *Service) EffectiveLimit(ctx context.Context, userID int64) (int64, error) {
	if s == nil || s.store == nil || userID <= 0 {
		return 0, nil
	}
	return s.limitFor(ctx, userID)
}

// EffectiveLimits resolves many users at once for list pages.
func (s *Service) EffectiveLimits(ctx context.Context, userIDs []int64) (map[int64]int64, error) {
	out := map[int64]int64{}
	if s == nil || s.store == nil || len(userIDs) == 0 {
		return out, nil
	}
	for start := 0; start < len(userIDs); start += 500 {
		end := min(start+500, len(userIDs))
		chunk := userIDs[start:end]
		placeholders := "?" + strings.Repeat(",?", len(chunk)-1)
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		rows, err := s.store.DB.QueryContext(ctx,
			`SELECT u.id, COALESCE(u.device_limit, p.device_limit, 0) FROM user u LEFT JOIN plan p ON p.id = u.plan_id WHERE u.id IN (`+placeholders+`)`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id, limit int64
			if err := rows.Scan(&id, &limit); err != nil {
				rows.Close()
				return nil, err
			}
			out[id] = limit
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// SlotCounts returns the number of occupied panel device slots for many users
// in one grouped query per chunk. It mirrors countActive: status 0/1 plus rows
// still inside a legacy cooldown window. It never touches node-level alive_ip.
func (s *Service) SlotCounts(ctx context.Context, userIDs []int64) (map[int64]int64, error) {
	out := map[int64]int64{}
	if s == nil || s.store == nil || len(userIDs) == 0 {
		return out, nil
	}
	now := s.now().UTC()
	for start := 0; start < len(userIDs); start += 500 {
		end := min(start+500, len(userIDs))
		chunk := userIDs[start:end]
		placeholders := "?" + strings.Repeat(",?", len(chunk)-1)
		args := make([]any, 0, len(chunk)+1)
		for _, id := range chunk {
			args = append(args, id)
		}
		args = append(args, now)
		rows, err := s.store.DB.QueryContext(ctx,
			`SELECT user_id, COUNT(*) FROM v2_user_devices WHERE user_id IN (`+placeholders+`) `+
				`AND (status IN (0, 1) OR (cooldown_until IS NOT NULL AND cooldown_until > ?)) GROUP BY user_id`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id, count int64
			if err := rows.Scan(&id, &count); err != nil {
				rows.Close()
				return nil, err
			}
			out[id] = count
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// DeviceCount returns the occupied panel slots for one user.
func (s *Service) DeviceCount(ctx context.Context, userID int64) (int64, error) {
	if s == nil || s.store == nil || userID <= 0 {
		return 0, nil
	}
	counts, err := s.SlotCounts(ctx, []int64{userID})
	if err != nil {
		return 0, err
	}
	return counts[userID], nil
}

func (s *Service) limitFor(ctx context.Context, userID int64) (int64, error) {
	var limit sql.NullInt64
	err := s.store.DB.QueryRowContext(ctx,
		`SELECT COALESCE(u.device_limit, p.device_limit, 0) FROM user u LEFT JOIN plan p ON p.id = u.plan_id WHERE u.id = ?`, userID).Scan(&limit)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, httpx.ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if limit.Valid {
		return limit.Int64, nil
	}
	return 0, nil
}

func identityFromClient(c service.Client) Identity {
	if c.DeviceID == "" {
		ident := Resolve(c.IP, c.UserAgent, "", c.DeviceName, c.DevicePlatform)
		ident.Explicit = c.DeviceExplicit
		ident.Browser = c.DeviceBrowser
		return ident
	}
	return Identity{ID: c.DeviceID, Name: c.DeviceName, Platform: c.DevicePlatform, Explicit: c.DeviceExplicit, Browser: c.DeviceBrowser}
}

func lockUser(ctx context.Context, tx *sql.Tx, userID int64) error {
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM user WHERE id = ? FOR UPDATE`, userID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.ErrNotFound
	}
	return err
}

func deviceLimit(ctx context.Context, tx *sql.Tx, userID int64) (int64, error) {
	var limit sql.NullInt64
	err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(u.device_limit, p.device_limit, 0) FROM user u LEFT JOIN plan p ON p.id = u.plan_id WHERE u.id = ?`, userID).Scan(&limit)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, httpx.ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if limit.Valid {
		return limit.Int64, nil
	}
	return 0, nil
}

func countActive(ctx context.Context, tx *sql.Tx, userID int64, now time.Time) (int64, error) {
	var n int64
	err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM v2_user_devices WHERE user_id = ? AND (status IN (0, 1) OR (cooldown_until IS NOT NULL AND cooldown_until > ?))`,
		userID, now).Scan(&n)
	return n, err
}

type deviceRow struct {
	ID            int64
	UserID        int64
	Name          string
	Platform      string
	Status        int
	SessionID     sql.NullInt64
	CooldownUntil sql.NullTime
	LogoutAt      sql.NullTime
	LogoutType    sql.NullString
	LoginAt       sql.NullTime
	LastActiveAt  sql.NullTime
}

func findDevice(ctx context.Context, tx *sql.Tx, userID int64, deviceID string, forUpdate bool) (deviceRow, bool, error) {
	q := `SELECT id, user_id, name, platform, status, session_id, cooldown_until, logout_at, logout_type, login_at, last_active_at
	      FROM v2_user_devices WHERE user_id = ? AND device_id = ?`
	if forUpdate {
		q += ` FOR UPDATE`
	}
	var d deviceRow
	err := tx.QueryRowContext(ctx, q, userID, deviceID).Scan(&d.ID, &d.UserID, &d.Name, &d.Platform, &d.Status,
		&d.SessionID, &d.CooldownUntil, &d.LogoutAt, &d.LogoutType, &d.LoginAt, &d.LastActiveAt)
	if errors.Is(err, sql.ErrNoRows) {
		return deviceRow{}, false, nil
	}
	if err != nil {
		return deviceRow{}, false, err
	}
	return d, true, nil
}

func insertDevice(ctx context.Context, tx *sql.Tx, userID, sessionID int64, ident Identity, client service.Client, now time.Time) (int64, error) {
	source := "subscription"
	if sessionID > 0 {
		source = "login"
	}
	res, err := tx.ExecContext(ctx,
		`INSERT INTO v2_user_devices (user_id, device_id, session_id, name, platform, ua, ip, source, status, login_at, last_active_at)
		 VALUES (?, ?, NULLIF(?, 0), ?, ?, ?, ?, ?, 1, ?, ?)`,
		userID, truncate(ident.ID, maxDeviceIDLen), sessionID, truncate(ident.Name, 100), truncate(ident.Platform, 32),
		truncateString(client.UserAgent, 255), truncateString(client.IP, 64), source, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func touchDevice(ctx context.Context, tx *sql.Tx, id int64, now time.Time, ident Identity, client service.Client, sessionID int64) error {
	_, err := tx.ExecContext(ctx,
		`UPDATE v2_user_devices SET name = ?, platform = ?, ua = ?, ip = ?, last_active_at = ?,
		 session_id = CASE WHEN ? > 0 THEN ? ELSE session_id END, cooldown_until = NULL, updated_at = ?
		 WHERE id = ?`,
		truncate(ident.Name, 100), truncate(ident.Platform, 32), truncateString(client.UserAgent, 255),
		truncateString(client.IP, 64), now, sessionID, sessionID, now, id)
	return err
}

func reviveDevice(ctx context.Context, tx *sql.Tx, id int64, now time.Time, ident Identity, client service.Client, sessionID int64, _ string) error {
	_, err := tx.ExecContext(ctx,
		`UPDATE v2_user_devices SET status = 1, session_id = NULLIF(?, 0), name = ?, platform = ?, ua = ?, ip = ?,
		 login_at = ?, last_active_at = ?, logout_at = NULL, logout_type = NULL, cooldown_until = NULL, updated_at = ?
		 WHERE id = ?`,
		sessionID, truncate(ident.Name, 100), truncate(ident.Platform, 32), truncateString(client.UserAgent, 255),
		truncateString(client.IP, 64), now, now, now, id)
	return err
}

func bindSession(ctx context.Context, tx *sql.Tx, sessionID, deviceRowID, userID int64) error {
	if sessionID <= 0 {
		return nil
	}
	_, err := tx.ExecContext(ctx,
		`INSERT INTO v2_user_device_sessions (session_id, device_row_id, user_id) VALUES (?, ?, ?)
		 ON DUPLICATE KEY UPDATE device_row_id = VALUES(device_row_id), user_id = VALUES(user_id)`,
		sessionID, deviceRowID, userID)
	return err
}

// List 列出用户的设备。current 是当前请求的设备 ID，供 UI 标记“本机”。
func (s *Service) List(ctx context.Context, userID int64, current string) (List, error) {
	out := List{Items: []Device{}}
	if err := s.store.DB.QueryRowContext(ctx,
		`SELECT COALESCE(u.device_limit, p.device_limit, 0) FROM user u LEFT JOIN plan p ON p.id = u.plan_id WHERE u.id = ?`, userID).
		Scan(&out.Limit); errors.Is(err, sql.ErrNoRows) {
		return out, httpx.ErrNotFound
	} else if err != nil {
		return out, err
	}
	if err := s.store.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM v2_user_devices WHERE user_id = ? AND (status IN (0, 1) OR (cooldown_until IS NOT NULL AND cooldown_until > ?))`,
		userID, s.now().UTC()).Scan(&out.Active); err != nil {
		return out, err
	}
	rows, err := s.store.DB.QueryContext(ctx,
		`SELECT id, user_id, device_id, name, platform, ua, ip, source, status, login_at, last_active_at, logout_at, logout_type, cooldown_until, created_at
		 FROM v2_user_devices WHERE user_id = ? ORDER BY (status = 1) DESC, last_active_at DESC, id DESC`, userID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var d Device
		var login, last, logout, cooldown sql.NullTime
		var logoutType sql.NullString
		if err := rows.Scan(&d.ID, &d.UserID, &d.DeviceID, &d.Name, &d.Platform, &d.UA, &d.IP, &d.Source, &d.Status,
			&login, &last, &logout, &logoutType, &cooldown, &d.CreatedAt); err != nil {
			return out, err
		}
		if login.Valid {
			d.LoginAt = &login.Time
		}
		if last.Valid {
			d.LastActiveAt = &last.Time
		}
		if logout.Valid {
			d.LogoutAt = &logout.Time
		}
		if logoutType.Valid {
			d.LogoutType = &logoutType.String
		}
		if cooldown.Valid {
			d.CooldownUntil = &cooldown.Time
		}
		d.Current = current != "" && d.DeviceID == current
		out.Items = append(out.Items, d)
	}
	return out, rows.Err()
}

// Remove 让用户自己踢出设备（status=2），清除 cooldown 并注销该设备全部会话。
func (s *Service) Remove(ctx context.Context, userID, deviceRowID int64) error {
	return s.close(ctx, userID, deviceRowID, StatusLogout, logoutManual)
}

// Kick 是管理员踢出设备（status=3），规则同用户操作：名额立即释放，无冷却。
func (s *Service) Kick(ctx context.Context, userID, deviceRowID int64) error {
	return s.close(ctx, userID, deviceRowID, StatusKicked, logoutAdmin)
}

func (s *Service) close(ctx context.Context, userID, deviceRowID int64, status int, logoutType string) error {
	if deviceRowID <= 0 {
		return httpx.ErrNotFound
	}
	return s.store.TxReadCommitted(ctx, func(tx *sql.Tx, _ *db.Queries) error {
		return s.closeTx(ctx, tx, userID, deviceRowID, status, logoutType)
	})
}

// closeTx performs the device close inside an existing transaction. The
// device row is locked and must still belong to userID.
func (s *Service) closeTx(ctx context.Context, tx *sql.Tx, userID, deviceRowID int64, status int, logoutType string) error {
	var rowUser int64
	var deviceID string
	var sessionID sql.NullInt64
	err := tx.QueryRowContext(ctx,
		`SELECT user_id, device_id, session_id FROM v2_user_devices WHERE id = ? AND user_id = ? FOR UPDATE`,
		deviceRowID, userID).Scan(&rowUser, &deviceID, &sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	now := s.now().UTC().Truncate(time.Second)
	if _, err := tx.ExecContext(ctx,
		`UPDATE v2_user_devices SET status = ?, session_id = NULL, logout_at = ?, logout_type = ?,
		 cooldown_until = NULL, updated_at = ? WHERE id = ?`,
		status, now, logoutType, now, deviceRowID); err != nil {
		return err
	}
	return dropDeviceSessions(ctx, tx, deviceRowID, userID, sessionID)
}

// KickUser 是管理员清空一个用户全部设备的入口。它会注销设备绑定的全部会话。
func (s *Service) KickUser(ctx context.Context, userID int64) (int64, error) {
	if s == nil || s.store == nil || userID <= 0 {
		return 0, nil
	}
	var n int64
	err := s.store.TxReadCommitted(ctx, func(tx *sql.Tx, _ *db.Queries) error {
		rows, err := tx.QueryContext(ctx, `SELECT id, session_id FROM v2_user_devices WHERE user_id = ? AND status IN (0,1,2,4) FOR UPDATE`, userID)
		if err != nil {
			return err
		}
		type row struct {
			id      int64
			session sql.NullInt64
		}
		var list []row
		for rows.Next() {
			var r row
			if err := rows.Scan(&r.id, &r.session); err != nil {
				rows.Close()
				return err
			}
			list = append(list, r)
		}
		if err := rows.Close(); err != nil {
			return err
		}
		now := s.now().UTC().Truncate(time.Second)
		for _, r := range list {
			if _, err := tx.ExecContext(ctx, `UPDATE v2_user_devices SET status = ?, session_id = NULL, logout_at = ?, logout_type = ?, cooldown_until = NULL, updated_at = ? WHERE id = ?`, StatusKicked, now, logoutAdmin, now, r.id); err != nil {
				return err
			}
			if err := dropDeviceSessions(ctx, tx, r.id, userID, r.session); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}

// ReleaseSession 在会话注销后释放对应设备的在线名额。没有设备映射时什么也不做。
func (s *Service) ReleaseSession(ctx context.Context, sessionID int64) error {
	if s == nil || sessionID <= 0 {
		return nil
	}
	return s.store.TxReadCommitted(ctx, func(tx *sql.Tx, _ *db.Queries) error {
		var rowID, userID int64
		err := tx.QueryRowContext(ctx, `SELECT device_row_id, user_id FROM v2_user_device_sessions WHERE session_id = ?`, sessionID).
			Scan(&rowID, &userID)
		if errors.Is(err, sql.ErrNoRows) {
			// 兼容旧行：session_id 在设备表上。
			err = tx.QueryRowContext(ctx, `SELECT id, user_id FROM v2_user_devices WHERE session_id = ? FOR UPDATE`, sessionID).Scan(&rowID, &userID)
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}
			if err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		var currentSession sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT session_id FROM v2_user_devices WHERE id = ? FOR UPDATE`, rowID).Scan(&currentSession); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}
			return err
		}
		now := s.now().UTC().Truncate(time.Second)
		if _, err := tx.ExecContext(ctx,
			`UPDATE v2_user_devices SET status = ?, session_id = NULL, logout_at = ?, logout_type = ?,
			 cooldown_until = NULL, updated_at = ? WHERE id = ?`,
			StatusLogout, now, logoutIdle, now, rowID); err != nil {
			return err
		}
		return dropDeviceSessions(ctx, tx, rowID, userID, currentSession)
	})
}

// ReleaseOtherSessions 在用户/管理员注销其它会话后释放对应设备；没有绑定会话的
// 订阅设备不会被动到。
func (s *Service) ReleaseOtherSessions(ctx context.Context, userID, currentSessionID int64) error {
	if s == nil || s.store == nil || userID <= 0 {
		return nil
	}
	return s.store.TxReadCommitted(ctx, func(tx *sql.Tx, _ *db.Queries) error {
		rows, err := tx.QueryContext(ctx, `SELECT id, session_id FROM v2_user_devices
			WHERE user_id = ? AND status IN (0,1,2,4) AND session_id IS NOT NULL AND session_id <> ? FOR UPDATE`, userID, currentSessionID)
		if err != nil {
			return err
		}
		type item struct {
			id      int64
			session sql.NullInt64
		}
		var items []item
		for rows.Next() {
			var it item
			if err := rows.Scan(&it.id, &it.session); err != nil {
				rows.Close()
				return err
			}
			items = append(items, it)
		}
		if err := rows.Close(); err != nil {
			return err
		}
		now := s.now().UTC().Truncate(time.Second)
		for _, it := range items {
			if _, err := tx.ExecContext(ctx, `UPDATE v2_user_devices SET status = ?, session_id = NULL, logout_at = ?, logout_type = ?, cooldown_until = NULL, updated_at = ? WHERE id = ?`,
				StatusLogout, now, logoutIdle, now, it.id); err != nil {
				return err
			}
			if err := dropDeviceSessions(ctx, tx, it.id, userID, it.session); err != nil {
				return err
			}
		}
		return nil
	})
}

// ReleaseUser 在改密/管理员清空会话后释放用户全部设备。
func (s *Service) ReleaseUser(ctx context.Context, userID int64) error {
	if s == nil || s.store == nil || userID <= 0 {
		return nil
	}
	return s.store.TxReadCommitted(ctx, func(tx *sql.Tx, _ *db.Queries) error {
		rows, err := tx.QueryContext(ctx, `SELECT id, session_id FROM v2_user_devices WHERE user_id = ? AND status IN (0,1,2,4) FOR UPDATE`, userID)
		if err != nil {
			return err
		}
		type item struct {
			id        int64
			sessionID sql.NullInt64
		}
		var items []item
		for rows.Next() {
			var it item
			if err := rows.Scan(&it.id, &it.sessionID); err != nil {
				rows.Close()
				return err
			}
			items = append(items, it)
		}
		if err := rows.Close(); err != nil {
			return err
		}
		now := s.now().UTC().Truncate(time.Second)
		for _, it := range items {
			if _, err := tx.ExecContext(ctx,
				`UPDATE v2_user_devices SET status = ?, session_id = NULL, logout_at = ?, logout_type = ?,
				 cooldown_until = NULL, updated_at = ? WHERE id = ?`,
				StatusLogout, now, logoutIdle, now, it.id); err != nil {
				return err
			}
			if err := dropDeviceSessions(ctx, tx, it.id, userID, it.sessionID); err != nil {
				return err
			}
		}
		return nil
	})
}

func dropDeviceSessions(ctx context.Context, tx *sql.Tx, deviceRowID, userID int64, extra sql.NullInt64) error {
	rows, err := tx.QueryContext(ctx, `SELECT session_id FROM v2_user_device_sessions WHERE device_row_id = ?`, deviceRowID)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if extra.Valid {
		ids = append(ids, extra.Int64)
	}
	seen := map[int64]bool{}
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		if _, err := tx.ExecContext(ctx, `DELETE FROM session WHERE id = ? AND user_id = ?`, id, userID); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM v2_user_device_sessions WHERE device_row_id = ?`, deviceRowID)
	return err
}

func truncateString(s string, n int) string {
	if n <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// Ensure compile-time interface compatibility with service.DeviceRegistrar is checked in api wiring.
var _ service.DeviceRegistrar = (*Service)(nil)

// ListForStaff 是 2C 员工端设备管理的基础方法：员工只能查看 invite 到自己名下的
// 客户设备（user.inviter_id = staffID）。API 层接入 Staff 鉴权后直接调用。
func (s *Service) ListForStaff(ctx context.Context, staffID, userID int64, current string) (List, error) {
	if staffID <= 0 || userID <= 0 {
		return List{Items: []Device{}}, httpx.ErrNotFound
	}
	ok, err := s.managedBy(ctx, staffID, userID)
	if err != nil || !ok {
		return List{Items: []Device{}}, httpx.ErrNotFound
	}
	return s.List(ctx, userID, current)
}

// KickForStaff 是 2C 员工端踢出客户设备的基础方法，同样使用硬条件校验邀请关系。
func (s *Service) KickForStaff(ctx context.Context, staffID, userID, rowID int64) error {
	if staffID <= 0 || userID <= 0 {
		return httpx.ErrNotFound
	}
	ok, err := s.managedBy(ctx, staffID, userID)
	if err != nil {
		return err
	}
	if !ok {
		return httpx.ErrNotFound
	}
	return s.Kick(ctx, userID, rowID)
}

// KickForStaffDevice kicks a device row only when the owning user is in the
// staff's own scope. The ownership predicate is evaluated in the same
// transaction as the status update so a foreign or admin device cannot be
// changed by guessing its row ID.
func (s *Service) KickForStaffDevice(ctx context.Context, staffID, rowID int64) error {
	if staffID <= 0 || rowID <= 0 {
		return httpx.ErrNotFound
	}
	return s.store.TxReadCommitted(ctx, func(tx *sql.Tx, _ *db.Queries) error {
		var userID int64
		err := tx.QueryRowContext(ctx, `
			SELECT d.user_id FROM v2_user_devices d JOIN user u ON u.id = d.user_id
			WHERE d.id = ? AND u.inviter_id = ? AND u.is_admin = FALSE AND u.is_staff = FALSE
			FOR UPDATE`, rowID, staffID).Scan(&userID)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.ErrNotFound
		}
		if err != nil {
			return err
		}
		return s.closeTx(ctx, tx, userID, rowID, StatusKicked, logoutAdmin)
	})
}

func (s *Service) managedBy(ctx context.Context, staffID, userID int64) (bool, error) {
	if staffID <= 0 {
		return false, nil
	}
	var inviter sql.NullInt64
	var isAdmin, isStaff bool
	err := s.store.DB.QueryRowContext(ctx, `SELECT inviter_id, is_admin, is_staff FROM user WHERE id = ?`, userID).Scan(&inviter, &isAdmin, &isStaff)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if isAdmin || isStaff {
		return false, nil
	}
	return inviter.Valid && inviter.Int64 == staffID, nil
}

// SweepIdle 释放长时间没有订阅请求的订阅设备。节点仍有该用户在线 IP 时保留，
// 因为客户端只需要偶尔刷新订阅，连接中的流量不会经过面板 API。更新带条件，
// 与刚到达的订阅请求竞争时不会把刚刷新过的设备关掉。
func (s *Service) SweepIdle(ctx context.Context) error {
	if s == nil || s.store == nil {
		return nil
	}
	cutoff := s.now().UTC().Add(-deviceIdleTimeout).Truncate(time.Second)
	rows, err := s.store.DB.QueryContext(ctx, `SELECT id, user_id FROM v2_user_devices
		WHERE status IN (0, 1) AND session_id IS NULL
		  AND COALESCE(last_active_at, created_at) <= ?
		ORDER BY id LIMIT 10000`, cutoff)
	if err != nil {
		return err
	}
	var online map[int64]int
	if s.online != nil {
		online = s.online()
	}
	var ids []int64
	for rows.Next() {
		var id, userID int64
		if err := rows.Scan(&id, &userID); err != nil {
			rows.Close()
			return err
		}
		if online[userID] > 0 {
			continue
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	now := s.now().UTC().Truncate(time.Second)
	for _, id := range ids {
		if _, err := s.store.DB.ExecContext(ctx, `UPDATE v2_user_devices SET status = ?, session_id = NULL,
			logout_at = ?, logout_type = ?, cooldown_until = NULL, updated_at = ?
			WHERE id = ? AND status IN (0, 1) AND session_id IS NULL
			  AND COALESCE(last_active_at, created_at) <= ?`,
			StatusLogout, now, logoutIdle, now, id, cutoff); err != nil {
			return err
		}
	}
	return nil
}

// SweepExpiredSessions 释放登录会话已自然过期的设备。订阅设备（没有 session_id）
// 不会被清理；用户主动退出和踢出设备已经由会话/设备接口即时处理。
func (s *Service) SweepExpiredSessions(ctx context.Context) error {
	if s == nil || s.store == nil {
		return nil
	}
	return s.store.TxReadCommitted(ctx, func(tx *sql.Tx, _ *db.Queries) error {
		rows, err := tx.QueryContext(ctx, `SELECT d.id FROM v2_user_devices d
			WHERE d.status IN (0, 1) AND d.session_id IS NOT NULL
			  AND NOT EXISTS (SELECT 1 FROM session s
			                  WHERE s.id = d.session_id AND s.user_id = d.user_id AND s.expires_at > ?)
			FOR UPDATE`, s.now().UTC().Truncate(time.Second))
		if err != nil {
			return err
		}
		var ids []int64
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
		now := s.now().UTC().Truncate(time.Second)
		for _, id := range ids {
			if _, err := tx.ExecContext(ctx, `UPDATE v2_user_devices SET status = ?, session_id = NULL,
				logout_at = ?, logout_type = ?, cooldown_until = NULL, updated_at = ? WHERE id = ?`,
				StatusLogout, now, logoutIdle, now, id); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM v2_user_device_sessions WHERE device_row_id = ?`, id); err != nil {
				return err
			}
		}
		return nil
	})
}
