package billing

import "time"

// OrderType 在下单时确定，决定开通时如何修改用户。
type OrderType string

const (
	OrderNew     OrderType = "new"
	OrderRenewal OrderType = "renewal"
	// OrderChange 是在套餐到期前换成其他套餐
	OrderChange       OrderType = "change"
	OrderResetTraffic OrderType = "reset_traffic"
)

func (t OrderType) Valid() bool {
	switch t {
	case OrderNew, OrderRenewal, OrderChange, OrderResetTraffic:
		return true
	default:
		return false
	}
}

type OrderStatus string

const (
	OrderPending OrderStatus = "pending"
	// OrderProcessing 已收款，等待任务队列开通
	OrderProcessing OrderStatus = "processing"
	OrderCompleted  OrderStatus = "completed"
	OrderCancelled  OrderStatus = "cancelled"
	// OrderSurplused 的剩余价值已折抵给之后更换套餐的订单
	OrderSurplused OrderStatus = "surplused"
)

func (s OrderStatus) Valid() bool {
	switch s {
	case OrderPending, OrderProcessing, OrderCompleted, OrderCancelled, OrderSurplused:
		return true
	default:
		return false
	}
}

// Months 返回周期的月数；1 周、长期有效和流量重置包为 0。
func (p Period) Months() int {
	switch p {
	case Weekly:
		return 0
	case Monthly:
		return 1
	case Quarterly:
		return 3
	case HalfYearly:
		return 6
	case Yearly:
		return 12
	case TwoYearly:
		return 24
	case ThreeYearly:
		return 36
	case Onetime, ResetTraffic:
		return 0
	default:
		panic("未知计费周期：" + string(p))
	}
}

// AddPeriod 按计费周期增加时间。1 周固定为 7 天，其他周期按自然月计算。
func AddPeriod(t time.Time, p Period) time.Time {
	if p == Weekly {
		return t.Add(7 * 24 * time.Hour)
	}
	return AddMonths(t, p.Months())
}

// AddMonths 按 t 所在时区增加月数，目标月份没有对应日期时取当月最后一天。
func AddMonths(t time.Time, months int) time.Time {
	next := t.AddDate(0, months, 0)
	if next.Day() != t.Day() {
		next = next.AddDate(0, 0, -next.Day())
	}
	return next
}

// Amounts 是订单的金额明细，单位分，各项都不为负，且恒有
// Price = CouponDiscount + UserDiscount + (Surplus - SurplusCredit) + Balance + Total。
// 升级折抵只吃掉应付所需的部分（Surplus 会被截到应付上限），不再把多余旧套餐
// 价值存入余额，因此 SurplusCredit 始终为 0。
type Amounts struct {
	Price          int64
	CouponDiscount int64
	UserDiscount   int64
	// Surplus 是旧套餐的剩余价值，SurplusCredit 是其中超出应付、开通时存入余额的部分
	Surplus       int64
	SurplusCredit int64
	Balance       int64
	// Total 是仍需在线支付的金额，不含手续费
	Total int64
}

// NewAmounts 依次扣除优惠券、专属折扣、旧套餐折抵和余额。
// coupon 是优惠券按原价算出的减免金额；discount 是专属折扣减免的百分比，同样按原价计算，两者合计不超过原价。
//
// 旧套餐折抵只取应付所需：Surplus 被截到不超过应付，多出的旧套餐价值直接作废，
// 不写入余额（1 个账号 = 1 个套餐，升级不产生退款余额）。
func NewAmounts(price, coupon int64, discount *int32, surplus, balance int64) Amounts {
	a := Amounts{Price: price}
	a.CouponDiscount = min(coupon, price)
	payable := price - a.CouponDiscount
	if discount != nil {
		a.UserDiscount = min(price*int64(*discount)/100, payable)
		payable -= a.UserDiscount
	}
	// 只扣除需要的金额；SurplusCredit 永远为 0，不能把多余价值退回余额。
	a.Surplus = min(surplus, payable)
	a.SurplusCredit = 0
	payable -= a.Surplus
	a.Balance = min(balance, payable)
	a.Total = payable - a.Balance
	return a
}
