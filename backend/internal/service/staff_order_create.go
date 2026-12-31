package service

import (
	"context"
	"database/sql"

	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/store/db"
)

// StaffOrderInput creates an order for one of the authenticated staff's own
// customers. UserID is the customer's public ID (the "client_id" in the staff
// portal). TotalAmount is optional; when omitted the plan's current price for
// the selected period is used. AutoApprove defaults to true.
type StaffOrderInput struct {
	UserID      int64          `json:"user_id"`
	PlanID      int64          `json:"plan_id"`
	Period      billing.Period `json:"period"`
	TotalAmount *int64         `json:"total_amount"`
	AutoApprove *bool          `json:"auto_approve"`
}

// staffOwnsUser checks the inviter and admin flags from the locked row, plus
// is_staff from the same row (the generated model predates that column).
func staffOwnsUser(user *db.User, staffID int64, isStaff bool) bool {
	return user.InviterID != nil && *user.InviterID == staffID && !user.IsAdmin && !isStaff
}

func staffOrderApprovalSource(staffID int64) ApprovalSource {
	if staffID == 0 {
		return ApprovalAdminCreate
	}
	return ApprovalStaffCreate
}

func currentStaffFlag(ctx context.Context, tx *sql.Tx, userID int64) (bool, error) {
	var isStaff bool
	err := tx.QueryRowContext(ctx, `SELECT is_staff FROM user WHERE id = ?`, userID).Scan(&isStaff)
	return isStaff, err
}

// StaffCreateOrder creates an order only for a customer with
// inviter_id == staffID. staffID == 0 is the internal Admin path and uses
// admin_create. When AutoApprove is true, payment and activation run inside
// the same transaction.
func (o *Orders) StaffCreateOrder(ctx context.Context, operator Actor, staffID, userID int64, in StaffOrderInput) (orderNo string, err error) {
	if staffID < 0 {
		return "", httpx.ErrUnauthorized
	}
	if userID <= 0 {
		return "", httpx.ErrNotFound
	}
	autoApprove := in.AutoApprove == nil || *in.AutoApprove
	origin := "staff"
	if staffID == 0 {
		origin = "admin"
	}
	err = o.store.TxReadCommitted(ctx, func(tx *sql.Tx, q *db.Queries) error {
		var assignErr error
		orderNo, _, assignErr = o.assignOrderTx(ctx, tx, q, assignOrderSpec{
			UserID: userID, PlanID: in.PlanID, Period: in.Period, TotalAmount: in.TotalAmount,
			AutoApprove: autoApprove, ScopeStaffID: staffID, Source: staffOrderApprovalSource(staffID),
			SourceOrigin: origin, ApprovedBy: operator.UserID,
		})
		if assignErr != nil {
			return assignErr
		}
		return operator.confirm(ctx, q)
	})
	return orderNo, err
}
