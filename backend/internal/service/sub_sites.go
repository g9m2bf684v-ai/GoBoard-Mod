package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"goboard/internal/httpx"
	"goboard/internal/node"
	"goboard/internal/store"
)

// SubSitePermissions mirrors the dealer permissions stored for a sub-site. The
// staff API only exposes inviter-scoped clients and devices, so these flags are
// kept for API compatibility and future staff features; they never grant access
// outside inviter_id = staff_id.
type SubSitePermissions struct {
	CustomPlan          bool    `json:"custom_plan"`
	CustomOrder         bool    `json:"custom_order"`
	CustomDescribePlan  bool    `json:"custom_describe_plan"`
	CustomEmailPassword bool    `json:"custom_email_password"`
	CustomTraffic       bool    `json:"custom_traffic"`
	CustomExpired       bool    `json:"custom_expired"`
	CustomPlanID        bool    `json:"custom_plan_id"`
	CustomStatus        bool    `json:"custom_status"`
	CustomSpeedDevice   bool    `json:"custom_speed_device"`
	CustomDeleteUser    bool    `json:"custom_delete_user"`
	CustomSubscribeURL  bool    `json:"custom_subscribe_url"`
	CustomTicket        bool    `json:"custom_ticket"`
	CustomNotice        bool    `json:"custom_notice"`
	AllowedPlanIDs      []int64 `json:"allowed_plan_ids"`
}

// SubSiteInput is the admin create/update payload.
type SubSiteInput struct {
	StaffEmail        string             `json:"staff_email"`
	Domain            string             `json:"domain"`
	StaffPath         string             `json:"staff_path"`
	Enabled           bool               `json:"enabled"`
	CommissionPercent int32              `json:"commission_percent"`
	Permissions       SubSitePermissions `json:"permissions"`
}

// SubSiteView is one admin row.
type SubSiteView struct {
	ID                int64              `json:"id"`
	StaffID           int64              `json:"staff_id"`
	StaffEmail        string             `json:"staff_email"`
	Domain            string             `json:"domain"`
	StaffPath         string             `json:"staff_path"`
	Enabled           bool               `json:"enabled"`
	CommissionPercent int32              `json:"commission_percent"`
	Permissions       SubSitePermissions `json:"permissions"`
	TotalUsers        int64              `json:"total_users"`
	CreatedAt         time.Time          `json:"created_at"`
	UpdatedAt         time.Time          `json:"updated_at"`
}

var staffPathPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{2,31}$`)

// SubSites manages dealer sub-sites and the enabled domain/path routes served by
// the web layer. Routes are cached in memory and refreshed after every admin
// mutation plus every minute from the scheduler, so it needs no Redis.
type SubSites struct {
	store    *store.Store
	settings *SettingsStore

	mu     sync.Mutex
	routes atomic.Pointer[[]subSiteRoute]
}

type subSiteRoute struct {
	Domain    string
	StaffPath string
}

func NewSubSites(s *store.Store, settings *SettingsStore) (*SubSites, error) {
	sub := &SubSites{store: s, settings: settings}
	if err := sub.Reload(context.Background()); err != nil {
		return nil, err
	}
	return sub, nil
}

// Reload rebuilds the in-memory enabled route snapshot.
func (s *SubSites) Reload(ctx context.Context) error {
	rows, err := s.store.DB.QueryContext(ctx, `SELECT domain, staff_path FROM staff_site WHERE enabled ORDER BY id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	routes := []subSiteRoute{}
	for rows.Next() {
		var route subSiteRoute
		if err := rows.Scan(&route.Domain, &route.StaffPath); err != nil {
			return err
		}
		routes = append(routes, route)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.routes.Store(&routes)
	return nil
}

// StaffMount returns the staff-app mount for this request, or ok=false. A host
// that matches an enabled sub-site serves the staff SPA at the root; a first path
// segment matching a sub-site staff_path serves it under that path on any host.
func (s *SubSites) StaffMount(host, first string) (string, bool) {
	if s == nil {
		return "", false
	}
	snapshot := s.routes.Load()
	if snapshot == nil {
		return "", false
	}
	host = normalizeHost(host)
	first = strings.ToLower(strings.Trim(first, "/"))
	for _, route := range *snapshot {
		if route.Domain != "" && route.Domain == host {
			if first != "" && first == route.StaffPath {
				return "/" + first, true
			}
			return "/", true
		}
	}
	for _, route := range *snapshot {
		if first != "" && first == route.StaffPath {
			return "/" + first, true
		}
	}
	return "", false
}

func normalizeHost(host string) string {
	host = strings.TrimSpace(host)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	return strings.ToLower(host)
}

// StaffSubSite is the staff-facing sub-site view. It intentionally omits the
// internal staff ID, staff email and operator-only audit columns.
type StaffSubSite struct {
	ID                int64              `json:"id"`
	Domain            string             `json:"domain"`
	StaffPath         string             `json:"staff_path"`
	Enabled           bool               `json:"enabled"`
	CommissionPercent int32              `json:"commission_percent"`
	Permissions       SubSitePermissions `json:"permissions"`
	TotalUsers        int64              `json:"total_users"`
	CreatedAt         time.Time          `json:"created_at"`
	UpdatedAt         time.Time          `json:"updated_at"`
}

// ForStaff returns only sub-sites owned by the authenticated staff account.
func (s *SubSites) ForStaff(ctx context.Context, staffID int64) ([]StaffSubSite, error) {
	if staffID < 0 {
		return []StaffSubSite{}, nil
	}
	where, args := "", []any{}
	if staffID > 0 {
		where, args = " WHERE s.staff_id = ?", []any{staffID}
	}
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT s.id, s.domain, s.staff_path, s.enabled, s.commission_percent, s.permissions,
		       s.created_at, s.updated_at,
		       (SELECT COUNT(*) FROM user c WHERE c.inviter_id = s.staff_id
		          AND c.is_admin = FALSE AND c.is_staff = FALSE) AS total_users
		FROM staff_site s`+where+` ORDER BY s.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StaffSubSite{}
	for rows.Next() {
		var v StaffSubSite
		var permissions []byte
		if err := rows.Scan(&v.ID, &v.Domain, &v.StaffPath, &v.Enabled,
			&v.CommissionPercent, &permissions, &v.CreatedAt, &v.UpdatedAt, &v.TotalUsers); err != nil {
			return nil, err
		}
		if len(permissions) > 0 {
			if err := json.Unmarshal(permissions, &v.Permissions); err != nil {
				return nil, err
			}
		}
		if v.Permissions.AllowedPlanIDs == nil {
			v.Permissions.AllowedPlanIDs = []int64{}
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *SubSites) List(ctx context.Context) ([]SubSiteView, error) {
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT s.id, s.staff_id, u.email, s.domain, s.staff_path, s.enabled,
		       s.commission_percent, s.permissions, s.created_at, s.updated_at,
		       (SELECT COUNT(*) FROM user c WHERE c.inviter_id = s.staff_id
		          AND c.is_admin = FALSE AND c.is_staff = FALSE) AS total_users
		FROM staff_site s JOIN user u ON u.id = s.staff_id
		ORDER BY s.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SubSiteView{}
	for rows.Next() {
		var v SubSiteView
		var permissions []byte
		if err := rows.Scan(&v.ID, &v.StaffID, &v.StaffEmail, &v.Domain, &v.StaffPath, &v.Enabled,
			&v.CommissionPercent, &permissions, &v.CreatedAt, &v.UpdatedAt, &v.TotalUsers); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(permissions, &v.Permissions); err != nil {
			return nil, err
		}
		if v.Permissions.AllowedPlanIDs == nil {
			v.Permissions.AllowedPlanIDs = []int64{}
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// normalizeSubSiteDomain validates a dealer hostname and rejects collisions with
// the admin host or the main user-site hostname.
func normalizeSubSiteDomain(settings *Settings, raw string) (string, error) {
	domain := strings.ToLower(strings.TrimSpace(raw))
	if !node.ValidHost(domain) {
		return "", httpx.Invalid("子站域名不正确")
	}
	if _, err := netip.ParseAddr(domain); err == nil {
		return "", httpx.Invalid("子站域名应为域名而不是 IP 地址")
	}
	if settings.Safe.AdminHost != "" && strings.EqualFold(domain, settings.Safe.AdminHost) {
		return "", httpx.Invalid("子站域名不能与后台域名相同")
	}
	if settings.Site.SiteURL != "" {
		if u, err := url.Parse(settings.Site.SiteURL); err == nil && strings.EqualFold(domain, u.Hostname()) {
			return "", httpx.Invalid("子站域名不能与用户端网址相同")
		}
	}
	return domain, nil
}

// normalizeSubSiteStaffPath validates the custom staff mount path. It must not
// shadow the admin path, subscribe path, API paths, or user-site pages.
func normalizeSubSiteStaffPath(settings *Settings, raw string) (string, error) {
	staffPath := strings.ToLower(strings.Trim(strings.TrimSpace(raw), "/"))
	if !staffPathPattern.MatchString(staffPath) {
		return "", httpx.Invalid("员工后台路径应为 3 到 32 位字母、数字、下划线或连字符")
	}
	if reservedPath(staffPath) || staffPath == strings.ToLower(settings.Subscribe.Path) ||
		(settings.Safe.AdminPath != "" && staffPath == strings.ToLower(settings.Safe.AdminPath)) {
		return "", httpx.Invalid("员工后台路径与现有页面或接口重复")
	}
	return staffPath, nil
}

func (s *SubSites) normalize(ctx context.Context, in *SubSiteInput) (staffID int64, err error) {
	email, err := normalizeEmail(in.StaffEmail)
	if err != nil {
		return 0, err
	}
	staff, err := s.store.UserByEmail(ctx, email)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, httpx.Invalid("员工账号不存在，请先创建并设为员工")
	}
	if err != nil {
		return 0, err
	}
	isStaff, err := s.store.UserIsStaff(ctx, staff.ID)
	if err != nil {
		return 0, err
	}
	if !isStaff {
		return 0, httpx.Invalid("该账号不是员工账号")
	}
	in.StaffEmail = email

	domain, err := normalizeSubSiteDomain(s.settings.Get(), in.Domain)
	if err != nil {
		return 0, err
	}
	in.Domain = domain
	staffPath, err := normalizeSubSiteStaffPath(s.settings.Get(), in.StaffPath)
	if err != nil {
		return 0, err
	}
	in.StaffPath = staffPath
	if in.CommissionPercent < 0 || in.CommissionPercent > 100 {
		return 0, httpx.Invalid("佣金比例应在 0 到 100 之间")
	}
	in.Permissions.AllowedPlanIDs = slices.Compact(slices.Sorted(slices.Values(in.Permissions.AllowedPlanIDs)))
	if len(in.Permissions.AllowedPlanIDs) > 0 {
		args := make([]any, len(in.Permissions.AllowedPlanIDs))
		for i, id := range in.Permissions.AllowedPlanIDs {
			if id <= 0 {
				return 0, httpx.Invalid("可售套餐不正确")
			}
			args[i] = id
		}
		var count int
		if err := s.store.DB.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM plan WHERE id IN (`+placeholders(len(args))+`)`, args...).Scan(&count); err != nil {
			return 0, err
		}
		if count != len(args) {
			return 0, httpx.Invalid("可售套餐不存在")
		}
	}
	return staff.ID, nil
}

// Save creates or updates a sub-site. id is 0 for create.
func (s *SubSites) Save(ctx context.Context, id int64, in SubSiteInput) (*SubSiteView, error) {
	staffID, err := s.normalize(ctx, &in)
	if err != nil {
		return nil, err
	}
	permissions, err := json.Marshal(in.Permissions)
	if err != nil {
		return nil, err
	}
	// staff_site.permissions is JSON; MySQL rejects []byte arguments as binary.
	if id == 0 {
		_, err = s.store.DB.ExecContext(ctx, `INSERT INTO staff_site
			(staff_id, domain, staff_path, enabled, commission_percent, permissions) VALUES (?, ?, ?, ?, ?, ?)`,
			staffID, in.Domain, in.StaffPath, in.Enabled, in.CommissionPercent, string(permissions))
	} else {
		var exists int64
		if err := s.store.DB.QueryRowContext(ctx, `SELECT id FROM staff_site WHERE id = ?`, id).Scan(&exists); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, httpx.ErrNotFound
			}
			return nil, err
		}
		_, err = s.store.DB.ExecContext(ctx, `UPDATE staff_site
			SET staff_id = ?, domain = ?, staff_path = ?, enabled = ?, commission_percent = ?, permissions = ?
			WHERE id = ?`,
			staffID, in.Domain, in.StaffPath, in.Enabled, in.CommissionPercent, string(permissions), id)
	}
	if store.IsDuplicate(err) {
		return nil, httpx.Conflict("该员工、域名或后台路径已被其他子站使用")
	}
	if err != nil {
		return nil, err
	}
	if err := s.Reload(ctx); err != nil {
		return nil, err
	}
	// Re-read the saved row so created/updated timestamps and counts are exact.
	rows, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if (id == 0 && rows[i].StaffID == staffID) || (id != 0 && rows[i].ID == id) {
			return &rows[i], nil
		}
	}
	return nil, httpx.ErrNotFound
}

func (s *SubSites) SetEnabled(ctx context.Context, id int64, enabled bool) error {
	res, err := s.store.DB.ExecContext(ctx, `UPDATE staff_site SET enabled = ? WHERE id = ?`, enabled, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		// MySQL reports 0 when the value was already the same; distinguish missing row.
		var exists int64
		if err := s.store.DB.QueryRowContext(ctx, `SELECT id FROM staff_site WHERE id = ?`, id).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
			return httpx.ErrNotFound
		} else if err != nil {
			return err
		}
	}
	return s.Reload(ctx)
}

func (s *SubSites) Delete(ctx context.Context, id int64) error {
	res, err := s.store.DB.ExecContext(ctx, `DELETE FROM staff_site WHERE id = ?`, id)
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
	return s.Reload(ctx)
}
