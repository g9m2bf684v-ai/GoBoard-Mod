package legacy

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"strconv"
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

// legacyPlanContent 让旧 App 的 plan.content 始终是 JSON 数组字符串。
// GoBoard 的 description 允许 Markdown 或 [{"feature":...}] JSON；迁移数据通常
// 本身就是 JSON。非 JSON 的 Markdown 会包成一条 feature，避免 App JSON 解析失败。
func legacyPlanContent(description string) string {
	text := strings.TrimSpace(description)
	if text == "" {
		return "[]"
	}
	if strings.HasPrefix(text, "[") {
		var features []map[string]any
		if json.Unmarshal([]byte(text), &features) == nil {
			valid := true
			for _, item := range features {
				if _, ok := item["feature"].(string); !ok {
					valid = false
					break
				}
			}
			if valid {
				return text
			}
		}
	}
	encoded, err := json.Marshal([]map[string]any{{"feature": description, "support": true}})
	if err != nil {
		return "[]"
	}
	return string(encoded)
}

func legacyPlan(p db.Plan) gin.H {
	return gin.H{
		"id":       p.ID,
		"name":     p.Name,
		"group_id": p.GroupID,
		// v2board plan.transfer_enable 单位是 GB，而 GoBoard 用字节。
		"transfer_enable":  max(p.TrafficLimit, 0) >> 30,
		"speed_limit":      p.SpeedLimit,
		"device_limit":     p.DeviceLimit,
		"month_price":      price(p, billing.Monthly),
		"week_price":       price(p, billing.Weekly),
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
		"content":          legacyPlanContent(p.Description),
		"tags":             p.Tags,
	}
}

// legacyNoticeTags 保证 tags 始终是 JSON 数组。Nextin 只展示 tags 含 iOS 的
// 公告；迁移过来的公告若完全没有标签，则按“所有平台可见”处理。
func legacyNoticeTags(tags billing.Tags) []string {
	out := append([]string(nil), tags...)
	if len(out) == 0 {
		return []string{"iOS"}
	}
	return out
}

// legacyCoupon 把 GoBoard coupon 映射成 V2Board coupon/check 返回字段。
func legacyCoupon(cp db.Coupon) gin.H {
	kind := 2
	if cp.Type == "amount" {
		kind = 1
	}
	plans := make([]string, 0, len(cp.PlanIds))
	for _, id := range cp.PlanIds {
		plans = append(plans, strconv.FormatInt(id, 10))
	}
	periods := make([]string, 0, len(cp.Periods))
	for _, period := range cp.Periods {
		periods = append(periods, legacyPeriod(period))
	}
	out := gin.H{
		"id":                  cp.ID,
		"code":                cp.Code,
		"name":                cp.Name,
		"type":                kind,
		"value":               cp.Value,
		"show":                boolInt(cp.Enabled),
		"limit_plan_ids":      plans,
		"limit_period":        periods,
		"limit_use":           nil,
		"limit_use_with_user": nil,
		"started_at":          unixPtr(cp.StartsAt),
		"ended_at":            unixPtr(cp.EndsAt),
		"created_at":          cp.CreatedAt.Unix(),
		"updated_at":          cp.UpdatedAt.Unix(),
	}
	if cp.MaxUses != nil {
		remaining := *cp.MaxUses - cp.UsedCount
		if remaining < 0 {
			remaining = 0
		}
		out["limit_use"] = remaining
	}
	if cp.MaxPerUser != nil {
		out["limit_use_with_user"] = *cp.MaxPerUser
	}
	return out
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

// legacyGatewayName 把 GoBoard 的 gateway code 映射回旧 V2Board 的 payment 名称。
// 旧 App 的支付方式逻辑/展示按 EPay、AlipayF2F 等名称判断。
func legacyGatewayName(gateway string) string {
	switch strings.ToLower(strings.TrimSpace(gateway)) {
	case "epay":
		return "EPay"
	case "alipay_f2f":
		return "AlipayF2F"
	case "btcpay":
		return "BTCPay"
	case "coinpayments":
		return "CoinPayments"
	case "mgate":
		return "MGate"
	default:
		return gateway
	}
}

func legacyPeriod(p billing.Period) string {
	switch p {
	case billing.Weekly:
		return "week_price"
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
	case "week_price", "weekly", "week":
		return billing.Weekly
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
		"id":              o.ID,
		"user_id":         o.UserID,
		"plan_id":         o.PlanID,
		"plan_name":       o.PlanName,
		"coupon_id":       o.CouponID,
		"trade_no":        o.OrderNo,
		"total_amount":    o.TotalAmount,
		"handling_amount": o.HandlingAmount,
		"balance_amount":  o.BalanceAmount,
		"surplus_amount":  o.SurplusAmount,
		"coupon_discount": o.CouponDiscount,
		"user_discount":   o.UserDiscount,
		// v2board 只有一个 discount_amount；数据库分别保存了券和用户折扣。
		"discount_amount":   o.CouponDiscount + o.UserDiscount,
		"status":            legacyOrderStatus(o.Status),
		"period":            legacyPeriod(o.Period),
		"cycle":             legacyPeriod(o.Period),
		"plan":              gin.H{"id": o.PlanID, "name": o.PlanName},
		"created_at":        o.CreatedAt.Unix(),
		"updated_at":        o.UpdatedAt.Unix(),
		"paid_at":           unixPtr(o.PaidAt),
		"completed_at":      unixPtr(o.CompletedAt),
		"commission_status": legacyCommissionStatus(o.CommissionStatus.String),
		"email":             email,
	}
}
