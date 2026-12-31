// Package staff 提供员工端接口：员工只能访问 inviter_id 指向自己的客户及其资源。
package staff

import (
	"cmp"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/auth"
	"goboard/internal/device"
	"goboard/internal/httpx"
	"goboard/internal/online"
	"goboard/internal/service"
	"goboard/internal/store/db"
)

type Handler struct {
	Accounts    *service.Accounts
	Devices     *device.Service
	Orders      *service.Orders
	Invites     *service.Invites
	Commissions *service.Commissions
	Withdrawals *service.Withdrawals
	Tickets     *service.Tickets
	SubSites    *service.SubSites
	Settings    *service.SettingsStore
	Tracker     *online.Tracker
}

func (h *Handler) Register(r *gin.RouterGroup) {
	s := &session.Handler{
		Audience: auth.AudienceStaff,
		// Admin tokens may use the Staff API with full scope. A Staff token
		// can never authenticate to the Admin API (audience is checked there).
		Audiences: []auth.Audience{auth.AudienceStaff, auth.AudienceAdmin},
		Accounts:  h.Accounts,
	}
	r.POST("/auth/login", httpx.Handler(s.Login).Gin)
	private := r.Group("", s.Require)
	private.GET("/profile", httpx.Handler(s.Profile).Gin)
	s.Register(private)

	private.GET("/dashboard", httpx.Handler(h.dashboard).Gin)
	private.GET("/clients", httpx.Handler(h.listClients).Gin)
	private.GET("/clients/:pubid", httpx.Handler(h.getClient).Gin)
	private.POST("/clients/:pubid/password", httpx.Handler(h.resetClientPassword).Gin)
	private.POST("/clients/:pubid/reset-subscription", httpx.Handler(h.resetClientSubscription).Gin)
	private.POST("/clients/:pubid/ban", httpx.Handler(h.setClientBanned).Gin)
	private.PUT("/clients/:pubid/notes", httpx.Handler(h.setClientNotes).Gin)
	private.GET("/clients/:pubid/devices", httpx.Handler(h.listDevices).Gin)
	private.DELETE("/clients/:pubid/devices/:device", httpx.Handler(h.kickDevice).Gin)

	private.POST("/users", httpx.Handler(h.createUser).Gin)
	private.POST("/users/batch", httpx.Handler(h.createUsersBatch).Gin)
	private.GET("/users/quota", httpx.Handler(h.userQuota).Gin)

	private.GET("/devices", httpx.Handler(h.listManagedDevices).Gin)
	private.POST("/devices/:id/kick", httpx.Handler(h.kickManagedDevice).Gin)
	private.DELETE("/devices/:id", httpx.Handler(h.kickManagedDevice).Gin)

	private.GET("/plans", httpx.Handler(h.listPlans).Gin)
	private.GET("/orders", httpx.Handler(h.listOrders).Gin)
	private.POST("/orders", httpx.Handler(h.createOrder).Gin)
	private.GET("/invites", httpx.Handler(h.invites).Gin)
	private.POST("/invites/generate", httpx.Handler(h.generateInvite).Gin)
	private.GET("/commissions", httpx.Handler(h.listCommissions).Gin)
	private.GET("/withdrawals", httpx.Handler(h.listWithdrawals).Gin)
	private.POST("/withdrawals", httpx.Handler(h.requestWithdrawal).Gin)
	private.GET("/tickets", httpx.Handler(h.listTickets).Gin)
	private.GET("/tickets/:id", httpx.Handler(h.getTicket).Gin)
	private.POST("/tickets/:id/reply", httpx.Handler(h.replyTicket).Gin)
	private.POST("/tickets/:id/close", httpx.Handler(h.closeTicket).Gin)
	private.GET("/sub-sites", httpx.Handler(h.listSubSites).Gin)
}

// staffScope returns the inviter scope used by staff-facing services. Zero is
// the explicit Admin full-scope sentinel: it disables inviter filters while
// still excluding administrator and staff accounts from customer views.
func staffScope(c *gin.Context) int64 {
	if session.IsAdmin(c) {
		return 0
	}
	return session.Current(c).ID
}

func (h *Handler) listClients(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	filter := service.StaffClientFilter{Query: c.Query("q"), Status: c.Query("status")}
	if s := c.Query("plan_id"); s != "" {
		id, parseErr := strconv.ParseInt(s, 10, 64)
		if parseErr != nil || id <= 0 {
			return nil, httpx.Invalid("套餐不正确")
		}
		filter.PlanID = &id
	}
	items, total, err := h.Accounts.StaffClientList(c.Request.Context(), staffScope(c), filter, page)
	if err != nil {
		return nil, err
	}
	if h.Tracker != nil {
		counts := h.Tracker.DeviceCounts()
		for i := range items {
			items[i].OnlineDevices = counts[items[i].UserID]
		}
	}
	return httpx.List[db.StaffClient]{Items: items, Total: total}, nil
}

func (h *Handler) getClient(c *gin.Context) (any, error) {
	pubid, err := parsePubID(c)
	if err != nil {
		return nil, err
	}
	detail, err := h.Accounts.StaffClientDetail(c.Request.Context(), staffScope(c), pubid)
	if err != nil {
		return nil, err
	}
	if h.Tracker != nil {
		detail.OnlineDevices = h.Tracker.Devices(detail.UserID)
	}
	return detail, nil
}

func parsePubID(c *gin.Context) (int64, error) {
	pubid, err := strconv.ParseInt(c.Param("pubid"), 10, 64)
	if err != nil || pubid <= 0 {
		return 0, httpx.Invalid("客户编号不正确")
	}
	return pubid, nil
}

// resolveClient resolves a public (or legacy internal) client reference to its
// internal ID. The called service still applies inviter_id in SQL before every
// read or write.
func (h *Handler) resolveClient(c *gin.Context) (int64, error) {
	pubid, err := parsePubID(c)
	if err != nil {
		return 0, err
	}
	userID, err := h.Accounts.ResolveUserID(c.Request.Context(), pubid)
	if err != nil {
		return 0, httpx.ErrNotFound
	}
	return userID, nil
}

func (h *Handler) resetClientPassword(c *gin.Context) (any, error) {
	userID, err := h.resolveClient(c)
	if err != nil {
		return nil, err
	}
	password, err := h.Accounts.StaffClientResetPassword(c.Request.Context(), session.ActorOf(c), staffScope(c), userID)
	if err != nil {
		return nil, err
	}
	c.Header("Cache-Control", "no-store")
	return gin.H{"password": password}, nil
}

func (h *Handler) resetClientSubscription(c *gin.Context) (any, error) {
	userID, err := h.resolveClient(c)
	if err != nil {
		return nil, err
	}
	token, err := h.Accounts.StaffClientResetSubscription(c.Request.Context(), session.ActorOf(c), staffScope(c), userID)
	if err != nil {
		return nil, err
	}
	c.Header("Cache-Control", "no-store")
	settings := h.Settings.Get()
	return gin.H{"subscribe_url": cmp.Or(settings.SubscribeURL(token), settings.SubscribePath(token))}, nil
}

func (h *Handler) setClientBanned(c *gin.Context) (any, error) {
	userID, err := h.resolveClient(c)
	if err != nil {
		return nil, err
	}
	in, err := httpx.Bind[struct {
		Banned bool `json:"banned"`
	}](c)
	if err != nil {
		return nil, err
	}
	if err := h.Accounts.StaffClientSetBanned(c.Request.Context(), session.ActorOf(c), staffScope(c), userID, in.Banned); err != nil {
		return nil, err
	}
	return nil, nil
}

func (h *Handler) setClientNotes(c *gin.Context) (any, error) {
	userID, err := h.resolveClient(c)
	if err != nil {
		return nil, err
	}
	in, err := httpx.Bind[struct {
		Remarks string `json:"remarks"`
	}](c)
	if err != nil {
		return nil, err
	}
	if err := h.Accounts.StaffClientSetNotes(c.Request.Context(), session.ActorOf(c), staffScope(c), userID, in.Remarks); err != nil {
		return nil, err
	}
	return nil, nil
}

func (h *Handler) listDevices(c *gin.Context) (any, error) {
	userID, err := h.resolveClient(c)
	if err != nil {
		return nil, err
	}
	if h.Devices == nil {
		return device.List{Items: []device.Device{}}, nil
	}
	return h.Devices.ListForStaff(c.Request.Context(), staffScope(c), userID, "")
}

func (h *Handler) kickDevice(c *gin.Context) (any, error) {
	userID, err := h.resolveClient(c)
	if err != nil {
		return nil, err
	}
	deviceID, err := strconv.ParseInt(c.Param("device"), 10, 64)
	if err != nil || deviceID <= 0 {
		return nil, httpx.Invalid("设备编号不正确")
	}
	if h.Devices == nil {
		return nil, httpx.ErrNotFound
	}
	if err := h.Devices.KickForStaff(c.Request.Context(), staffScope(c), userID, deviceID); err != nil {
		return nil, err
	}
	return nil, nil
}

type planOption struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func (h *Handler) createUser(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.StaffCreateUserInput](c)
	if err != nil {
		return nil, err
	}
	if session.IsAdmin(c) && in.InviterID != nil {
		inviterID, resolveErr := h.Accounts.ResolveUserID(c.Request.Context(), *in.InviterID)
		if resolveErr != nil {
			return nil, httpx.Invalid("邀请人不存在")
		}
		in.InviterID = &inviterID
	}
	staffID := staffScope(c)
	user, err := h.Accounts.StaffCreateUser(c.Request.Context(), session.ActorOf(c), staffID, in)
	if err != nil {
		return nil, err
	}
	c.Header("Cache-Control", "no-store")
	return user, nil
}

func (h *Handler) createUsersBatch(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.StaffBatchCreateInput](c)
	if err != nil {
		return nil, err
	}
	if session.IsAdmin(c) && in.InviterID != nil {
		inviterID, resolveErr := h.Accounts.ResolveUserID(c.Request.Context(), *in.InviterID)
		if resolveErr != nil {
			return nil, httpx.Invalid("邀请人不存在")
		}
		in.InviterID = &inviterID
	}
	httpx.AllowSlow(c, service.GenerateTimeout+10*time.Second)
	users, err := h.Accounts.StaffCreateUsers(c.Request.Context(), session.ActorOf(c), staffScope(c), in)
	if err != nil {
		return nil, err
	}
	c.Header("Cache-Control", "no-store")
	return users, nil
}

func (h *Handler) userQuota(c *gin.Context) (any, error) {
	return h.Accounts.StaffUserQuota(c.Request.Context(), staffScope(c))
}

func (h *Handler) listManagedDevices(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	if h.Devices == nil {
		return httpx.List[device.StaffDevice]{Items: []device.StaffDevice{}}, nil
	}
	items, total, err := h.Devices.ListAllForStaff(c.Request.Context(), staffScope(c),
		device.StaffDeviceFilter{Query: c.Query("q"), Status: c.Query("status")}, page)
	if err != nil {
		return nil, err
	}
	if h.Tracker != nil {
		counts := h.Tracker.DeviceCounts()
		for i := range items {
			items[i].OnlineDevices = counts[items[i].UserID]
		}
	}
	return httpx.List[device.StaffDevice]{Items: items, Total: total}, nil
}

func (h *Handler) kickManagedDevice(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	if h.Devices == nil {
		return nil, httpx.ErrNotFound
	}
	if err := h.Devices.KickForStaffDevice(c.Request.Context(), staffScope(c), id); err != nil {
		return nil, err
	}
	return nil, nil
}

func (h *Handler) createOrder(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.StaffOrderInput](c)
	if err != nil {
		return nil, err
	}
	if in.UserID <= 0 {
		return nil, httpx.Invalid("客户编号不正确")
	}
	userID, err := h.Accounts.ResolveUserID(c.Request.Context(), in.UserID)
	if err != nil {
		return nil, httpx.ErrNotFound
	}
	no, err := h.Orders.StaffCreateOrder(c.Request.Context(), session.ActorOf(c), staffScope(c), userID, in)
	if err != nil {
		return nil, err
	}
	return gin.H{"order_no": no}, nil
}

func (h *Handler) listPlans(c *gin.Context) (any, error) {
	offers, err := h.Orders.PublicOffers(c.Request.Context())
	if err != nil {
		return nil, err
	}
	if h.SubSites != nil && !session.IsAdmin(c) {
		sites, siteErr := h.SubSites.ForStaff(c.Request.Context(), staffScope(c))
		if siteErr != nil {
			return nil, siteErr
		}
		for _, site := range sites {
			allowed := site.Permissions.AllowedPlanIDs
			if len(allowed) == 0 {
				continue
			}
			keep := make(map[int64]struct{}, len(allowed))
			for _, id := range allowed {
				keep[id] = struct{}{}
			}
			filtered := make([]service.PlanOffer, 0, len(offers))
			for _, offer := range offers {
				if _, ok := keep[offer.ID]; ok {
					filtered = append(filtered, offer)
				}
			}
			offers = filtered
		}
	}
	out := make([]planOption, len(offers))
	for i, offer := range offers {
		out[i] = planOption{ID: offer.ID, Name: offer.Name}
	}
	return out, nil
}

func (h *Handler) listOrders(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	status, err := service.StaffOrderStatusFilter(c.Query("status"))
	if err != nil {
		return nil, err
	}
	ref := cmp.Or(c.Query("client"), c.Query("user_id"))
	var clientID int64
	if ref != "" {
		pubid, parseErr := strconv.ParseInt(ref, 10, 64)
		if parseErr != nil || pubid <= 0 {
			return nil, httpx.Invalid("客户编号不正确")
		}
		detail, detailErr := h.Accounts.StaffClientDetail(c.Request.Context(), staffScope(c), pubid)
		if detailErr != nil {
			return nil, httpx.ErrNotFound
		}
		clientID = detail.UserID
	}
	items, total, err := h.Orders.StaffOrders(c.Request.Context(), staffScope(c), service.StaffOrderFilter{
		Status: status, ClientID: clientID,
	}, page)
	if err != nil {
		return nil, err
	}
	return httpx.List[service.StaffOrder]{Items: items, Total: total}, nil
}

func (h *Handler) dashboard(c *gin.Context) (any, error) {
	user := session.Current(c)
	stats, err := h.Accounts.StaffDashboard(c.Request.Context(), staffScope(c), time.Now())
	if err != nil {
		return nil, err
	}
	overview, err := h.Invites.Overview(c.Request.Context(), user)
	if err != nil {
		return nil, err
	}
	inviteCode := ""
	for _, code := range overview.Codes {
		if code.UsedAt == nil {
			inviteCode = code.Code
			break
		}
	}
	settings := h.Settings.Get()
	return gin.H{
		"total_clients": stats.TotalClients, "new_today": stats.NewToday, "new_this_month": stats.NewThisMonth,
		"active_clients": stats.ActiveClients, "month_revenue": stats.MonthRevenue, "total_revenue": stats.TotalRevenue,
		"pending_orders": stats.PendingOrders, "waiting_tickets": stats.WaitingTickets,
		"commission_balance": user.CommissionBalance, "commission_pending": overview.Pending,
		"commission_earned": overview.Earned, "invite_code": inviteCode,
		"invitee_count": overview.Invitees, "code_limit": overview.CodeLimit, "withdrawal_pending": overview.Withdrawing,
		"site_url": settings.Site.SiteURL,
	}, nil
}

type inviteCode struct {
	Code      string    `json:"code"`
	Visits    int64     `json:"visits"`
	CreatedAt time.Time `json:"created_at"`
	Used      bool      `json:"used"`
}

func (h *Handler) invites(c *gin.Context) (any, error) {
	user := session.Current(c)
	o, err := h.Invites.Overview(c.Request.Context(), user)
	if err != nil {
		return nil, err
	}
	codes := make([]inviteCode, len(o.Codes))
	for i, code := range o.Codes {
		codes[i] = inviteCode{Code: code.Code, Visits: code.Visits, CreatedAt: code.CreatedAt, Used: code.UsedAt != nil}
	}
	settings := h.Settings.Get()
	return gin.H{
		"codes": codes, "code_limit": o.CodeLimit, "code_reusable": o.Reusable, "invitee_count": o.Invitees,
		"commission_balance": user.CommissionBalance, "earned": o.Earned, "pending": o.Pending,
		"commission_rate": o.Percent, "first_order_only": o.FirstOnly, "hold_days": o.HoldDays,
		"auto_confirm": o.AutoConfirm, "withdrawal_pending": o.Withdrawing,
		"withdraw_enabled": settings.Invite.WithdrawEnabled, "withdraw_min": settings.Invite.WithdrawMin,
		"withdraw_methods": settings.Invite.WithdrawMethods, "site_url": settings.Site.SiteURL,
	}, nil
}

func (h *Handler) generateInvite(c *gin.Context) (any, error) {
	return nil, h.Invites.Generate(c.Request.Context(), session.Current(c).ID)
}

type commission struct {
	ID          int64     `json:"id"`
	Level       int8      `json:"level"`
	Email       string    `json:"email"`
	OrderNo     string    `json:"order_no"`
	OrderAmount int64     `json:"order_amount"`
	Amount      int64     `json:"amount"`
	CreatedAt   time.Time `json:"created_at"`
}

func (h *Handler) listCommissions(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	rows, total, err := h.Commissions.StaffLogs(c.Request.Context(), staffScope(c), page)
	if err != nil {
		return nil, err
	}
	items := make([]commission, len(rows))
	for i, r := range rows {
		items[i] = commission{r.ID, r.Level, r.BuyerEmail, r.OrderNo, r.OrderAmount, r.Amount, r.CreatedAt}
	}
	return httpx.List[commission]{Items: items, Total: total}, nil
}

type withdrawal struct {
	ID       int64  `json:"id"`
	Amount   int64  `json:"amount"`
	Method   string `json:"method"`
	Account  string `json:"account"`
	Status   string `json:"status"`
	Note     string `json:"note"`
	TicketID int64  `json:"ticket_id"`
	// Email is populated for the Admin full-scope list.
	Email      string     `json:"email,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	ReviewedAt *time.Time `json:"reviewed_at"`
}

func (h *Handler) listWithdrawals(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	if session.IsAdmin(c) {
		rows, total, err := h.Withdrawals.List(c.Request.Context(), "", "", page)
		if err != nil {
			return nil, err
		}
		items := make([]withdrawal, len(rows))
		for i := range rows {
			r := &rows[i].Withdrawal
			items[i] = withdrawal{r.ID, r.Amount, r.Method, r.Account, r.Status, r.Note, r.TicketID, rows[i].Email, r.CreatedAt, r.ReviewedAt}
		}
		return httpx.List[withdrawal]{Items: items, Total: total}, nil
	}
	rows, total, err := h.Withdrawals.Own(c.Request.Context(), session.Current(c).ID, page)
	if err != nil {
		return nil, err
	}
	items := make([]withdrawal, len(rows))
	for i, r := range rows {
		items[i] = withdrawal{r.ID, r.Amount, r.Method, r.Account, r.Status, r.Note, r.TicketID, "", r.CreatedAt, r.ReviewedAt}
	}
	return httpx.List[withdrawal]{Items: items, Total: total}, nil
}

func (h *Handler) requestWithdrawal(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.WithdrawalInput](c)
	if err != nil {
		return nil, err
	}
	ticketID, err := h.Withdrawals.Request(c.Request.Context(), session.ActorOf(c), httpx.RequestLanguage(c), in)
	if err != nil {
		return nil, err
	}
	return gin.H{"ticket_id": ticketID}, nil
}

func (h *Handler) listTickets(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	items, total, err := h.Tickets.StaffTickets(c.Request.Context(), staffScope(c), c.Query("status"), c.Query("q"), page)
	if err != nil {
		return nil, err
	}
	return httpx.List[service.StaffTicket]{Items: items, Total: total}, nil
}

func (h *Handler) getTicket(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	after, err := httpx.After(c)
	if err != nil {
		return nil, err
	}
	ticket, rows, err := h.Tickets.StaffTicketDetail(c.Request.Context(), staffScope(c), id, after)
	if err != nil {
		return nil, err
	}
	messages := make([]gin.H, len(rows))
	for i, r := range rows {
		messages[i] = gin.H{"id": r.ID, "from_admin": r.FromAdmin, "content": r.Content, "created_at": r.CreatedAt}
	}
	return gin.H{"ticket": ticket, "messages": messages}, nil
}

func (h *Handler) replyTicket(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	in, err := httpx.Bind[struct {
		RequestID service.RequestID `json:"request_id"`
		Content   string            `json:"content"`
	}](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Tickets.StaffReplyTicketAs(c.Request.Context(), staffScope(c), session.Current(c).ID, id, in.RequestID, in.Content)
}

func (h *Handler) closeTicket(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.Tickets.StaffCloseTicket(c.Request.Context(), staffScope(c), id)
}

func (h *Handler) listSubSites(c *gin.Context) (any, error) {
	if h.SubSites == nil {
		return []service.StaffSubSite{}, nil
	}
	return h.SubSites.ForStaff(c.Request.Context(), staffScope(c))
}
