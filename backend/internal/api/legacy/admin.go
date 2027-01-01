package legacy

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/httpx"
	"goboard/internal/service"
)

func (h *Handler) adminUserFetch(c *gin.Context) {
	filter := service.UserFilter{Query: text(input(c), "email")}
	rows, total, err := h.Users.List(c.Request.Context(), filter, "-id", page(c, 10))
	if err != nil {
		fail(c, err)
		return
	}
	items := make([]gin.H, len(rows))
	for i := range rows {
		item := legacyUser(rows[i].User, rows[i].PlanName)
		item["subscribe_url"] = h.subscribeURL(&rows[i].User)
		if h.Tracker != nil {
			item["alive_ip"] = h.Tracker.DeviceCounts()[rows[i].User.ID]
		}
		items[i] = item
	}
	c.JSON(http.StatusOK, gin.H{"data": items, "total": total})
}

func (h *Handler) adminUserGet(c *gin.Context) {
	id, okID := number(input(c), "id")
	if !okID || id <= 0 {
		fail(c, httpx.Invalid("参数错误"))
		return
	}
	user, err := h.Users.Get(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	item := legacyUser(user.User, user.PlanName)
	item["subscribe_url"] = h.subscribeURL(&user.User)
	item["is_staff"] = boolInt(user.IsStaff)
	item["invite_user"] = nil
	if user.User.InviterID != nil {
		if inviter, err := h.Store.UserByID(c.Request.Context(), *user.User.InviterID); err == nil {
			item["invite_user"] = legacyUser(inviter, "")
		}
	}
	ok(c, item)
}

func (h *Handler) adminPlanFetch(c *gin.Context) {
	rows, err := h.Store.ListPlans(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	items := make([]gin.H, len(rows))
	for i := range rows {
		item := legacyPlan(rows[i].Plan)
		item["count"] = rows[i].ActiveUserCount
		item["group_name"] = rows[i].GroupName
		items[i] = item
	}
	ok(c, items)
}

func (h *Handler) adminOrderFetch(c *gin.Context) {
	rows, total, err := h.Orders.List(c.Request.Context(), service.OrderFilter{}, page(c, 10))
	if err != nil {
		fail(c, err)
		return
	}
	items := make([]gin.H, len(rows))
	for i := range rows {
		item := legacyOrder(rows[i].Order, rows[i].Email)
		if rows[i].InviterEmail.Valid {
			item["inviter_email"] = rows[i].InviterEmail.String
		}
		items[i] = item
	}
	c.JSON(http.StatusOK, gin.H{"data": items, "total": total})
}

func (h *Handler) adminPaymentFetch(c *gin.Context) {
	rows, err := h.Store.DB.QueryContext(c.Request.Context(),
		`SELECT id, token, gateway, name, icon_url, enabled, sort, legacy_uuid, legacy_method, notify_origin, fee_fixed, fee_rate, created_at
		 FROM payment ORDER BY sort, id`)
	if err != nil {
		fail(c, err)
		return
	}
	defer rows.Close()
	site := h.Settings.Get().Site.SiteURL
	items := make([]gin.H, 0)
	for rows.Next() {
		var (
			id, feeFixed, feeRate         int64
			token, gateway, name, iconURL string
			legacyUUID, legacyMethod      string
			notifyOrigin                  string
			createdAt                     time.Time
			enabled                       bool
			sort                          int32
		)
		if err := rows.Scan(&id, &token, &gateway, &name, &iconURL, &enabled, &sort, &legacyUUID, &legacyMethod, &notifyOrigin, &feeFixed, &feeRate, &createdAt); err != nil {
			fail(c, err)
			return
		}
		method := legacyMethod
		if method == "" {
			method = gateway
		}
		uuid := legacyUUID
		if uuid == "" {
			uuid = token
		}
		origin := notifyOrigin
		if origin == "" {
			origin = site
		}
		notifyURL := ""
		if origin != "" {
			notifyURL = origin + "/api/v1/guest/payment/notify/" + method + "/" + uuid
		}
		items = append(items, gin.H{
			"id":                   id,
			"uuid":                 uuid,
			"legacy_uuid":          legacyUUID,
			"payment":              method,
			"gateway":              gateway,
			"legacy_method":        legacyMethod,
			"name":                 name,
			"icon":                 iconURL,
			"enable":               boolInt(enabled),
			"sort":                 sort,
			"notify_domain":        notifyOrigin,
			"notify_url":           notifyURL,
			"handling_fee_fixed":   feeFixed,
			"handling_fee_percent": float64(feeRate) / 100,
			"created_at":           createdAt.Unix(),
		})
	}
	if err := rows.Err(); err != nil {
		fail(c, err)
		return
	}
	ok(c, items)
}
