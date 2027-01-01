package legacy

import (
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"goboard/internal/api/session"
	"goboard/internal/auth"
	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/service"
	"goboard/internal/store/db"
)

func (h *Handler) info(c *gin.Context) {
	u := current(c)
	planName, err := h.Accounts.PlanName(c.Request.Context(), u)
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, legacyUser(*u, planName))
}

func (h *Handler) subscribeURL(u *db.User) string {
	s := h.Settings.Get()
	if link := s.SubscribeURL(u.SubscribeToken); link != "" {
		return link
	}
	return s.SubscribePath(u.SubscribeToken)
}

func resetDay(t *time.Time) any {
	if t == nil {
		return nil
	}
	days := int(time.Until(*t).Hours() / 24)
	if days < 0 {
		days = 0
	}
	return days
}

// legacySubscribeURL 返回旧 App 期望的 /api/v1/client/subscribe?token= 地址。
// 该路由由 compat.legacy_subscribe 挂载；SiteURL 为空时回退到当前请求域名。
func legacySubscribeURL(c *gin.Context, siteURL, token string) string {
	base := strings.TrimSpace(siteURL)
	if base == "" {
		scheme := "http"
		if c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https") {
			scheme = "https"
		}
		base = scheme + "://" + c.Request.Host
	}
	return strings.TrimRight(base, "/") + "/api/v1/client/subscribe?token=" + url.QueryEscape(token)
}

func (h *Handler) getSubscribe(c *gin.Context) {
	u := current(c)
	ctx := c.Request.Context()
	link := h.subscribeURL(u)
	if h.Compat.LegacySubscribe {
		link = legacySubscribeURL(c, h.Settings.Get().Site.SiteURL, u.SubscribeToken)
	}
	data := gin.H{
		"plan_id":          u.PlanID,
		"token":            u.SubscribeToken,
		"expired_at":       unixPtr(u.ExpiredAt),
		"u":                u.Upload,
		"d":                u.Download,
		"transfer_enable":  u.TrafficLimit,
		"device_limit":     u.DeviceLimit,
		"email":            u.Email,
		"uuid":             u.Uuid,
		"alive_ip":         0,
		"subscribe_url":    link,
		"reset_day":        resetDay(u.NextResetAt),
		"allow_new_period": 0,
	}
	if h.Tracker != nil {
		data["alive_ip"] = h.Tracker.DeviceCounts()[u.ID]
	}
	if h.Devices != nil {
		if limit, err := h.Devices.EffectiveLimit(ctx, u.ID); err == nil {
			data["device_limit"] = limit
		}
	}
	if u.PlanID != nil {
		if plan, err := h.Store.PlanByID(ctx, *u.PlanID); err == nil {
			data["plan"] = legacyPlan(plan)
			if plan.Renewable {
				data["allow_new_period"] = 1
			}
		}
	}
	c.Header("Cache-Control", "no-store")
	ok(c, data)
}

func (h *Handler) getStat(c *gin.Context) {
	u := current(c)
	ctx := c.Request.Context()
	userID := u.ID
	orders, err := h.Store.CountUserOrders(ctx, db.CountUserOrdersParams{UserID: &userID, Status: billing.OrderPending})
	if err != nil {
		fail(c, err)
		return
	}
	tickets, err := h.Store.CountTickets(ctx, db.CountTicketsParams{UserID: &userID, Status: string(service.TicketOpen)})
	if err != nil {
		fail(c, err)
		return
	}
	invitees, err := h.Store.CountInvitees(ctx, &userID)
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, []int64{orders, tickets, invitees})
}

func (h *Handler) checkLogin(c *gin.Context) {
	u := current(c)
	data := gin.H{"is_login": true}
	if u.IsAdmin {
		data["is_admin"] = true
	}
	ok(c, data)
}

func (h *Handler) planFetch(c *gin.Context) {
	u := current(c)
	ctx := c.Request.Context()
	if id, okID := number(input(c), "id"); okID && id > 0 {
		offer, err := h.Orders.Offer(ctx, u, id)
		if err != nil {
			fail(c, err)
			return
		}
		ok(c, legacyPlan(offer.Plan))
		return
	}
	offers, err := h.Orders.Offers(ctx, u)
	if err != nil {
		fail(c, err)
		return
	}
	out := make([]gin.H, len(offers))
	for i := range offers {
		out[i] = legacyPlan(offers[i].Plan)
	}
	ok(c, out)
}

func page(c *gin.Context, defaultSize int32) httpx.Page {
	current, size := int64(1), int64(defaultSize)
	if n, ok := number(input(c), "current"); ok && n > 0 {
		current = n
	}
	if n, ok := number(input(c), "pageSize"); ok && n > 0 {
		size = n
	} else if n, ok := number(input(c), "page_size"); ok && n > 0 {
		size = n
	}
	if size < 1 {
		size = 1
	}
	if size > 100 {
		size = 100
	}
	if current > 10_000 {
		current = 10_000
	}
	return httpx.Page{Limit: int32(size), Offset: int32((current - 1) * size)}
}

func (h *Handler) noticeFetch(c *gin.Context) {
	in := input(c)
	ctx := c.Request.Context()
	if id, okID := number(in, "id"); okID && id > 0 {
		n, err := h.Notices.VisibleByID(ctx, id)
		if err != nil {
			fail(c, err)
			return
		}
		ok(c, noticeMap(n))
		return
	}
	p := page(c, 5)
	rows, total, err := h.Notices.Visible(ctx, p)
	if err != nil {
		fail(c, err)
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, row := range rows {
		n, err := h.Notices.VisibleByID(ctx, row.ID)
		if err != nil {
			continue
		}
		items = append(items, noticeMap(n))
	}
	c.JSON(http.StatusOK, gin.H{"data": items, "total": total})
}

func noticeMap(n db.Notice) gin.H {
	return gin.H{
		"id":         n.ID,
		"title":      n.Title,
		"content":    n.Content,
		"img_url":    n.ImageUrl,
		"image_url":  n.ImageUrl,
		"tags":       legacyNoticeTags(n.Tags),
		"show":       boolInt(n.Visible),
		"created_at": n.CreatedAt.Unix(),
		"updated_at": n.UpdatedAt.Unix(),
	}
}

// couponCheck 预检优惠券，不消耗次数。成功返回优惠券完整字段，失败返回带
// message 的错误供 App 直接显示。
func (h *Handler) couponCheck(c *gin.Context) {
	in := input(c)
	code := strings.TrimSpace(text(in, "code"))
	if code == "" {
		fail(c, httpx.Invalid("优惠券码不能为空"))
		return
	}
	if h.Coupons == nil {
		fail(c, httpx.Invalid("优惠券服务不可用"))
		return
	}
	planID, _ := number(in, "plan_id")
	cp, err := h.Coupons.Check(c.Request.Context(), current(c).ID, code, planID)
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, legacyCoupon(*cp))
}

func (h *Handler) changePassword(c *gin.Context) {
	in := input(c)
	oldPass, newPass := text(in, "old_password"), text(in, "new_password")
	if oldPass == "" {
		malformed(c, "old_password", "旧密码不能为空")
		return
	}
	if newPass == "" {
		malformed(c, "new_password", "新密码不能为空")
		return
	}
	if _, err := h.Accounts.ChangePassword(c.Request.Context(), auth.AudienceUser, current(c), oldPass, newPass, true, session.ClientOf(c)); err != nil {
		fail(c, err)
		return
	}
	ok(c, true)
}

func (h *Handler) update(c *gin.Context) {
	in := input(c)
	u := current(c)
	expire, traffic := u.RemindExpire, u.RemindTraffic
	if _, ok := in["remind_expire"]; ok {
		expire = boolean(in, "remind_expire")
	}
	if _, ok := in["remind_traffic"]; ok {
		traffic = boolean(in, "remind_traffic")
	}
	if err := h.Accounts.SetReminders(c.Request.Context(), u.ID, expire, traffic); err != nil {
		fail(c, err)
		return
	}
	ok(c, true)
}

func (h *Handler) unbindTelegram(c *gin.Context) {
	if err := h.Accounts.UnbindTelegram(c.Request.Context(), current(c).ID); err != nil {
		fail(c, err)
		return
	}
	ok(c, true)
}

func (h *Handler) inviteFetch(c *gin.Context) {
	u := current(c)
	overview, err := h.Invites.Overview(c.Request.Context(), u)
	if err != nil {
		fail(c, err)
		return
	}
	codes := make([]gin.H, len(overview.Codes))
	for i, code := range overview.Codes {
		codes[i] = gin.H{
			"code":       code.Code,
			"user_id":    u.ID,
			"status":     boolInt(code.UsedAt != nil),
			"created_at": code.CreatedAt.Unix(),
			"used_at":    unixPtr(code.UsedAt),
		}
	}
	ok(c, gin.H{
		"codes": codes,
		"stat": []int64{
			overview.Invitees, overview.Earned, overview.Pending,
			int64(overview.Percent), u.CommissionBalance,
		},
	})
}

func (h *Handler) getQuickLoginURL(c *gin.Context) {
	u := current(c)
	if currentSession(c) == 0 {
		fail(c, httpx.Invalid("旧版会话不支持快捷登录，请先重新登录"))
		return
	}
	redirect := text(input(c), "redirect")
	if !strings.HasPrefix(redirect, "/") {
		redirect = ""
	}
	path, _, err := h.Accounts.QuickLogin(c.Request.Context(), service.Actor{UserID: u.ID, SessionID: currentSession(c)}, redirect)
	if err != nil {
		fail(c, err)
		return
	}
	base := h.Settings.Get().Site.SiteURL
	if base == "" {
		base = "http://" + c.Request.Host
	}
	ok(c, base+path)
}

func (h *Handler) activeSessions(c *gin.Context) {
	u := current(c)
	rows, err := h.Accounts.Sessions(c.Request.Context(), auth.AudienceUser, u.ID)
	if err != nil {
		fail(c, err)
		return
	}
	out := make(map[string]gin.H, len(rows))
	for _, row := range rows {
		out[strconv.FormatInt(row.ID, 10)] = gin.H{
			"id":       row.ID,
			"ip":       row.Ip,
			"ua":       row.UserAgent,
			"login_at": row.CreatedAt.Unix(),
			"last_at":  row.LastSeenAt.Unix(),
		}
	}
	ok(c, out)
}

func (h *Handler) removeActiveSession(c *gin.Context) {
	if isLegacySession(c) {
		fail(c, httpx.Invalid("旧版会话请在原面板注销，或重新登录后管理"))
		return
	}
	id, okID := number(input(c), "session_id")
	if !okID || id <= 0 {
		fail(c, httpx.Invalid("会话不存在"))
		return
	}
	if err := h.Accounts.RevokeSession(c.Request.Context(), auth.AudienceUser, current(c).ID, id); err != nil {
		fail(c, err)
		return
	}
	ok(c, true)
}

func (h *Handler) orderFetch(c *gin.Context) {
	u := current(c)
	in := input(c)
	status := -1
	if raw, present := in["status"]; present && raw != nil {
		n, ok := number(in, "status")
		if !ok || n < 0 || n > 2 {
			c.JSON(http.StatusOK, gin.H{"data": []gin.H{}, "total": 0})
			return
		}
		status = int(n)
	}
	// V2Board 按 created_at 倒序返回；GoBoard 查询按 id 倒序。多取一些并在
	// 返回页内按 created_at 重排，保证 App 取的 data.first 是最新订单。
	rows, total, err := h.Orders.UserOrders(c.Request.Context(), u.ID, "", page(c, 100))
	if err != nil {
		fail(c, err)
		return
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].CreatedAt.Equal(rows[j].CreatedAt) {
			return rows[i].ID > rows[j].ID
		}
		return rows[i].CreatedAt.After(rows[j].CreatedAt)
	})
	if status >= 0 {
		filtered := rows[:0]
		for _, row := range rows {
			if legacyOrderStatus(row.Status) == status {
				filtered = append(filtered, row)
			}
		}
		rows = filtered
		total = int64(len(rows))
	}
	items := make([]gin.H, len(rows))
	for i := range rows {
		items[i] = legacyOrder(rows[i], u.Email)
	}
	c.JSON(http.StatusOK, gin.H{"data": items, "total": total})
}

// orderDetail 返回订单详情。App 会读取 trade_no/total_amount/handling_amount/
// discount_amount/status/cycle/created_at，并可能读取 plan。
func (h *Handler) orderDetail(c *gin.Context) {
	u := current(c)
	order, err := h.Orders.ByNo(c.Request.Context(), u.ID, text(input(c), "trade_no"))
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, legacyOrder(*order, u.Email))
}

func (h *Handler) orderPaymentMethods(c *gin.Context) {
	methods, err := h.Payments.List(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	out := make([]gin.H, 0, len(methods))
	for _, m := range methods {
		if !m.Enabled {
			continue
		}
		out = append(out, gin.H{
			"id":                   m.ID,
			"name":                 m.Name,
			"payment":              legacyGatewayName(m.Payment.Gateway),
			"icon":                 m.IconUrl,
			"handling_fee_fixed":   m.FeeFixed,
			"handling_fee_percent": fmt.Sprintf("%.2f", float64(m.FeeRate)/100),
		})
	}
	ok(c, out)
}

func (h *Handler) orderSave(c *gin.Context) {
	in := input(c)
	planID, okID := number(in, "plan_id")
	if !okID || planID <= 0 {
		fail(c, httpx.Invalid("请选择套餐"))
		return
	}
	period := parsePeriod(text(in, "period"))
	if period == "" {
		malformed(c, "period", "购买周期不正确")
		return
	}
	ctx := c.Request.Context()
	u := current(c)
	req := service.OrderRequest{PlanID: planID, Period: period, CouponCode: text(in, "coupon_code")}
	quote, err := h.Orders.Preview(ctx, u.ID, c.ClientIP(), req)
	if err != nil {
		fail(c, err)
		return
	}
	orderNo, err := h.Orders.Create(ctx, u.ID, c.ClientIP(), service.NewOrder{
		OrderRequest: req,
		Expected: service.ExpectedQuote{
			Type: quote.Type, Price: quote.Price, CouponDiscount: quote.CouponDiscount,
			UserDiscount: quote.UserDiscount, Surplus: quote.Surplus,
		},
		IdempotencyKey: uuid.NewString(),
		Source:         "legacy",
		RawUA:          c.Request.UserAgent(),
	})
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, orderNo)
}

func (h *Handler) orderCheckout(c *gin.Context) {
	in := input(c)
	tradeNo := text(in, "trade_no")
	if tradeNo == "" {
		fail(c, httpx.Invalid("订单不存在"))
		return
	}
	ctx, u := c.Request.Context(), current(c)
	order, err := h.Orders.ByNo(ctx, u.ID, tradeNo)
	if err != nil {
		fail(c, err)
		return
	}
	// GoBoard 在 order/save 时就用余额抵扣；若余额/优惠足以覆盖订单，订单已经
	// 直接进入 processing（随后异步 completed），不再存在待支付。旧 App 仍会
	// 调用 checkout 并轮询 order/fetch，这里按 V2Board 的免费订单约定返回成功。
	if order.Status == billing.OrderCompleted || order.Status == billing.OrderProcessing {
		c.JSON(http.StatusOK, gin.H{"type": -1, "data": true})
		return
	}
	if order.Status != billing.OrderPending {
		fail(c, httpx.Invalid("订单不存在或已支付"))
		return
	}
	method, okMethod := number(in, "method")
	if !okMethod || method <= 0 {
		fail(c, httpx.Invalid("请选择支付方式"))
		return
	}
	offers, err := h.Payments.Offers(ctx, u.ID, tradeNo)
	if err != nil {
		fail(c, err)
		return
	}
	var payable int64
	found := false
	for _, offer := range offers {
		if offer.ID == method {
			payable, found = offer.Payable, true
			break
		}
	}
	if !found {
		fail(c, httpx.Invalid("支付方式不可用"))
		return
	}
	out, err := h.Payments.Checkout(ctx, u.ID, tradeNo, service.CheckoutRequest{PaymentID: method, Payable: payable})
	if err != nil {
		fail(c, err)
		return
	}
	// V2Board 的支付结果约定：0 = 二维码，1 = 跳转 URL。
	kind := 1
	if out.Kind == "qrcode" {
		kind = 0
	}
	c.JSON(http.StatusOK, gin.H{"type": kind, "data": out.Target})
}

func (h *Handler) orderCheck(c *gin.Context) {
	order, err := h.Orders.ByNo(c.Request.Context(), current(c).ID, text(input(c), "trade_no"))
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, legacyOrderStatus(order.Status))
}

func (h *Handler) orderCancel(c *gin.Context) {
	if err := h.Orders.CancelByNo(c.Request.Context(), current(c).ID, text(input(c), "trade_no")); err != nil {
		fail(c, err)
		return
	}
	ok(c, true)
}
