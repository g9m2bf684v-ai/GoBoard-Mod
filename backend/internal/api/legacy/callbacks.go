package legacy

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"goboard/internal/httpx"
	"goboard/internal/pay"
)

const (
	maxCallbackBody = 256 << 10
	maxTelegramBody = 256 << 10
)

func (h *Handler) registerCallbacks(r *gin.Engine) {
	// 旧支付平台保存的是 /api/v1/guest/payment/notify/{method}/{uuid}。
	// 这里先按迁移导入时保存的旧 uuid 找到 GoBoard 支付方式，再交给现有验签/入账逻辑。
	g := r.Group("/api/v1/guest")
	g.GET("/payment/notify/:method/:uuid", h.legacyPaymentNotify)
	g.POST("/payment/notify/:method/:uuid", h.legacyPaymentNotify)
	g.POST("/telegram/webhook", h.legacyTelegramWebhook)
}

func (h *Handler) legacyPaymentNotify(c *gin.Context) {
	token, okToken := h.legacyPaymentToken(c.Request.Context(), c.Param("method"), c.Param("uuid"))
	if !okToken {
		c.String(http.StatusNotFound, "fail")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxCallbackBody))
	if err != nil {
		c.String(http.StatusBadRequest, "fail")
		return
	}
	ack, err := h.Payments.Notify(c.Request.Context(), token, &pay.Notification{
		Method: c.Request.Method, Header: c.Request.Header, Query: c.Request.URL.Query(), Body: body,
	}, c.ClientIP())
	if err != nil {
		status := http.StatusInternalServerError
		if e, ok := errors.AsType[*httpx.Error](err); ok {
			status = e.Status
		} else {
			slog.WarnContext(c.Request.Context(), "处理旧版支付回调失败", "err", err)
		}
		c.String(status, "fail")
		return
	}
	c.String(http.StatusOK, ack)
}

// legacyPaymentToken 解析旧回调里的 method/uuid。迁移导入会保存 legacy_uuid 与
// legacy_method；对已经导入但没有旧字段的站点，退回到唯一同网关支付方式，
// 这不会绕过验签：后续仍由 Payments.Notify 校验支付平台签名。
func (h *Handler) legacyPaymentToken(ctx context.Context, method, uuid string) (string, bool) {
	if h.Store == nil || h.Payments == nil || uuid == "" {
		return "", false
	}
	var token string
	err := h.Store.DB.QueryRowContext(ctx, `SELECT token FROM payment WHERE legacy_uuid = ? AND legacy_method = ? LIMIT 1`, uuid, method).Scan(&token)
	if err == nil {
		return token, true
	}
	if !errors.Is(err, sql.ErrNoRows) {
		slog.WarnContext(ctx, "查询旧支付方式失败", "err", err)
		return "", false
	}
	err = h.Store.DB.QueryRowContext(ctx, `SELECT token FROM payment WHERE legacy_uuid = ? LIMIT 1`, uuid).Scan(&token)
	if err == nil {
		return token, true
	}
	if !errors.Is(err, sql.ErrNoRows) {
		slog.WarnContext(ctx, "查询旧支付方式失败", "err", err)
		return "", false
	}
	rows, err := h.Store.DB.QueryContext(ctx, `SELECT token FROM payment WHERE gateway = ? ORDER BY id LIMIT 2`, method)
	if err != nil {
		return "", false
	}
	defer rows.Close()
	tokens := make([]string, 0, 2)
	for rows.Next() {
		if err := rows.Scan(&token); err != nil {
			return "", false
		}
		tokens = append(tokens, token)
	}
	if len(tokens) == 1 {
		return tokens[0], true
	}
	return "", false
}

func (h *Handler) legacyTelegramWebhook(c *gin.Context) {
	s := h.Settings.Get()
	token := string(s.Telegram.BotToken)
	sum := md5.Sum([]byte(token))
	want := hex.EncodeToString(sum[:])
	got := c.Query("access_token")
	if token == "" || !s.Telegram.BotEnabled || h.Telegram == nil ||
		subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		c.Status(http.StatusNotFound)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxTelegramBody))
	if err == nil {
		if err := h.Telegram.Receive(c.Request.Context(), bytes.NewReader(body)); err != nil {
			slog.WarnContext(c.Request.Context(), "处理旧版 Telegram webhook 失败", "err", err)
		}
	}
	// Telegram 对非 200 会重试；应用层错误已经记录，这里始终确认。
	c.Status(http.StatusOK)
}
