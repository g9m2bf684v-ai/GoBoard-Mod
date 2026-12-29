package risk

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"goboard/internal/geoip"
	"goboard/internal/httpx"
	"goboard/internal/service"
	"goboard/internal/store"
)

// SettingsSource 只暴露当前设置，便于测试注入不同的风险配置。
type SettingsSource interface{ Get() *service.Settings }

// Service 是 IP 黑名单、自动封禁计数与风险活动记录的入口。黑名单匹配器通过
// atomic.Pointer 读；计数只在进程内有界保存，持久化状态在 MySQL。
type Service struct {
	store    *store.Store
	settings SettingsSource
	geo      geoip.Locator
	now      func() time.Time

	matcher atomic.Pointer[matcher]

	subs   *counterSet
	logins *counterSet

	hitMu sync.Mutex
	hits  map[int64]int64

	// activityCh 是有界队列；写满时丢弃并计数，绝不阻塞登录/订阅请求。
	activityCh      chan activityEvent
	activityStarted atomic.Bool
	activityDrops   atomic.Int64

	reloadMu sync.Mutex

	adminMu    sync.Mutex
	adminCache map[string]adminCacheEntry
	adminIP    func(context.Context, netip.Addr) (bool, error)
}

type adminCacheEntry struct {
	ok  bool
	exp time.Time
}

type banEntry struct {
	id    int64
	until *time.Time
}

type cidrEntry struct {
	prefix netip.Prefix
	id     int64
	until  *time.Time
}

type matcher struct {
	exact map[netip.Addr]banEntry
	cidrs []cidrEntry
}

// New 创建风控服务并加载当前黑名单。ctx 只用于首次加载。
func New(ctx context.Context, s *store.Store, settings SettingsSource, geo geoip.Locator) (*Service, error) {
	svc := &Service{
		store: s, settings: settings, geo: geo, now: time.Now,
		subs:       newCounterSet(50000, 64, time.Now),
		logins:     newCounterSet(50000, 64, time.Now),
		hits:       map[int64]int64{},
		adminCache: map[string]adminCacheEntry{},
		activityCh: make(chan activityEvent, activityQueueSize),
	}
	if err := svc.Reload(ctx); err != nil {
		return nil, err
	}
	return svc, nil
}

// SetAdminIPChecker 允许部署方注入 Admin/Staff 会话判断（2C 的 Staff 会在这里接入）。
func (s *Service) SetAdminIPChecker(fn func(context.Context, netip.Addr) (bool, error)) {
	s.adminIP = fn
}

// Run 周期同步黑名单（多实例）、刷新命中数、清理过期计数与活动记录。
func (s *Service) Run(ctx context.Context) {
	tick := time.NewTicker(5 * time.Second)
	cleanup := time.NewTicker(time.Hour)
	defer tick.Stop()
	defer cleanup.Stop()
	s.activityStarted.Store(true)
	activityDone := make(chan struct{})
	go func() {
		defer close(activityDone)
		s.writeActivities(ctx)
	}()
	for {
		select {
		case <-ctx.Done():
			flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			s.flushHits(flushCtx)
			cancel()
			<-activityDone
			return
		case <-tick.C:
			s.flushHits(ctx)
			_ = s.Reload(ctx)
			s.subs.Sweep()
			s.logins.Sweep()
		case <-cleanup.C:
			_ = s.PurgeActivities(ctx)
		}
	}
}

// Reload 从 MySQL 全量读取黑名单并原子替换内存匹配器。过期行保留在数据库供审计。
func (s *Service) Reload(ctx context.Context) error {
	s.reloadMu.Lock()
	defer s.reloadMu.Unlock()
	if s.store == nil || s.store.DB == nil {
		return nil
	}
	rows, err := s.store.DB.QueryContext(ctx, `SELECT id, ip, expires_at FROM v2_ip_blacklist`)
	if err != nil {
		return err
	}
	defer rows.Close()
	m := &matcher{exact: make(map[netip.Addr]banEntry)}
	for rows.Next() {
		var id int64
		var raw string
		var expires sql.NullTime
		if err := rows.Scan(&id, &raw, &expires); err != nil {
			return err
		}
		entry, isCIDR, ok := parseBanTarget(raw)
		if !ok {
			continue
		}
		var until *time.Time
		if expires.Valid {
			t := expires.Time
			until = &t
		}
		if isCIDR {
			m.cidrs = append(m.cidrs, cidrEntry{prefix: entry.prefix, id: id, until: until})
		} else {
			m.exact[entry.addr] = banEntry{id: id, until: until}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	s.matcher.Store(m)
	return nil
}

type parsedTarget struct {
	addr   netip.Addr
	prefix netip.Prefix
}

func parseBanTarget(raw string) (parsedTarget, bool, bool) {
	raw = strings.TrimSpace(raw)
	if strings.Contains(raw, "/") {
		p, err := netip.ParsePrefix(raw)
		if err != nil {
			return parsedTarget{}, false, false
		}
		return parsedTarget{prefix: p.Masked()}, true, true
	}
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		return parsedTarget{}, false, false
	}
	return parsedTarget{addr: addr.Unmap()}, false, true
}

// lookup 返回当前仍有效的黑名单项。优先精确 IP，再匹配最长 CIDR。
func (m *matcher) lookup(ip netip.Addr, now time.Time) (banEntry, bool) {
	if m == nil {
		return banEntry{}, false
	}
	if e, ok := m.exact[ip]; ok && (e.until == nil || e.until.After(now)) {
		return e, true
	}
	var best banEntry
	var bestBits = -1
	for _, c := range m.cidrs {
		if c.until != nil && !c.until.After(now) {
			continue
		}
		if c.prefix.Contains(ip) && c.prefix.Bits() > bestBits {
			best = banEntry{id: c.id, until: c.until}
			bestBits = c.prefix.Bits()
		}
	}
	if bestBits >= 0 {
		return best, true
	}
	return banEntry{}, false
}

// Middleware 是最外层的 IP 黑名单中间件。请求客户端 IP 使用 Gin 已按
// trusted_proxies 解析的 ClientIP，绝不直接信任 X-Forwarded-For / CF-Connecting-IP。
func (s *Service) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if s == nil {
			c.Next()
			return
		}
		st := s.settings.Get().Risk
		if !st.Enabled || nodeBypass(c.Request.URL.Path) {
			c.Next()
			return
		}
		ip, ok := parseClientIP(c.ClientIP())
		if !ok {
			c.Next()
			return
		}
		if s.isProtected(st, ip) {
			c.Next()
			return
		}
		entry, banned := s.matcher.Load().lookup(ip, s.now())
		if !banned {
			c.Next()
			return
		}
		if s.isAdminIP(c.Request.Context(), ip) {
			c.Next()
			return
		}
		s.recordHit(entry.id)
		s.writeBlocked(c, st.BlockStatusCode)
	}
}

func nodeBypass(path string) bool {
	return strings.HasPrefix(path, "/node/") ||
		strings.HasPrefix(path, "/api/v1/server/") ||
		strings.HasPrefix(path, "/api/v2/server/")
}

func (s *Service) writeBlocked(c *gin.Context, status int32) {
	if status == 444 {
		if hj, ok := c.Writer.(http.Hijacker); ok {
			if conn, _, err := hj.Hijack(); err == nil {
				_ = conn.Close()
				c.Abort()
				return
			}
		}
		panic(http.ErrAbortHandler)
	}
	c.AbortWithStatus(http.StatusForbidden)
}

// Abort 用于请求已经进入业务处理（例如订阅接口刚触发自动封禁）后的立即拦截。
// 触发自动封禁的请求已经在落库时计入一次 hit_count，因此这里不再重复计数。
func (s *Service) Abort(c *gin.Context) {
	if s == nil {
		return
	}
	s.writeBlocked(c, s.settings.Get().Risk.BlockStatusCode)
}

func parseClientIP(raw string) (netip.Addr, bool) {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.Unmap(), true
}

func (s *Service) isProtected(st service.RiskSettings, ip netip.Addr) bool {
	if isInternalIP(ip) {
		return true
	}
	for _, raw := range st.IPAllowlist {
		if prefix, ok := parseAllowPrefix(raw); ok && prefix.Contains(ip) {
			return true
		}
	}
	return false
}

func parseAllowPrefix(raw string) (netip.Prefix, bool) {
	raw = strings.TrimSpace(raw)
	if p, err := netip.ParsePrefix(raw); err == nil {
		return p.Masked(), true
	}
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		return netip.Prefix{}, false
	}
	return netip.PrefixFrom(addr.Unmap(), addr.Unmap().BitLen()), true
}

func isInternalIP(ip netip.Addr) bool {
	return !ip.IsValid() || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsUnspecified()
}

// isAdminIP 检查该 IP 是否有仍有效的管理员会话。Staff 在 2C 接入时沿用同一判断。
// 查询结果短时间缓存，避免每个被封 IP 的请求都查数据库。
func (s *Service) isAdminIP(ctx context.Context, ip netip.Addr) bool {
	if s.adminIP != nil {
		ok, err := s.adminIP(ctx, ip)
		if err != nil {
			slog.WarnContext(ctx, "检查管理员会话失败", "err", err)
			return false
		}
		return ok
	}
	if s.store == nil || s.store.DB == nil {
		return false
	}
	key := ip.String()
	now := s.now()
	s.adminMu.Lock()
	if e, ok := s.adminCache[key]; ok && now.Before(e.exp) {
		s.adminMu.Unlock()
		return e.ok
	}
	s.adminMu.Unlock()
	var one int
	err := s.store.DB.QueryRowContext(ctx,
		`SELECT 1 FROM session JOIN user u ON u.id = session.user_id
		 WHERE session.ip = ? AND session.expires_at > ? AND u.banned = 0
		   AND ((session.audience = 'admin' AND u.is_admin = 1) OR session.audience = 'staff') LIMIT 1`,
		ip.String(), now.UTC()).Scan(&one)
	ok := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		slog.WarnContext(ctx, "检查管理员会话失败", "err", err)
	}
	s.adminMu.Lock()
	if len(s.adminCache) > 5000 {
		s.adminCache = map[string]adminCacheEntry{}
	}
	s.adminCache[key] = adminCacheEntry{ok: ok, exp: now.Add(30 * time.Second)}
	s.adminMu.Unlock()
	return ok
}

// ObservedLogin 在登录校验确认账号存在后调用，负责 Login Scan 与风险活动记录。
// 默认关闭 Login Scan，只有管理员在设置中开启后才会累计并封禁。
func (s *Service) ObserveLogin(ctx context.Context, userID int64, ip, ua string) bool {
	if s == nil || userID <= 0 {
		return false
	}
	addr, ok := parseClientIP(ip)
	if !ok {
		return false
	}
	st := s.settings.Get().Risk
	s.recordActivity(ctx, userID, "login", addr, ua)
	if !st.Enabled || !st.LoginScanEnabled || s.isProtected(st, addr) {
		return false
	}
	count := s.logins.Add(addr, userID, time.Duration(st.LoginScanWindowSecond)*time.Second)
	if count < int(st.LoginScanThreshold) || s.isAdminIP(ctx, addr) {
		return false
	}
	if err := s.ban(ctx, addr.String(), "auto_login", fmt.Sprintf("同一 IP 登录 %d 个不同账号", count), 1, true); err != nil {
		slog.WarnContext(ctx, "自动封禁登录扫描 IP 失败", "ip", addr, "err", err)
		return false
	}
	return true
}

// ObserveSubscription 记录订阅活动并在异常 UA 跨用户累计达到阈值时自动封禁。
// 它用于订阅接口：浏览器 UA 与常用客户端 UA 不计数；空 UA 视为异常。
func (s *Service) ObserveSubscription(ctx context.Context, userID int64, ip, ua string) bool {
	if s == nil || userID <= 0 {
		return false
	}
	addr, ok := parseClientIP(ip)
	if !ok {
		return false
	}
	st := s.settings.Get().Risk
	s.recordActivity(ctx, userID, "subscription", addr, ua)
	if !st.Enabled || !st.AutoBanEnabled || s.isProtected(st, addr) ||
		IsBrowserUA(ua) || s.isKnownUA(st, ua) {
		return false
	}
	count := s.subs.Add(addr, userID, time.Duration(st.AutoBanWindowSecond)*time.Second)
	if count < int(st.AutoBanThreshold) || s.isAdminIP(ctx, addr) {
		return false
	}
	if err := s.ban(ctx, addr.String(), "auto_ua", fmt.Sprintf("订阅接口异常 UA 访问 %d 个不同用户", count), 1, true); err != nil {
		slog.WarnContext(ctx, "自动封禁异常订阅 IP 失败", "ip", addr, "err", err)
		return false
	}
	return true
}

func (s *Service) isKnownUA(st service.RiskSettings, ua string) bool {
	if strings.TrimSpace(ua) == "" {
		return false
	}
	lower := strings.ToLower(ua)
	for _, keyword := range st.CommonUserAgents {
		if keyword != "" && strings.Contains(lower, strings.ToLower(keyword)) {
			return true
		}
	}
	return false
}

// IsBrowserUA 识别常见浏览器 UA。Web 面板不能因为出现在订阅接口就被当成代理客户端。
func IsBrowserUA(ua string) bool {
	lower := strings.ToLower(ua)
	if !strings.Contains(lower, "mozilla/") {
		return false
	}
	for _, token := range []string{"chrome/", "safari/", "firefox/", "edg/", "applewebkit/", "gecko/"} {
		if strings.Contains(lower, token) {
			return true
		}
	}
	return false
}

// ban 写入或更新一个自动封禁。auto=true 时把当前触发的请求计入 hit_count。
// 返回是否成功落库；数据库不可用时调用方不会把当前请求当作已封禁。
func (s *Service) ban(ctx context.Context, ip, source, reason string, hit int64, auto bool) error {
	addr, ok := parseClientIP(ip)
	if !ok {
		return httpx.Invalid("IP 地址不正确")
	}
	st := s.settings.Get().Risk
	var expires *time.Time
	if st.AutoBanSeconds > 0 {
		t := s.now().UTC().Add(time.Duration(st.AutoBanSeconds) * time.Second)
		expires = &t
	}
	region := s.locate(addr.String())
	now := s.now().UTC()
	var err error
	if auto {
		_, err = s.store.DB.ExecContext(ctx,
			`INSERT INTO v2_ip_blacklist (ip, ip_region, source, reason, hit_count, last_blocked_at, expires_at, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			 ON DUPLICATE KEY UPDATE ip_region = VALUES(ip_region), source = VALUES(source), reason = VALUES(reason),
			   hit_count = hit_count + VALUES(hit_count), last_blocked_at = VALUES(last_blocked_at),
			   expires_at = VALUES(expires_at), updated_at = VALUES(updated_at)`,
			addr.String(), region, source, reason, hit, now, expires, now, now)
	} else {
		_, err = s.store.DB.ExecContext(ctx,
			`INSERT INTO v2_ip_blacklist (ip, ip_region, source, reason, hit_count, expires_at, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			 ON DUPLICATE KEY UPDATE ip_region = VALUES(ip_region), source = VALUES(source), reason = VALUES(reason),
			   expires_at = VALUES(expires_at), updated_at = VALUES(updated_at)`,
			addr.String(), region, source, reason, hit, expires, now, now)
	}
	if err != nil {
		return err
	}
	return s.Reload(ctx)
}

// ManualBanInput 是管理员手动加入黑名单的输入。
type ManualBanInput struct {
	IP     string `json:"ip"`
	Reason string `json:"reason"`
}

// AddManual 加入一个永久黑名单项。内网、回环等地址会被拒绝，避免误封本机/内网服务。
func (s *Service) AddManual(ctx context.Context, in ManualBanInput, operatorID int64) error {
	raw := strings.TrimSpace(in.IP)
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		reason = "管理员手动封禁"
	}
	if utf8.RuneCountInString(reason) > 255 {
		return httpx.Invalid("封禁原因不能超过 255 个字符")
	}
	var addr netip.Addr
	var prefix netip.Prefix
	if strings.Contains(raw, "/") {
		p, err := netip.ParsePrefix(raw)
		if err != nil {
			return httpx.Invalid("IP 或 CIDR 格式不正确")
		}
		prefix = p.Masked()
		addr = prefix.Addr()
		raw = prefix.String()
	} else {
		a, err := netip.ParseAddr(raw)
		if err != nil {
			return httpx.Invalid("IP 或 CIDR 格式不正确")
		}
		addr = a.Unmap()
		raw = addr.String()
	}
	if isInternalIP(addr) {
		return httpx.Invalid("不能封禁内网、回环或本机地址")
	}
	now := s.now().UTC()
	_, err := s.store.DB.ExecContext(ctx,
		`INSERT INTO v2_ip_blacklist (ip, ip_region, source, reason, hit_count, created_by, created_at, updated_at)
		 VALUES (?, ?, 'manual', ?, 0, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE ip_region = VALUES(ip_region), source = 'manual', reason = VALUES(reason),
		   created_by = VALUES(created_by), expires_at = NULL, updated_at = VALUES(updated_at)`,
		raw, s.locate(addr.String()), reason, operatorID, now, now)
	if err != nil {
		return err
	}
	return s.Reload(ctx)
}

// RemoveBlacklist 按 id 删除黑名单项，并清理该 IP/CIDR 对应的 RAM 计数器。
func (s *Service) RemoveBlacklist(ctx context.Context, id int64) error {
	if s == nil || s.store == nil {
		return httpx.ErrNotFound
	}
	var raw string
	err := s.store.DB.QueryRowContext(ctx, `SELECT ip FROM v2_ip_blacklist WHERE id = ?`, id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if _, err := s.store.DB.ExecContext(ctx, `DELETE FROM v2_ip_blacklist WHERE id = ?`, id); err != nil {
		return err
	}
	if entry, isCIDR, ok := parseBanTarget(raw); ok {
		if isCIDR {
			s.subs.ResetPrefix(entry.prefix)
			s.logins.ResetPrefix(entry.prefix)
		} else {
			s.subs.Reset(entry.addr)
			s.logins.Reset(entry.addr)
		}
	}
	return s.Reload(ctx)
}

// ClearCounters 只清理内存计数，不删除黑名单。用于测试及运维手动复位。
func (s *Service) ClearCounters(ip string) {
	if addr, err := netip.ParseAddr(ip); err == nil {
		s.subs.Reset(addr)
		s.logins.Reset(addr)
	}
}

// BlacklistItem 是管理端展示的黑名单行。
type BlacklistItem struct {
	ID            int64      `json:"id"`
	IP            string     `json:"ip"`
	IPRegion      string     `json:"ip_region"`
	Source        string     `json:"source"`
	Reason        string     `json:"reason"`
	HitCount      int64      `json:"hit_count"`
	LastBlockedAt *time.Time `json:"last_blocked_at"`
	CreatedBy     *int64     `json:"created_by"`
	ExpiresAt     *time.Time `json:"expires_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// ListBlacklist 按创建时间倒序分页列出黑名单（包含已过期但尚未清理的记录）。
func (s *Service) ListBlacklist(ctx context.Context, page httpx.Page) ([]BlacklistItem, int64, error) {
	var total int64
	if err := s.store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM v2_ip_blacklist`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.store.DB.QueryContext(ctx,
		`SELECT id, ip, ip_region, source, reason, hit_count, last_blocked_at, created_by, expires_at, created_at, updated_at
		 FROM v2_ip_blacklist ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`, page.Limit, page.Offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]BlacklistItem, 0, page.Limit)
	for rows.Next() {
		var item BlacklistItem
		var last, expires sql.NullTime
		var createdBy sql.NullInt64
		if err := rows.Scan(&item.ID, &item.IP, &item.IPRegion, &item.Source, &item.Reason, &item.HitCount,
			&last, &createdBy, &expires, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, 0, err
		}
		if last.Valid {
			item.LastBlockedAt = &last.Time
		}
		if expires.Valid {
			item.ExpiresAt = &expires.Time
		}
		if createdBy.Valid {
			item.CreatedBy = &createdBy.Int64
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

// Activity 是风险活动记录的一行（按小时聚合）。
type Activity struct {
	ID        int64     `json:"id"`
	UserID    *int64    `json:"user_id"`
	EventType string    `json:"event_type"`
	IPAddress string    `json:"ip_address"`
	IPRegion  string    `json:"ip_region"`
	RawUA     string    `json:"raw_ua"`
	HourStart time.Time `json:"hour_start"`
	Times     int64     `json:"times"`
	FirstAt   time.Time `json:"first_at"`
	LastAt    time.Time `json:"last_at"`
}

// ActivityFilter 是活动查询条件，零值表示不限。
type ActivityFilter struct {
	UserID int64
	Event  string
	IP     string
}

// ListActivities 查询风险活动记录。
func (s *Service) ListActivities(ctx context.Context, f ActivityFilter, page httpx.Page) ([]Activity, int64, error) {
	where := []string{"1=1"}
	args := []any{}
	if f.UserID > 0 {
		where = append(where, "user_id = ?")
		args = append(args, f.UserID)
	}
	if f.Event != "" {
		where = append(where, "event_type = ?")
		args = append(args, f.Event)
	}
	if f.IP != "" {
		where = append(where, "ip_address = ?")
		args = append(args, f.IP)
	}
	cond := strings.Join(where, " AND ")
	var total int64
	if err := s.store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM v2_risk_activity WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	queryArgs := append(append([]any{}, args...), page.Limit, page.Offset)
	rows, err := s.store.DB.QueryContext(ctx,
		`SELECT id, user_id, event_type, ip_address, ip_region, raw_ua, hour_start, times, first_at, last_at
		 FROM v2_risk_activity WHERE `+cond+` ORDER BY hour_start DESC, id DESC LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]Activity, 0, page.Limit)
	for rows.Next() {
		var a Activity
		var userID sql.NullInt64
		if err := rows.Scan(&a.ID, &userID, &a.EventType, &a.IPAddress, &a.IPRegion, &a.RawUA, &a.HourStart, &a.Times, &a.FirstAt, &a.LastAt); err != nil {
			return nil, 0, err
		}
		if userID.Valid {
			a.UserID = &userID.Int64
		}
		items = append(items, a)
	}
	return items, total, rows.Err()
}

// activityEvent 是等待批量写入的一条活动记录。
type activityEvent struct {
	userID int64
	event  string
	ip     string
	region string
	ua     string
	hash   string
	hour   time.Time
	now    time.Time
}

const (
	activityQueueSize = 4096
	activityBatchSize = 200
	activityFlushEach = 500 * time.Millisecond
)

// recordActivity 把按小时聚合的活动记录放入有界队列，由后台批量写入。
// 队列写满时丢弃并计数，绝不阻塞登录或订阅主流程；未启动后台任务时同步写入，
// 便于测试和命令行工具。失败只记录日志。
func (s *Service) recordActivity(ctx context.Context, userID int64, event string, ip netip.Addr, ua string) {
	if !s.settings.Get().Risk.ActivityEnabled {
		return
	}
	ua = truncateRun(ua, 255)
	sum := sha256.Sum256([]byte(ua))
	now := s.now().UTC().Truncate(time.Second)
	item := activityEvent{
		userID: userID, event: event, ip: ip.String(), region: s.locate(ip.String()),
		ua: ua, hash: hex.EncodeToString(sum[:]), hour: now.Truncate(time.Hour), now: now,
	}
	if !s.activityStarted.Load() {
		s.writeActivity(ctx, item)
		return
	}
	select {
	case s.activityCh <- item:
	default:
		if n := s.activityDrops.Add(1); n == 1 || n%1000 == 0 {
			slog.WarnContext(ctx, "风险活动队列已满，丢弃记录", "dropped", n)
		}
	}
}

func (s *Service) writeActivity(ctx context.Context, item activityEvent) {
	_, err := s.store.DB.ExecContext(ctx,
		`INSERT INTO v2_risk_activity (user_id, event_type, ip_address, ip_region, raw_ua, ua_hash, hour_start, times, first_at, last_at, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE times = times + 1, last_at = VALUES(last_at), ip_region = VALUES(ip_region), updated_at = VALUES(updated_at)`,
		item.userID, item.event, item.ip, item.region, item.ua, item.hash, item.hour, item.now, item.now, item.now, item.now)
	if err != nil {
		slog.WarnContext(ctx, "记录风险活动失败", "event", item.event, "err", err)
	}
}

// writeActivities consumes the bounded queue in batches and flushes on a short
// timer. On shutdown it drains what is already queued using a fresh timeout context.
func (s *Service) writeActivities(ctx context.Context) {
	tick := time.NewTicker(activityFlushEach)
	defer tick.Stop()
	pending := make([]activityEvent, 0, activityBatchSize)
	flush := func(flushCtx context.Context) {
		if len(pending) == 0 {
			return
		}
		s.writeActivityBatch(flushCtx, pending)
		pending = pending[:0]
	}
	for {
		select {
		case item := <-s.activityCh:
			pending = append(pending, item)
			if len(pending) >= activityBatchSize {
				flush(ctx)
			}
		case <-tick.C:
			flush(ctx)
		case <-ctx.Done():
			for {
				select {
				case item := <-s.activityCh:
					pending = append(pending, item)
					continue
				default:
				}
				break
			}
			flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			flush(flushCtx)
			cancel()
			return
		}
	}
}

func (s *Service) writeActivityBatch(ctx context.Context, items []activityEvent) {
	if len(items) == 0 {
		return
	}
	var b strings.Builder
	b.WriteString(`INSERT INTO v2_risk_activity (user_id, event_type, ip_address, ip_region, raw_ua, ua_hash, hour_start, times, first_at, last_at, created_at, updated_at) VALUES `)
	args := make([]any, 0, len(items)*11)
	for i, item := range items {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`(?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?)`)
		args = append(args, item.userID, item.event, item.ip, item.region, item.ua, item.hash, item.hour, item.now, item.now, item.now, item.now)
	}
	b.WriteString(` ON DUPLICATE KEY UPDATE times = times + 1, last_at = GREATEST(last_at, VALUES(last_at)), ip_region = VALUES(ip_region), updated_at = VALUES(updated_at)`)
	if _, err := s.store.DB.ExecContext(ctx, b.String(), args...); err != nil {
		slog.WarnContext(ctx, "批量记录风险活动失败", "count", len(items), "err", err)
	}
}

func truncateRun(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n])
}

// PurgeActivities 删除超出保留期的风险活动记录，按小批量循环避免长事务。
func (s *Service) PurgeActivities(ctx context.Context) error {
	days := s.settings.Get().Risk.ActivityRetentionDays
	if days <= 0 {
		days = 30
	}
	before := s.now().UTC().Add(-time.Duration(days) * 24 * time.Hour)
	for {
		res, err := s.store.DB.ExecContext(ctx, `DELETE FROM v2_risk_activity WHERE hour_start < ? LIMIT 5000`, before)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n < 5000 {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
}

func (s *Service) locate(ip string) string {
	if s.geo == nil {
		return ""
	}
	return s.geo.LocateShort(ip)
}

func (s *Service) recordHit(id int64) {
	if id <= 0 {
		return
	}
	s.hitMu.Lock()
	s.hits[id]++
	s.hitMu.Unlock()
}

// flushHits 把内存中累计的被拦截次数写回数据库。失败时把计数放回。
func (s *Service) flushHits(ctx context.Context) {
	s.hitMu.Lock()
	if len(s.hits) == 0 {
		s.hitMu.Unlock()
		return
	}
	hits := s.hits
	s.hits = map[int64]int64{}
	s.hitMu.Unlock()
	now := s.now().UTC()
	for id, n := range hits {
		_, err := s.store.DB.ExecContext(ctx,
			`UPDATE v2_ip_blacklist SET hit_count = hit_count + ?, last_blocked_at = ?, updated_at = ? WHERE id = ?`,
			n, now, now, id)
		if err != nil {
			slog.WarnContext(ctx, "写入黑名单命中次数失败", "id", id, "err", err)
			s.hitMu.Lock()
			s.hits[id] += n
			s.hitMu.Unlock()
		}
	}
}
