package service

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"goboard/internal/auth"
	"goboard/internal/httpx"
	"goboard/internal/store/db"
)

const (
	sessionTTL = 7 * 24 * time.Hour
	// sessionTouchInterval 是更新最近活动时间的最小间隔，避免每个请求都写数据库
	sessionTouchInterval = 5 * time.Minute
)

// Client 是发起请求的设备。Device* 来自 App 显式上报；浏览器登录不会占用设备名额。
type Client struct {
	IP, UserAgent  string
	DeviceID       string
	DeviceName     string
	DevicePlatform string
	DeviceExplicit bool
	DeviceBrowser  bool
}

// Session 是新建立的会话的凭据。
type Session struct {
	ID        int64     `json:"-"`
	UserID    int64     `json:"-"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

// LoginObserver 在登录校验确认账号存在后收到通知，用于 Login Scan 和活动记录。
type LoginObserver interface {
	ObserveLogin(ctx context.Context, userID int64, ip, ua string) bool
}

// DeviceRegistrar 由设备服务实现。登录永远不因设备名额失败；服务只负责登记，
// 名字超限时订阅接口会下发 8 条提示节点并把用户引导到 Web 设备管理。
type DeviceRegistrar interface {
	BindLogin(ctx context.Context, userID, sessionID int64, client Client) error
	ReleaseSession(ctx context.Context, sessionID int64) error
	ReleaseOtherSessions(ctx context.Context, userID, currentSessionID int64) error
	ReleaseUser(ctx context.Context, userID int64) error
}

func (a *Accounts) bindDevice(ctx context.Context, aud auth.Audience, userID int64, session *Session, client Client) {
	if a.Devices == nil || aud != auth.AudienceUser || session == nil || session.ID == 0 {
		return
	}
	if err := a.Devices.BindLogin(ctx, userID, session.ID, client); err != nil {
		slog.WarnContext(ctx, "登记登录设备失败", "err", err)
	}
}

// startSession 为已通过校验的用户建立会话。
func (a *Accounts) startSession(ctx context.Context, aud auth.Audience, user *db.User, client Client) (session *Session, err error) {
	err = a.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		session, err = a.createSession(ctx, q, aud, user.ID, user.TokenVersion, client)
		return err
	})
	if err == nil {
		a.bindDevice(ctx, aud, user.ID, session, client)
	}
	return session, err
}

// createSession 在事务内建立会话。version 是校验凭据时账号的 token_version，之后改过密码或被封禁时拒绝。
func (a *Accounts) createSession(ctx context.Context, q *db.Queries, aud auth.Audience, userID int64, version int32, client Client) (*Session, error) {
	now := time.Now().UTC().Truncate(time.Second)
	expiresAt := now.Add(sessionTTL)
	n, err := q.MarkLogin(ctx, db.MarkLoginParams{Now: &now, ID: userID, TokenVersion: version})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, httpx.ErrInvalidCredentials
	}
	id, err := q.CreateSession(ctx, db.CreateSessionParams{
		UserID: userID, Audience: string(aud), UserAgent: truncateRunes(client.UserAgent, 255), Ip: client.IP, Now: now, ExpiresAt: expiresAt,
	})
	if err != nil {
		return nil, err
	}
	token, err := a.tokens.Issue(aud, auth.Claims{AccountID: userID, SessionID: id, Version: version, ExpiresAt: expiresAt})
	return &Session{ID: id, UserID: userID, Token: token, ExpiresAt: expiresAt}, err
}

// Actor 是发起操作的会话。
type Actor struct {
	UserID, SessionID int64
}

// confirm 在事务内确认会话没有被注销，并使它在事务结束之前不会被注销。改密码、封禁、撤销管理员和退出其他设备
// 都会删除会话，不需要再检查账号的状态。在取得可能长时间等待的行锁之后调用，之后不能再锁定用户，与 revoke 的加锁顺序一致。
func (a Actor) confirm(ctx context.Context, q *db.Queries) error {
	_, err := q.ShareSession(ctx, db.ShareSessionParams{ID: a.SessionID, UserID: a.UserID})
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.ErrUnauthorized
	}
	return err
}

// lock 锁定用户 id 并确认会话没有被注销，返回该用户。
func (a Actor) lock(ctx context.Context, q *db.Queries, id int64) (*db.User, error) {
	user, err := q.LockUser(ctx, id)
	if err != nil {
		return nil, notFound(err)
	}
	return &user, a.confirm(ctx, q)
}

// Claims 校验登录令牌的签名和有效期，不查询数据库。会话是否有效由 Verify 确认。
func (a *Accounts) Claims(aud auth.Audience, token string) (auth.Claims, error) {
	claims, err := a.tokens.Verify(aud, token)
	if err != nil {
		return claims, httpx.ErrUnauthorized
	}
	return claims, nil
}

// Verify 按数据库中的当前状态确认会话和账号仍可使用，返回账号。
func (a *Accounts) Verify(ctx context.Context, aud auth.Audience, claims auth.Claims, ip string) (*db.User, error) {
	now := time.Now().UTC().Truncate(time.Second)
	row, err := a.store.SessionUser(ctx, db.SessionUserParams{ID: claims.SessionID, Audience: string(aud), Now: now})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, httpx.ErrUnauthorized
	}
	if err != nil {
		return nil, err
	}
	user := row.User
	if user.ID != claims.AccountID || user.Banned || user.TokenVersion != claims.Version || (aud == auth.AudienceAdmin && !user.IsAdmin) {
		return nil, httpx.ErrUnauthorized
	}
	if aud == auth.AudienceStaff {
		staff, err := a.store.UserIsStaff(ctx, user.ID)
		if err != nil || !staff {
			return nil, httpx.ErrUnauthorized
		}
	}
	if stale := now.Add(-sessionTouchInterval); row.LastSeenAt.Before(stale) {
		err := a.store.TouchSession(ctx, db.TouchSessionParams{Now: now, Ip: ip, ID: claims.SessionID, Stale: stale})
		// 客户端断开时请求随之取消，下次请求会再更新
		if err != nil && !errors.Is(err, context.Canceled) {
			slog.WarnContext(ctx, "更新会话活动时间失败", "err", err)
		}
	}
	return &user, nil
}

// Sessions 返回账号在一端的有效会话，最近活动的在前。
func (a *Accounts) Sessions(ctx context.Context, aud auth.Audience, userID int64) ([]db.ListSessionsRow, error) {
	return a.store.ListSessions(ctx, db.ListSessionsParams{UserID: userID, Audience: string(aud), Now: time.Now().UTC().Truncate(time.Second)})
}

// Logout 注销当前会话。
func (a *Accounts) Logout(ctx context.Context, aud auth.Audience, userID, current int64) error {
	err := affected(a.store.DeleteSession(ctx, db.DeleteSessionParams{ID: current, UserID: userID, Audience: string(aud)}))
	if err == nil && a.Devices != nil {
		if rerr := a.Devices.ReleaseSession(ctx, current); rerr != nil {
			slog.WarnContext(ctx, "释放退出登录的设备失败", "err", rerr)
		}
	}
	return err
}

// RevokeSession 注销账号在一端的另一个会话。
func (a *Accounts) RevokeSession(ctx context.Context, aud auth.Audience, userID, id int64) error {
	err := a.revoke(ctx, userID, func(q *db.Queries) error {
		return affected(q.DeleteSession(ctx, db.DeleteSessionParams{ID: id, UserID: userID, Audience: string(aud)}))
	})
	if err == nil && a.Devices != nil {
		if rerr := a.Devices.ReleaseSession(ctx, id); rerr != nil {
			slog.WarnContext(ctx, "释放注销会话的设备失败", "err", rerr)
		}
	}
	return err
}

// RevokeOtherSessions 注销账号在一端除 current 以外的全部会话。
func (a *Accounts) RevokeOtherSessions(ctx context.Context, aud auth.Audience, userID, current int64) error {
	err := a.revoke(ctx, userID, func(q *db.Queries) error {
		return q.DeleteOtherSessions(ctx, db.DeleteOtherSessionsParams{UserID: userID, Audience: string(aud), ID: current})
	})
	if err == nil && a.Devices != nil {
		if rerr := a.Devices.ReleaseOtherSessions(ctx, userID, current); rerr != nil {
			slog.WarnContext(ctx, "释放其他设备失败", "err", rerr)
		}
	}
	return err
}

// UserSessions 返回账号在两端的有效会话，供管理员查看。
func (a *Accounts) UserSessions(ctx context.Context, userID int64) ([]db.ListUserSessionsRow, error) {
	return a.store.ListUserSessions(ctx, db.ListUserSessionsParams{UserID: userID, Now: time.Now().UTC().Truncate(time.Second)})
}

// RevokeUserSession 由管理员注销账号的一个会话。
func (a *Accounts) RevokeUserSession(ctx context.Context, userID, id int64) error {
	err := a.revoke(ctx, userID, func(q *db.Queries) error {
		return affected(q.DeleteSessionOfUser(ctx, db.DeleteSessionOfUserParams{ID: id, UserID: userID}))
	})
	if err == nil && a.Devices != nil {
		if rerr := a.Devices.ReleaseSession(ctx, id); rerr != nil {
			slog.WarnContext(ctx, "释放被注销会话的设备失败", "err", rerr)
		}
	}
	return err
}

// RevokeUserSessions 由管理员注销账号的全部会话。
func (a *Accounts) RevokeUserSessions(ctx context.Context, userID int64) error {
	err := a.revoke(ctx, userID, func(q *db.Queries) error { return q.DeleteUserSessions(ctx, userID) })
	if err == nil && a.Devices != nil {
		if rerr := a.Devices.ReleaseUser(ctx, userID); rerr != nil {
			slog.WarnContext(ctx, "释放用户全部设备失败", "err", rerr)
		}
	}
	return err
}

// revoke 注销会话并作废尚未使用的登录凭据，被注销的设备可能已经生成了登录链接。
// 先锁定用户，与正在用登录链接建立的会话互斥。
func (a *Accounts) revoke(ctx context.Context, userID int64, remove func(q *db.Queries) error) error {
	return a.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if _, err := q.LockUser(ctx, userID); err != nil {
			return notFound(err)
		}
		if err := remove(q); err != nil {
			return err
		}
		return discardCredentials(ctx, q, userID)
	})
}

// revokeLogins 注销账号在两端的全部会话，并作废尚未使用的登录凭据。
func revokeLogins(ctx context.Context, q *db.Queries, userID int64) error {
	if err := q.DeleteUserSessions(ctx, userID); err != nil {
		return err
	}
	return discardCredentials(ctx, q, userID)
}

// discardCredentials 作废尚未使用的登录链接、Telegram 绑定码和发到当前邮箱的验证码。
func discardCredentials(ctx context.Context, q *db.Queries, userID int64) error {
	if err := q.DeleteUserLoginTokens(ctx, userID); err != nil {
		return err
	}
	if err := q.DeleteTelegramBindCode(ctx, userID); err != nil {
		return err
	}
	return q.DeleteUserEmailCodes(ctx, userID)
}

// PurgeExpired 删除过期的会话、登录令牌和验证码。
func (a *Accounts) PurgeExpired(ctx context.Context) error {
	now := time.Now().UTC()
	for _, purge := range []func(context.Context, time.Time) (int64, error){
		a.store.PurgeSessions, a.store.PurgeLoginTokens, a.store.PurgeEmailCodes,
	} {
		if err := deleteInBatches(func() (int64, error) { return purge(ctx, now) }); err != nil {
			return err
		}
	}
	return nil
}
