package db

import (
	"context"

	"goboard/internal/billing"
)

// LockUnfinishedOrdersFull 与 LockUnfinishedOrders 相同，但同时取回订单号与临时
// 占用的余额金额，供下单时自动取消旧 pending 订单并原路释放。
func (q *Queries) LockUnfinishedOrdersFull(ctx context.Context, userID int64) ([]struct {
	ID            int64
	OrderNo       string
	Status        billing.OrderStatus
	CouponID      *int64
	BalanceAmount int64
}, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT id, order_no, status, coupon_id, balance_amount
		FROM orders WHERE user_id = ? AND status IN ('pending', 'processing') FOR UPDATE`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []struct {
		ID            int64
		OrderNo       string
		Status        billing.OrderStatus
		CouponID      *int64
		BalanceAmount int64
	}
	for rows.Next() {
		var item struct {
			ID            int64
			OrderNo       string
			Status        billing.OrderStatus
			CouponID      *int64
			BalanceAmount int64
		}
		if err := rows.Scan(&item.ID, &item.OrderNo, &item.Status, &item.CouponID, &item.BalanceAmount); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
