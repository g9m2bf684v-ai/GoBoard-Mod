package service

import (
	"cmp"
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"goboard/internal/httpx"
	"goboard/internal/store/db"
)

// ErrStaffSubscribeBlocked 是开启“只允许使用客户端”后，员工端获取订阅链接的固定错误。
var ErrStaffSubscribeBlocked = httpx.New(http.StatusForbidden, "staff_subscribe_blocked",
	"已开启“只允许使用客户端”，员工后台禁止获取订阅链接")

// StaffClientFilter is the staff portal client filter. Empty Status means all.
type StaffClientFilter struct {
	Query  string
	Status string
	PlanID *int64
}

// StaffClientDetail adds account/contact data that is shown in the client
// detail modal. It never includes the password hash or internal admin fields.
type StaffClientDetail struct {
	db.StaffClient
	Remarks      string     `json:"remarks"`
	CreatedAt    time.Time  `json:"created_at"`
	LastOnlineAt *time.Time `json:"last_online_at"`
	// SubscribeURL 在开启“只允许使用客户端”时为空，并且不输出到 JSON。
	SubscribeURL string `json:"subscribe_url,omitempty"`
}

// StaffDashboardStats is the dashboard aggregate for one staff member.
type StaffDashboardStats struct {
	TotalClients   int64 `json:"total_clients"`
	NewToday       int64 `json:"new_today"`
	NewThisMonth   int64 `json:"new_this_month"`
	ActiveClients  int64 `json:"active_clients"`
	MonthRevenue   int64 `json:"month_revenue"`
	TotalRevenue   int64 `json:"total_revenue"`
	PendingOrders  int64 `json:"pending_orders"`
	WaitingTickets int64 `json:"waiting_tickets"`
}

// StaffClientList returns only clients whose inviter_id is the authenticated
// staff member. The SQL condition also excludes administrator and staff users.
// staffID == 0 is the Admin full-scope view across all customers.
func (a *Accounts) StaffClientList(ctx context.Context, staffID int64, filter StaffClientFilter, page httpx.Page) ([]db.StaffClient, int64, error) {
	if staffID < 0 {
		return []db.StaffClient{}, 0, nil
	}
	filter.Query = strings.TrimSpace(filter.Query)
	switch filter.Status {
	case "", "active", "expired", "traffic", "banned":
	default:
		return nil, 0, httpx.Invalid("客户状态不正确")
	}
	if filter.PlanID != nil && *filter.PlanID <= 0 {
		return nil, 0, httpx.Invalid("套餐不正确")
	}
	return a.store.ListStaffClientsFiltered(ctx, staffID, db.StaffClientFilter{
		Query: filter.Query, Status: filter.Status, PlanID: filter.PlanID,
	}, page.Limit, page.Offset)
}

// StaffClientDetail loads one managed client by public ID. A client outside the
// staff scope is indistinguishable from a missing client.
func (a *Accounts) StaffClientDetail(ctx context.Context, staffID, pubid int64) (*StaffClientDetail, error) {
	if staffID < 0 || pubid <= 0 {
		return nil, httpx.ErrNotFound
	}
	userID, err := a.ResolveUserID(ctx, pubid)
	if err != nil {
		return nil, httpx.ErrNotFound
	}
	var out StaffClientDetail
	var expired, lastOnline sql.NullTime
	var planID sql.NullInt64
	where := `u.id = ? AND u.is_admin = FALSE AND u.is_staff = FALSE`
	args := []any{userID}
	if staffID > 0 {
		where = `u.id = ? AND u.inviter_id = ? AND u.is_admin = FALSE AND u.is_staff = FALSE`
		args = []any{userID, staffID}
	}
	err = a.store.DB.QueryRowContext(ctx, `
		SELECT u.id, u.pubid, u.email, COALESCE(p.name, ''), u.banned, u.expired_at,
		       (SELECT COUNT(*) FROM v2_user_devices d WHERE d.user_id = u.id AND
		          (d.status IN (0,1) OR (d.cooldown_until IS NOT NULL AND d.cooldown_until > UTC_TIMESTAMP()))),
		       u.plan_id, u.upload, u.download, u.traffic_limit, COALESCE(u.device_limit, p.device_limit, 0),
		       u.remarks, u.created_at, u.last_online_at, u.subscribe_token
		FROM user u LEFT JOIN plan p ON p.id = u.plan_id
		WHERE `+where, args...).Scan(
		&out.UserID, &out.ID, &out.Email, &out.DisplayName, &out.Banned, &expired, &out.ActiveDevices,
		&planID, &out.Upload, &out.Download, &out.TrafficLimit, &out.EffectiveDeviceLimit,
		&out.Remarks, &out.CreatedAt, &lastOnline, &out.SubscribeURL)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, httpx.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if expired.Valid {
		t := expired.Time
		out.ExpiredAt = &t
	}
	if planID.Valid {
		v := planID.Int64
		out.PlanID = &v
	}
	if lastOnline.Valid {
		t := lastOnline.Time
		out.LastOnlineAt = &t
	}
	// The detail query already counts occupied slots; expose the standard alias.
	out.DeviceCount = out.ActiveDevices
	out.Status = db.StaffClientStatus(out.Banned, out.ExpiredAt, out.TrafficLimit, out.Upload, out.Download, time.Now().UTC())
	if a.settings != nil {
		settings := a.settings.Get()
		out.SubscribeURL = cmp.Or(settings.SubscribeURL(out.SubscribeURL), settings.SubscribePath(out.SubscribeURL))
		// 开启“只允许使用客户端”后，员工端不能再获得订阅链接；管理员全范围视图不受影响。
		if staffID > 0 && settings.Client.ClientOnlyMode {
			out.SubscribeURL = ""
		}
	} else {
		// 没有设置时无法把令牌转换成链接，也不能把数据库里的原始令牌返回给员工。
		out.SubscribeURL = ""
	}
	return &out, nil
}

// StaffClientSubscribeURL 返回员工名下客户的订阅链接。
// 开启“只允许使用客户端”时固定返回 403，避免员工绕过列表和详情直接取链接。
func (a *Accounts) StaffClientSubscribeURL(ctx context.Context, staffID, pubid int64) (string, error) {
	if staffID <= 0 {
		return "", httpx.ErrUnauthorized
	}
	if a.settings != nil && a.settings.Get().Client.ClientOnlyMode {
		return "", ErrStaffSubscribeBlocked
	}
	detail, err := a.StaffClientDetail(ctx, staffID, pubid)
	if err != nil {
		return "", err
	}
	if detail.SubscribeURL == "" {
		return "", httpx.ErrNotFound
	}
	return detail.SubscribeURL, nil
}

func staffScopeSQL(staffID int64) string {
	if staffID > 0 {
		return ` AND inviter_id = ?`
	}
	return ""
}

func staffScopeArgs(staffID int64) []any {
	if staffID > 0 {
		return []any{staffID}
	}
	return nil
}

func (a *Accounts) lockStaffClient(ctx context.Context, tx *sql.Tx, q *db.Queries, operator Actor, staffID, userID int64) error {
	// Zero is the Admin full-scope sentinel; Staff callers must be the owner
	// of the target customer or the write is rejected as not found below.
	if staffID > 0 && operator.UserID != staffID {
		return httpx.ErrUnauthorized
	}
	if err := operator.confirm(ctx, q); err != nil {
		return err
	}
	var inviter sql.NullInt64
	var isAdmin, isStaff bool
	err := tx.QueryRowContext(ctx, `SELECT inviter_id, is_admin, is_staff FROM user WHERE id = ? FOR UPDATE`, userID).
		Scan(&inviter, &isAdmin, &isStaff)
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if isAdmin || isStaff || (staffID > 0 && (!inviter.Valid || inviter.Int64 != staffID)) {
		return httpx.ErrNotFound
	}
	return nil
}

// StaffClientSetBanned locks or unlocks a managed client. Banning revokes all
// user sessions and one-time credentials; it never touches staff/admin sessions.
func (a *Accounts) StaffClientSetBanned(ctx context.Context, operator Actor, staffID, userID int64, banned bool) error {
	err := a.store.Tx(ctx, func(tx *sql.Tx, q *db.Queries) error {
		if err := a.lockStaffClient(ctx, tx, q, operator, staffID, userID); err != nil {
			return err
		}
		if banned {
			if err := q.DeleteUserSessions(ctx, userID); err != nil {
				return err
			}
			if err := discardCredentials(ctx, q, userID); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `UPDATE user SET banned = ?, version = version + 1
			WHERE id = ? AND is_admin = FALSE AND is_staff = FALSE`+staffScopeSQL(staffID),
			append([]any{banned, userID}, staffScopeArgs(staffID)...)...)
		return err
	})
	if err == nil && banned {
		a.releaseUserDevices(ctx, userID)
	}
	return err
}

// StaffClientSetNotes updates only the client note field.
func (a *Accounts) StaffClientSetNotes(ctx context.Context, operator Actor, staffID, userID int64, remarks string) error {
	if err := normalizeText("备注", &remarks, 500); err != nil {
		return err
	}
	return a.store.Tx(ctx, func(tx *sql.Tx, q *db.Queries) error {
		if err := a.lockStaffClient(ctx, tx, q, operator, staffID, userID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE user SET remarks = ?, version = version + 1
			WHERE id = ? AND is_admin = FALSE AND is_staff = FALSE`+staffScopeSQL(staffID),
			append([]any{remarks, userID}, staffScopeArgs(staffID)...)...)
		return err
	})
}

// StaffClientResetPassword replaces a managed client's password with a generated
// value, revokes all sessions and returns the one-time plaintext for display.
func (a *Accounts) StaffClientResetPassword(ctx context.Context, operator Actor, staffID, userID int64) (string, error) {
	password := rand.Text()
	hash, err := a.hash(ctx, password)
	if err != nil {
		return "", err
	}
	if err := a.store.Tx(ctx, func(tx *sql.Tx, q *db.Queries) error {
		if err := a.lockStaffClient(ctx, tx, q, operator, staffID, userID); err != nil {
			return err
		}
		return setPassword(ctx, q, userID, hash)
	}); err != nil {
		return "", err
	}
	a.releaseUserDevices(ctx, userID)
	return password, nil
}

// StaffClientResetSubscription replaces the client UUID and subscription token
// and unbinds Telegram so an old binding cannot fetch the new token.
func (a *Accounts) StaffClientResetSubscription(ctx context.Context, operator Actor, staffID, userID int64) (string, error) {
	token := newSubscribeToken()
	err := a.store.Tx(ctx, func(tx *sql.Tx, q *db.Queries) error {
		if err := a.lockStaffClient(ctx, tx, q, operator, staffID, userID); err != nil {
			return err
		}
		if err := affected(q.UpdateCredentials(ctx, db.UpdateCredentialsParams{
			Uuid: uuid.NewString(), SubscribeToken: token, ID: userID,
		})); err != nil {
			return err
		}
		return unbindTelegram(ctx, q, userID)
	})
	if err != nil {
		return "", err
	}
	// New UUID/subscription token invalidates old clients; release their slots immediately.
	a.releaseUserDevices(ctx, userID)
	return token, nil
}

// StaffDashboard aggregates the staff member's client, revenue and workload
// numbers in a few bounded SQL queries. staffID == 0 means the Admin
// full-scope view across every customer.
func (a *Accounts) StaffDashboard(ctx context.Context, staffID int64, now time.Time) (StaffDashboardStats, error) {
	var out StaffDashboardStats
	if staffID < 0 {
		return out, nil
	}
	loc := now.Location()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
	scope := func(alias string) (string, []any) {
		prefix := ""
		if alias != "" {
			prefix = alias + "."
		}
		clause := prefix + "is_admin = FALSE AND " + prefix + "is_staff = FALSE"
		if staffID > 0 {
			return prefix + "inviter_id = ? AND " + clause, []any{staffID}
		}
		return clause, nil
	}
	usersSQL, usersArgs := scope("")
	if err := a.store.DB.QueryRowContext(ctx, `
		SELECT COUNT(*),
		       COALESCE(SUM(CASE WHEN created_at >= ? THEN 1 ELSE 0 END), 0),
		       COALESCE(SUM(CASE WHEN created_at >= ? THEN 1 ELSE 0 END), 0),
		       COALESCE(SUM(CASE WHEN NOT banned AND plan_id IS NOT NULL
		           AND (expired_at IS NULL OR expired_at > ?)
		           AND (traffic_limit = 0 OR upload + download < traffic_limit) THEN 1 ELSE 0 END), 0)
		FROM user WHERE `+usersSQL,
		append([]any{day, month, now}, usersArgs...)...).Scan(&out.TotalClients, &out.NewToday, &out.NewThisMonth, &out.ActiveClients); err != nil {
		return out, err
	}
	orderSQL, orderArgs := scope("u")
	if err := a.store.DB.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(CASE WHEN o.paid_at IS NOT NULL THEN o.total_amount + o.handling_amount ELSE 0 END), 0),
		       COALESCE(SUM(CASE WHEN o.paid_at IS NOT NULL AND o.paid_at >= ? THEN o.total_amount + o.handling_amount ELSE 0 END), 0)
		FROM orders o JOIN user u ON u.id = o.user_id
		WHERE `+orderSQL+`
		  AND o.status IN ('processing', 'completed', 'surplused')`,
		append([]any{month}, orderArgs...)...).Scan(&out.TotalRevenue, &out.MonthRevenue); err != nil {
		return out, err
	}
	if err := a.store.DB.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM orders o JOIN user u ON u.id = o.user_id
		WHERE `+orderSQL+` AND o.status = 'pending'`, orderArgs...).Scan(&out.PendingOrders); err != nil {
		return out, err
	}
	if err := a.store.DB.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM ticket t JOIN user u ON u.id = t.user_id
		WHERE `+orderSQL+`
		  AND t.status = 'open' AND t.reply_status = 'waiting'`, orderArgs...).Scan(&out.WaitingTickets); err != nil {
		return out, err
	}
	return out, nil
}
