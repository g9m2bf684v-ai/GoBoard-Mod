package legacy

import (
	"crypto/md5"
	"encoding/hex"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/billing"
	"goboard/internal/store/db"
)

func unixPtr(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Unix()
}

func avatarURL(email string) string {
	sum := md5.Sum([]byte(email))
	return "https://cravatar.cn/avatar/" + hex.EncodeToString(sum[:]) + "?s=64&d=identicon"
}

// legacyUser 把 GoBoard 用户表映射成 v2board 用户字段。时间使用 Unix 秒，
// 因为旧 App 按秒解析；金额和流量单位与 GoBoard 相同（分、字节）。
func legacyUser(u db.User, planName string) gin.H {
	return gin.H{
		"id":                 u.ID,
		"email":              u.Email,
		"transfer_enable":    u.TrafficLimit,
		"device_limit":       u.DeviceLimit,
		"last_login_at":      unixPtr(u.LastLoginAt),
		"created_at":         u.CreatedAt.Unix(),
		"updated_at":         u.UpdatedAt.Unix(),
		"banned":             boolInt(u.Banned),
		"auto_renewal":       0,
		"remind_expire":      boolInt(u.RemindExpire),
		"remind_traffic":     boolInt(u.RemindTraffic),
		"expired_at":         unixPtr(u.ExpiredAt),
		"balance":            u.Balance,
		"commission_balance": u.CommissionBalance,
		"plan_id":            u.PlanID,
		"discount":           u.Discount,
		"commission_rate":    u.CommissionRate,
		"telegram_id":        u.TelegramID,
		"uuid":               u.Uuid,
		"avatar_url":         avatarURL(u.Email),
		"u":                  u.Upload,
		"d":                  u.Download,
		"total_used":         u.Upload + u.Download,
		"token":              u.SubscribeToken,
		"is_admin":           boolInt(u.IsAdmin),
		"plan_name":          planName,
	}
}

func price(p db.Plan, period billing.Period) any {
	if v, ok := p.Prices[period]; ok {
		return v
	}
	return nil
}

func legacyPlan(p db.Plan) gin.H {
	return gin.H{
		"id":               p.ID,
		"name":             p.Name,
		"group_id":         p.GroupID,
		"transfer_enable":  p.TrafficLimit,
		"speed_limit":      p.SpeedLimit,
		"device_limit":     p.DeviceLimit,
		"month_price":      price(p, billing.Monthly),
		"quarter_price":    price(p, billing.Quarterly),
		"half_year_price":  price(p, billing.HalfYearly),
		"year_price":       price(p, billing.Yearly),
		"two_year_price":   price(p, billing.TwoYearly),
		"three_year_price": price(p, billing.ThreeYearly),
		"onetime_price":    price(p, billing.Onetime),
		"reset_price":      price(p, billing.ResetTraffic),
		"show":             boolInt(p.Visible),
		"renew":            boolInt(p.Renewable),
		"sell":             boolInt(p.Sellable),
		"sort":             p.Sort,
		"capacity_limit":   p.Capacity,
		"created_at":       p.CreatedAt.Unix(),
		"updated_at":       p.UpdatedAt.Unix(),
		"description":      p.Description,
		"tags":             p.Tags,
	}
}

func legacyOrderStatus(s billing.OrderStatus) int {
	switch s {
	case billing.OrderCompleted:
		return 1
	case billing.OrderCancelled, billing.OrderSurplused:
		return 2
	default:
		return 0
	}
}

func legacyPeriod(p billing.Period) string {
	switch p {
	case billing.Monthly:
		return "month_price"
	case billing.Quarterly:
		return "quarter_price"
	case billing.HalfYearly:
		return "half_year_price"
	case billing.Yearly:
		return "year_price"
	case billing.TwoYearly:
		return "two_year_price"
	case billing.ThreeYearly:
		return "three_year_price"
	case billing.Onetime:
		return "onetime_price"
	case billing.ResetTraffic:
		return "reset_price"
	default:
		return string(p)
	}
}

func parsePeriod(v string) billing.Period {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "month_price", "monthly", "month":
		return billing.Monthly
	case "quarter_price", "quarterly":
		return billing.Quarterly
	case "half_year_price", "half_yearly", "half_year":
		return billing.HalfYearly
	case "year_price", "yearly":
		return billing.Yearly
	case "two_year_price", "two_yearly":
		return billing.TwoYearly
	case "three_year_price", "three_yearly":
		return billing.ThreeYearly
	case "onetime_price", "onetime":
		return billing.Onetime
	case "reset_price", "reset_traffic":
		return billing.ResetTraffic
	default:
		return ""
	}
}

func legacyCommissionStatus(s string) int {
	switch s {
	case "paid":
		return 1
	case "invalid":
		return 2
	default:
		return 0
	}
}

// legacyOrder 映射订单。用户端与管理员端共用，额外字段由调用方补充。
func legacyOrder(o db.Order, email string) gin.H {
	return gin.H{
		"id":                o.ID,
		"user_id":           o.UserID,
		"plan_id":           o.PlanID,
		"plan_name":         o.PlanName,
		"coupon_id":         o.CouponID,
		"trade_no":          o.OrderNo,
		"total_amount":      o.TotalAmount,
		"handling_amount":   o.HandlingAmount,
		"balance_amount":    o.BalanceAmount,
		"surplus_amount":    o.SurplusAmount,
		"coupon_discount":   o.CouponDiscount,
		"user_discount":     o.UserDiscount,
		"status":            legacyOrderStatus(o.Status),
		"period":            legacyPeriod(o.Period),
		"created_at":        o.CreatedAt.Unix(),
		"updated_at":        o.UpdatedAt.Unix(),
		"paid_at":           unixPtr(o.PaidAt),
		"completed_at":      unixPtr(o.CompletedAt),
		"commission_status": legacyCommissionStatus(o.CommissionStatus.String),
		"email":             email,
	}
}
