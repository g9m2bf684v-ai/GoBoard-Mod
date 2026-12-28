package service

import "goboard/internal/billing"

// CreatedOrder 是新订单通知所需的只读快照。
type CreatedOrder struct {
	OrderNo   string
	UserID    int64
	UserEmail string
	PlanName  string
	Type      billing.OrderType
	Period    billing.Period
	Amount    int64
	Source    string
	RawUA     string
}
