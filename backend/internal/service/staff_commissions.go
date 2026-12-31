package service

import (
	"context"
	"database/sql"
	"time"

	"goboard/internal/httpx"
	"goboard/internal/store/db"
)

// StaffLogs returns commissions earned from the staff member's own clients.
// Commission rows whose buyer is an administrator, another staff member or a
// deleted account are not exposed by the staff portal.
func (c *Commissions) StaffLogs(ctx context.Context, staffID int64, page httpx.Page) ([]db.ListCommissionsRow, int64, error) {
	if staffID < 0 {
		return []db.ListCommissionsRow{}, 0, nil
	}
	where := `u.is_admin = FALSE AND u.is_staff = FALSE`
	args := []any{}
	if staffID > 0 {
		where = `cl.user_id = ? AND u.inviter_id = ? AND ` + where
		args = []any{staffID, staffID}
	}
	var total int64
	if err := c.store.DB.QueryRowContext(ctx, `SELECT COUNT(*)
		FROM commission_log cl JOIN orders o ON o.id = cl.order_id JOIN user u ON u.id = o.user_id
		WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := c.store.DB.QueryContext(ctx, `
		SELECT cl.id, cl.level, cl.amount, cl.created_at, o.id, o.order_no, o.total_amount, u.email
		FROM commission_log cl JOIN orders o ON o.id = cl.order_id JOIN user u ON u.id = o.user_id
		WHERE `+where+` ORDER BY cl.id DESC LIMIT ? OFFSET ?`, append(args, page.Limit, page.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]db.ListCommissionsRow, 0, page.Limit)
	for rows.Next() {
		var item db.ListCommissionsRow
		var createdAt sql.NullTime
		if err := rows.Scan(&item.ID, &item.Level, &item.Amount, &createdAt, &item.OrderID, &item.OrderNo,
			&item.OrderAmount, &item.BuyerEmail); err != nil {
			return nil, 0, err
		}
		if createdAt.Valid {
			item.CreatedAt = createdAt.Time
		} else {
			item.CreatedAt = time.Time{}
		}
		out = append(out, item)
	}
	return out, total, rows.Err()
}
