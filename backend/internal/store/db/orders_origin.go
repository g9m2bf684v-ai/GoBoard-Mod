package db

import "context"

// SetOrderOrigin 保存下单来源与截断后的原始 UA（风控和 Telegram 新订单通知使用）。
// 放在 Insert 之后执行，不改变自动生成的 CreateOrder 查询。
func (q *Queries) SetOrderOrigin(ctx context.Context, source, rawUA string, orderID int64) error {
	_, err := q.db.ExecContext(ctx, `UPDATE orders SET source = ?, raw_ua = ? WHERE id = ?`, source, rawUA, orderID)
	return err
}
