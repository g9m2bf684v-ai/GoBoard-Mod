package service

import (
	"context"
	"database/sql"
	"time"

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
// inviter_id == staffID. staffID == 0 is the Admin full-scope path and uses
// the admin_create audit source. When AutoApprove is true the manual-payment
// path and activation run inside the same transaction.
func (o *Orders) StaffCreateOrder(ctx context.Context, operator Actor, staffID, userID int64, in StaffOrderInput) (orderNo string, err error) {
	if staffID < 0 {
		return "", httpx.ErrUnauthorized
	}
	if userID <= 0 {
		return "", httpx.ErrNotFound
	}
	if !in.Period.Valid() {
		return "", httpx.Invalid("计费周期不正确")
	}
	if in.TotalAmount != nil && (*in.TotalAmount < 0 || *in.TotalAmount > billing.MaxAmount) {
		return "", httpx.Invalid("金额应在 0 到 1 亿元之间")
	}
	autoApprove := in.AutoApprove == nil || *in.AutoApprove
	approvalSource := staffOrderApprovalSource(staffID)
	err = o.store.TxReadCommitted(ctx, func(tx *sql.Tx, q *db.Queries) error {
		user, err := LockUserForPlan(ctx, q, userID, in.PlanID)
		if err != nil {
			return notFound(err)
		}
		if staffID > 0 {
			isStaff, err := currentStaffFlag(ctx, tx, user.ID)
			if err != nil {
				return err
			}
			if !staffOwnsUser(&user.User, staffID, isStaff) {
				return httpx.ErrNotFound
			}
		}
		plan := user.Plans[in.PlanID]
		if plan == nil {
			return missingPlan(sql.ErrNoRows)
		}
		if staffID > 0 {
			if err := staffPlanAllowed(ctx, tx, staffID, in.PlanID); err != nil {
				return err
			}
		}
		if err := requireNoUnfinished(ctx, q, user.ID); err != nil {
			return err
		}
		settings, now := o.settings.Get(), time.Now()
		offer := settings.offer(*plan, 0, &user.User, now)
		if in.Period == billing.ResetTraffic && !offer.Current {
			return httpx.Conflict("只能为用户当前的套餐分配流量重置包")
		}
		quote, err := settings.newQuote(user, &offer, in.Period, now)
		if err != nil {
			return err
		}
		total := int64(0)
		if in.TotalAmount != nil {
			total = *in.TotalAmount
		} else {
			price, ok := plan.Prices[in.Period]
			if !ok {
				return httpx.Invalid("该套餐不提供所选周期")
			}
			total = price
		}
		quote.Amounts = billing.NewAmounts(total, 0, nil, 0, 0)
		quote.source, quote.rawUA = "staff", ""
		if staffID == 0 {
			quote.source = "admin"
		}
		if total == 0 {
			quote.approvalSource = string(approvalSource)
		}
		if orderNo, err = o.save(ctx, q, quote, ""); err != nil {
			return err
		}
		if autoApprove {
			saved, err := q.OrderByNo(ctx, orderNo)
			if err != nil {
				return err
			}
			if err := o.approveAssignedOrder(ctx, q, &saved, approvalSource); err != nil {
				return err
			}
			// Open inside the same transaction so a successful response means
			// the plan is already active and the order is completed. The job
			// queued by process is a harmless idempotent no-op afterwards.
			if err := o.openTx(ctx, tx, q, saved.ID); err != nil {
				return err
			}
		}
		return operator.confirm(ctx, q)
	})
	return orderNo, err
}
