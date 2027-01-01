package auth

import (
	"errors"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// LegacyClaims 是 v3board 登录 token（auth_data）中的用户和会话编号。
type LegacyClaims struct {
	AccountID int64
	Session   string
}

type legacyJWTClaims struct {
	ID      int64  `json:"id"`
	Session string `json:"session"`
	jwt.RegisteredClaims
}

// ParseLegacyToken 解析 v3board 的 auth_data，即 Laravel 用 APP_KEY 签名的
// HS256 JWT（payload 为 {"id": 用户 ID, "session": 会话 GUID}）。
//
// 当 secret 与旧面板的 APP_KEY 相同时会校验签名；否则退回只解析 payload，
// 由调用方用 Redis 中 USER_SESSIONS_<id> 是否包含该 GUID 来确认会话仍然有效。
// 这样迁移站点即使没有把 GOBOARD_JWT_SECRET 设成旧 APP_KEY，老客户端也不会
// 立刻掉线；真正的登录凭据是 Redis 中不可预测的会话 GUID。返回的 verified
// 表示签名是否通过，供调用方按需记录诊断，但日志里不能出现 token。
func ParseLegacyToken(token string, secret []byte) (claims LegacyClaims, verified bool, err error) {
	token = trimBearer(token)
	if token == "" {
		return LegacyClaims{}, false, errors.New("缺少旧版登录凭据")
	}
	var parsed legacyJWTClaims
	if len(secret) > 0 {
		_, verr := jwt.ParseWithClaims(token, &parsed,
			func(*jwt.Token) (any, error) { return secret, nil },
			jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		)
		if verr == nil {
			if parsed.ID > 0 && parsed.Session != "" {
				return LegacyClaims{AccountID: parsed.ID, Session: parsed.Session}, true, nil
			}
		}
	}
	// 签名不匹配时只解析 payload，并仍然检查 exp（如果旧 token 带有）。
	var unverified legacyJWTClaims
	if _, _, err := jwt.NewParser().ParseUnverified(token, &unverified); err != nil {
		return LegacyClaims{}, false, errors.New("旧版登录凭据格式不正确")
	}
	if unverified.ExpiresAt != nil && !time.Now().Before(unverified.ExpiresAt.Time) {
		return LegacyClaims{}, false, errors.New("旧版登录凭据已过期")
	}
	if unverified.ID <= 0 || unverified.Session == "" {
		return LegacyClaims{}, false, errors.New("旧版登录凭据缺少用户或会话")
	}
	return LegacyClaims{AccountID: unverified.ID, Session: unverified.Session}, false, nil
}

func trimBearer(token string) string {
	token = strings.TrimSpace(token)
	if len(token) > 7 && strings.EqualFold(token[:7], "Bearer ") {
		return strings.TrimSpace(token[7:])
	}
	return token
}
