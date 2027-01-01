package legacy

import (
	"context"

	"github.com/gin-gonic/gin"

	"goboard/internal/compat"
	"goboard/internal/config"
	"goboard/internal/device"
	"goboard/internal/online"
	"goboard/internal/service"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// Handler 持有兼容层需要的 GoBoard 业务服务。所有服务实例与原生 API 共用，
// 兼容层不直接访问数据库凭据或绕过服务层鉴权。
type Handler struct {
	Accounts      *service.Accounts
	Subscriptions *service.Subscriptions
	Orders        *service.Orders
	Users         *service.Users
	Settings      *service.SettingsStore
	Notices       *service.Notices
	Knowledge     *service.Knowledge
	Invites       *service.Invites
	Telegram      *service.Telegram
	TelegramBot   *service.TelegramBot
	Payments      *service.Payments
	Coupons       *service.Coupons
	Devices       *device.Service
	Tracker       *online.Tracker
	Store         *store.Store
	Sessions      compat.SessionStore
	JWTSecret     []byte
	Compat        config.CompatConfig

	// userLookup 是测试注入点；生产环境使用 Store.UserByID。
	userLookup func(context.Context, int64) (*db.User, error)
}

// Register 按各自开关挂载兼容路由。v2board_api 只控制 passport/guest/user/admin
// 兼容接口；旧订阅地址和旧回调地址分别由 legacy_subscribe 与 legacy_callback 控制。
func (h *Handler) Register(r *gin.Engine) {
	if h.Compat.V2BoardAPI {
		h.registerV2Board(r)
	}
	if h.Compat.LegacyCallback {
		h.registerCallbacks(r)
	}
}

func (h *Handler) registerV2Board(r *gin.Engine) {
	p := r.Group("/api/v1/passport")
	p.POST("/auth/login", h.login)
	p.POST("/auth/register", h.register)
	p.POST("/auth/forget", h.forget)
	p.POST("/comm/sendEmailVerify", h.sendEmailVerify)
	p.POST("/comm/pv", h.pv)
	p.GET("/auth/token2Login", h.token2Login)

	g := r.Group("/api/v1/guest")
	g.GET("/comm/config", h.guestConfig)

	u := r.Group("/api/v1/user", h.requireUser)
	u.GET("/info", h.info)
	u.GET("/getSubscribe", h.getSubscribe)
	u.GET("/getStat", h.getStat)
	u.GET("/checkLogin", h.checkLogin)
	u.GET("/plan/fetch", h.planFetch)
	u.GET("/notice/fetch", h.noticeFetch)
	u.GET("/comm/config", h.userConfig)
	u.GET("/telegram/getBotInfo", h.telegramBotInfo)
	u.GET("/invite/fetch", h.inviteFetch)
	u.GET("/order/fetch", h.orderFetch)
	u.GET("/order/detail", h.orderDetail)
	u.GET("/order/getPaymentMethod", h.orderPaymentMethods)
	u.POST("/order/save", h.orderSave)
	u.POST("/order/checkout", h.orderCheckout)
	u.GET("/order/check", h.orderCheck)
	u.POST("/order/cancel", h.orderCancel)
	u.POST("/coupon/check", h.couponCheck)
	u.POST("/changePassword", h.changePassword)
	u.POST("/update", h.update)
	u.GET("/getQuickLoginUrl", h.getQuickLoginURL)
	u.POST("/getQuickLoginUrl", h.getQuickLoginURL)
	u.GET("/getActiveSession", h.activeSessions)
	u.POST("/removeActiveSession", h.removeActiveSession)
	u.GET("/unbindTelegram", h.unbindTelegram)
	u.GET("/knowledge/fetch", h.knowledgeFetch)
	u.GET("/knowledge/getCategory", h.knowledgeCategory)

	a := r.Group("/api/v1/admin", h.requireAdmin)
	a.GET("/user/fetch", h.adminUserFetch)
	a.GET("/user/getUserInfoById", h.adminUserGet)
	a.GET("/plan/fetch", h.adminPlanFetch)
	a.GET("/order/fetch", h.adminOrderFetch)
	a.GET("/payment/fetch", h.adminPaymentFetch)
}
