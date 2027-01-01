package legacy

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/auth"
	"goboard/internal/compat"
	"goboard/internal/store/db"
)

const (
	userKey          = "legacy_user"
	sessionKey       = "legacy_session_id"
	legacySessionKey = "legacy_session_guid"
)

// token 按原项目中间件顺序读取 auth_data：输入参数（query/body）优先，其次 Authorization。
func token(c *gin.Context) string {
	raw := strings.TrimSpace(text(input(c), "auth_data"))
	if raw == "" {
		raw = strings.TrimSpace(c.GetHeader("Authorization"))
	}
	if len(raw) > 7 && strings.EqualFold(raw[:7], "Bearer ") {
		raw = strings.TrimSpace(raw[7:])
	}
	return raw
}

// authenticate 先校验 GoBoard JWT；不匹配且 compat.legacy_sessions 已启用时，
// 再校验旧面板 JWT：先查已导入的 session.legacy_guid，最后才回退到 Redis。
// 任何错误都按未登录处理，Redis 故障不会中断请求处理。
func (h *Handler) authenticate(c *gin.Context, admin bool) (*db.User, int64, bool) {
	raw := token(c)
	if raw == "" {
		return nil, 0, false
	}
	ctx, ip := c.Request.Context(), c.ClientIP()

	// 1) GoBoard 用户端 JWT。旧版 App 通过兼容层登录后拿到的就是这种 token。
	if h.Accounts != nil {
		if claims, err := h.Accounts.Claims(auth.AudienceUser, raw); err == nil {
			if user, err := h.Accounts.Verify(ctx, auth.AudienceUser, claims, ip); err == nil {
				if admin && !user.IsAdmin {
					return nil, 0, false
				}
				return user, claims.SessionID, true
			}
		}
		// 管理端还允许 Admin JWT；两者都必须通过 GoBoard 的会话校验。
		if admin {
			if claims, err := h.Accounts.Claims(auth.AudienceAdmin, raw); err == nil {
				if user, err := h.Accounts.Verify(ctx, auth.AudienceAdmin, claims, ip); err == nil && user.IsAdmin {
					return user, claims.SessionID, true
				}
			}
		}
	}

	// 2) v3board 登录令牌。签名能以 GoBoard secret 验证时优先验证；
	//    否则用会话 GUID 精确命中。GUID 可以来自已导入的 session 表（Redis
	//    已经停掉时也能用），也可以来自 compat.legacy_sessions 的 Redis 回退。
	if h.Sessions == nil && !h.Compat.LegacySessions {
		return nil, 0, false
	}
	legacy, _, err := auth.ParseLegacyToken(raw, h.JWTSecret)
	if err != nil {
		return nil, 0, false
	}

	// 数据库中的 legacy_guid 是导入后的主路径。GUID 本身不可预测，且必须
	// 与 user_id 同时匹配，因此旧 App 的 auth_data 不再依赖 Redis 存活。
	if h.Store != nil && h.Store.DB != nil {
		sessionID, found, err := h.legacySessionFromDB(ctx, legacy.AccountID, legacy.Session)
		if err != nil {
			// A database outage must not take down the Redis fallback, but the
			// error is deliberately not logged with token/session material.
			compat.WarnLookup(ctx, legacy.AccountID, err)
		} else if found {
			user, err := h.userByID(ctx, legacy.AccountID)
			if err == nil && !user.Banned && (!admin || user.IsAdmin) {
				return user, sessionID, true
			}
			return nil, 0, false
		}
	}

	if h.Sessions == nil {
		return nil, 0, false
	}
	_, found, err := h.Sessions.Lookup(ctx, legacy.AccountID, legacy.Session)
	if err != nil {
		compat.WarnLookup(ctx, legacy.AccountID, err)
		return nil, 0, false
	}
	if !found {
		return nil, 0, false
	}
	user, err := h.userByID(ctx, legacy.AccountID)
	if err != nil || user.Banned || (admin && !user.IsAdmin) {
		return nil, 0, false
	}
	c.Set(legacySessionKey, legacy.Session)
	return user, 0, true
}

// legacySessionFromDB looks up an imported v3board GUID in the native session
// table. Rows are written by `goboard import` from sessions.json or Redis.
func (h *Handler) legacySessionFromDB(ctx context.Context, userID int64, guid string) (int64, bool, error) {
	if h.Store == nil || h.Store.DB == nil || userID <= 0 || guid == "" {
		return 0, false, nil
	}
	now := time.Now().UTC().Truncate(time.Second)
	var (
		id         int64
		userAgent  string
		ip         string
		createdAt  time.Time
		lastSeenAt time.Time
		expiresAt  time.Time
	)
	err := h.Store.DB.QueryRowContext(ctx, `SELECT id, user_agent, ip, created_at, last_seen_at, expires_at
		FROM session
		WHERE user_id = ? AND audience = 'user' AND legacy_guid = ? AND expires_at > ?
		LIMIT 1`, userID, guid, now).Scan(&id, &userAgent, &ip, &createdAt, &lastSeenAt, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	// Match the native session activity semantics without a write on every
	// request. The imported row is already fresh, so the first request avoids
	// an unnecessary update.
	if stale := now.Add(-5 * time.Minute); lastSeenAt.Before(stale) {
		_, _ = h.Store.DB.ExecContext(ctx, `UPDATE session SET last_seen_at = ?, ip = ?
			WHERE id = ? AND user_id = ? AND legacy_guid = ? AND last_seen_at < ?`,
			now, ip, id, userID, guid, stale)
	}
	return id, true, nil
}

// userByID 读取旧会话对应的用户；userLookup 仅用于单元测试注入。
func (h *Handler) userByID(ctx context.Context, id int64) (*db.User, error) {
	if h.userLookup != nil {
		return h.userLookup(ctx, id)
	}
	if h.Store == nil {
		return nil, errors.New("旧会话用户查询不可用")
	}
	user, err := h.Store.UserByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (h *Handler) requireUser(c *gin.Context) {
	user, session, ok := h.authenticate(c, false)
	if !ok {
		unauthorized(c)
		return
	}
	c.Set(userKey, user)
	c.Set(sessionKey, session)
	c.Next()
}

func (h *Handler) requireAdmin(c *gin.Context) {
	// 与原生管理端一致：设置 AdminHost 后，后台接口只能通过该域名访问，
	// 避免兼容路由绕过管理端的主机隔离。
	if h.Settings != nil && !h.Settings.Get().Safe.AllowsAdmin(c.Request.Host) {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	user, session, ok := h.authenticate(c, true)
	if !ok {
		unauthorized(c)
		return
	}
	c.Set(userKey, user)
	c.Set(sessionKey, session)
	c.Next()
}

// current 返回当前登录用户，只能在 requireUser/requireAdmin 之后调用。
func current(c *gin.Context) *db.User { return c.MustGet(userKey).(*db.User) }

func currentSession(c *gin.Context) int64 { return c.GetInt64(sessionKey) }

// isLegacySession 表示本次认证来自 v3board Redis 会话（没有 GoBoard session 行）。
func isLegacySession(c *gin.Context) bool { return c.GetString(legacySessionKey) != "" }
