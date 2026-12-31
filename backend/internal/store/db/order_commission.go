package db

import (
	"context"
	"database/sql"
)

// ClearOrderCommission removes order-level commission after an approval source
// that must never pay referral commission (admin/staff created or approved,
// free coupon orders). The inviter reference is kept for ownership/audit.
func (q *Queries) ClearOrderCommission(ctx context.Context, id int64) error {
	_, err := q.db.ExecContext(ctx,
		`UPDATE orders SET commission_amount = 0, commission_paid = 0, commission_status = NULL WHERE id = ?`, id)
	return err
}

// OrderApprovalSource returns the stored final approval source for an order.
func (q *Queries) OrderApprovalSource(ctx context.Context, id int64) (sql.NullString, error) {
	var source sql.NullString
	err := q.db.QueryRowContext(ctx, `SELECT approval_source FROM orders WHERE id = ?`, id).Scan(&source)
	return source, err
}
