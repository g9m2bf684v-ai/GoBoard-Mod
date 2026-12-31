package service

import (
	"context"
	"database/sql"
	"time"

	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/store/db"
)

// CreatedOrderInfo is the order summary returned after creating a user with a
// plan. It is intentionally small so credentials responses do not leak the
// full administrative order row.
type CreatedOrderInfo struct {
	ID             int64               `json:"id"`
	OrderNo        string              `json:"order_no"`
	Status         billing.OrderStatus `json:"status"`
	ApprovalSource ApprovalSource      `json:"approval_source,omitempty"`
	PlanID         int64               `json:"plan_id"`
	PlanName       string              `json:"plan_name"`
	Period         billing.Period      `json:"period"`
}

type assignOrderSpec struct {
	UserID      int64
	PlanID      int64
	Period      billing.Period
	TotalAmount *int64
	AutoApprove bool
	// ScopeStaffID > 0 keeps the Staff inviter and plan permission checks.
	// Zero is the internal Admin assignment path.
	ScopeStaffID int64
	Source       ApprovalSource
	SourceOrigin string
	ApprovedBy   int64
}

func setOrderApprovedBy(ctx context.Context, tx *sql.Tx, orderID, approverID int64) error {
	if orderID <= 0 || approverID <= 0 {
		return nil
	}
	_, err := tx.ExecContext(ctx, `UPDATE orders SET approved_by = ? WHERE id = ?`, approverID, orderID)
	return err
}

// assignOrderTx creates and, when requested, pays/approves/activates an order
// inside the caller's transaction. It never confirms the operator session so a
// batch creation can confirm once for the whole transaction.
func (o *Orders) assignOrderTx(ctx context.Context, tx *sql.Tx, q *db.Queries, spec assignOrderSpec) (string, *CreatedOrderInfo, error) {
	if !spec.Period.Valid() {
		return "", nil, httpx.Invalid("计费周期不正确")
	}
	if spec.TotalAmount != nil && (*spec.TotalAmount < 0 || *spec.TotalAmount > billing.MaxAmount) {
		return "", nil, httpx.Invalid("金额应在 0 到 1 亿元之间")
	}
	user, err := LockUserForPlan(ctx, q, spec.UserID, spec.PlanID)
	if err != nil {
		return "", nil, notFound(err)
	}
	if spec.ScopeStaffID > 0 {
		isStaff, err := currentStaffFlag(ctx, tx, user.ID)
		if err != nil {
			return "", nil, err
		}
		if !staffOwnsUser(&user.User, spec.ScopeStaffID, isStaff) {
			return "", nil, httpx.ErrNotFound
		}
	}
	plan := user.Plans[spec.PlanID]
	if plan == nil {
		return "", nil, missingPlan(sql.ErrNoRows)
	}
	if spec.ScopeStaffID > 0 {
		if err := staffPlanAllowed(ctx, tx, spec.ScopeStaffID, spec.PlanID); err != nil {
			return "", nil, err
		}
	}
	if err := requireNoUnfinished(ctx, q, user.ID); err != nil {
		return "", nil, err
	}
	settings, now := o.settings.Get(), time.Now()
	offer := settings.offer(*plan, 0, &user.User, now)
	if spec.Period == billing.ResetTraffic && !offer.Current {
		return "", nil, httpx.Conflict("只能为用户当前的套餐分配流量重置包")
	}
	quote, err := settings.newQuote(user, &offer, spec.Period, now)
	if err != nil {
		return "", nil, err
	}
	total := int64(0)
	if spec.TotalAmount != nil {
		total = *spec.TotalAmount
	} else {
		price, ok := plan.Prices[spec.Period]
		if !ok {
			return "", nil, httpx.Invalid("该套餐不提供所选周期")
		}
		total = price
	}
	quote.Amounts = billing.NewAmounts(total, 0, nil, 0, 0)
	quote.source, quote.rawUA = spec.SourceOrigin, ""
	if total == 0 {
		quote.approvalSource = string(spec.Source)
	}
	orderNo, err := o.save(ctx, q, quote, "")
	if err != nil {
		return "", nil, err
	}
	saved, err := q.OrderByNo(ctx, orderNo)
	if err != nil {
		return "", nil, err
	}
	if spec.AutoApprove {
		if err := o.approveAssignedOrder(ctx, q, &saved, spec.Source); err != nil {
			return "", nil, err
		}
		if err := setOrderApprovedBy(ctx, tx, saved.ID, spec.ApprovedBy); err != nil {
			return "", nil, err
		}
		// Open in the same transaction so a successful response means the plan
		// is active and the order is completed. The queued open job is a no-op.
		if err := o.openTx(ctx, tx, q, saved.ID); err != nil {
			return "", nil, err
		}
		if saved, err = q.OrderByID(ctx, saved.ID); err != nil {
			return "", nil, err
		}
	} else if total == 0 {
		// A zero-total order is auto-paid by save(); record the human source.
		if err := setOrderApprovedBy(ctx, tx, saved.ID, spec.ApprovedBy); err != nil {
			return "", nil, err
		}
	}
	info := &CreatedOrderInfo{
		ID: saved.ID, OrderNo: saved.OrderNo, Status: saved.Status,
		PlanID: saved.PlanID, PlanName: saved.PlanName, Period: saved.Period,
	}
	if spec.AutoApprove || total == 0 {
		info.ApprovalSource = spec.Source
	}
	return orderNo, info, nil
}
