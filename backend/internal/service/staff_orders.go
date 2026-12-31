package service

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"goboard/internal/billing"
	"goboard/internal/httpx"
)

// StaffOrder is an order belonging to a client managed by the current staff.
type StaffOrder struct {
	ID               int64               `json:"id"`
	OrderNo          string              `json:"order_no"`
	ClientPubID      int64               `json:"client_id"`
	Email            string              `json:"email"`
	PlanName         string              `json:"plan_name"`
	TotalAmount      int64               `json:"total_amount"`
	HandlingAmount   int64               `json:"handling_amount"`
	Type             billing.OrderType   `json:"type"`
	Period           billing.Period      `json:"period"`
	Status           billing.OrderStatus `json:"status"`
	CommissionAmount int64               `json:"commission_amount"`
	CommissionStatus *string             `json:"commission_status"`
	ApprovalSource   *string             `json:"approval_source"`
	CreatedAt        time.Time           `json:"created_at"`
	PaidAt           *time.Time          `json:"paid_at"`
	CompletedAt      *time.Time          `json:"completed_at"`
}

// StaffOrderFilter is always scoped by the caller's inviter_id in SQL for
// Staff callers. staffID == 0 is the Admin full-scope view.
type StaffOrderFilter struct {
	Status   billing.OrderStatus
	ClientID int64
}

// StaffOrders returns orders of the staff member's clients. ClientID is an
// internal ID resolved and ownership-checked by the HTTP layer.
func (o *Orders) StaffOrders(ctx context.Context, staffID int64, f StaffOrderFilter, page httpx.Page) ([]StaffOrder, int64, error) {
	if staffID < 0 {
		return []StaffOrder{}, 0, nil
	}
	if f.Status != "" && !f.Status.Valid() {
		return nil, 0, httpx.Invalid("订单状态不正确")
	}
	where := `u.is_admin = FALSE AND u.is_staff = FALSE`
	args := []any{}
	if staffID > 0 {
		where = `u.inviter_id = ? AND ` + where
		args = append(args, staffID)
	}
	if f.ClientID > 0 {
		where += ` AND u.id = ?`
		args = append(args, f.ClientID)
	}
	if f.Status != "" {
		where += ` AND o.status = ?`
		args = append(args, string(f.Status))
	}
	var total int64
	if err := o.store.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM orders o JOIN user u ON u.id = o.user_id WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := o.store.DB.QueryContext(ctx, `
		SELECT o.id, o.order_no, u.pubid, COALESCE(u.email, o.user_email), o.plan_name,
		       o.total_amount, o.handling_amount, o.type, o.period, o.status,
		       o.commission_amount, o.commission_status, o.approval_source, o.created_at, o.paid_at, o.completed_at
		FROM orders o JOIN user u ON u.id = o.user_id
		WHERE `+where+` ORDER BY o.id DESC LIMIT ? OFFSET ?`, append(args, page.Limit, page.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]StaffOrder, 0, page.Limit)
	for rows.Next() {
		var item StaffOrder
		var commissionStatus, approvalSource sql.NullString
		var paidAt, completedAt sql.NullTime
		if err := rows.Scan(&item.ID, &item.OrderNo, &item.ClientPubID, &item.Email, &item.PlanName,
			&item.TotalAmount, &item.HandlingAmount, &item.Type, &item.Period, &item.Status,
			&item.CommissionAmount, &commissionStatus, &approvalSource, &item.CreatedAt, &paidAt, &completedAt); err != nil {
			return nil, 0, err
		}
		if commissionStatus.Valid {
			s := commissionStatus.String
			item.CommissionStatus = &s
		}
		if approvalSource.Valid {
			s := approvalSource.String
			item.ApprovalSource = &s
		}
		if paidAt.Valid {
			t := paidAt.Time
			item.PaidAt = &t
		}
		if completedAt.Valid {
			t := completedAt.Time
			item.CompletedAt = &t
		}
		out = append(out, item)
	}
	return out, total, rows.Err()
}

// StaffOrderStatusFilter validates a status query value for the staff portal.
func StaffOrderStatusFilter(raw string) (billing.OrderStatus, error) {
	status := billing.OrderStatus(strings.ToLower(strings.TrimSpace(raw)))
	if status == "" {
		return "", nil
	}
	if !status.Valid() {
		return "", httpx.Invalid("订单状态不正确")
	}
	return status, nil
}
