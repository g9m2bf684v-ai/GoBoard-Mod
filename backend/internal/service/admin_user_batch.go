package service

import (
	"context"
	"database/sql"
	"net/http"

	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/store/db"
)

// AdminBatchCreateUserLimit is the per-request safety cap for Admin batches.
// Admins are not subject to the Staff 100/day quota.
const AdminBatchCreateUserLimit = 1000

// AdminBatchCreateInput creates crypto-random customer accounts in one batch.
type AdminBatchCreateInput struct {
	EmailSuffix string         `json:"email_suffix"`
	Count       int            `json:"count"`
	Password    string         `json:"password"`
	PlanID      *int64         `json:"plan_id"`
	Period      billing.Period `json:"period"`
}

// AdminBatchCreateUsers creates random accounts for Admin. It has no daily
// quota, but keeps a 1000-account per-request safety cap. When a plan+period
// was chosen each account gets its own auto-paid/completed order in the same
// transaction with approval_source=admin_create.
func (a *Accounts) AdminBatchCreateUsers(ctx context.Context, operator Actor, in AdminBatchCreateInput) ([]CreatedUser, error) {
	if in.Count < 1 || in.Count > AdminBatchCreateUserLimit {
		return nil, httpx.Invalidf("数量应在 1 到 %d 之间", AdminBatchCreateUserLimit)
	}
	suffix, err := normalizeEmailSuffix(in.EmailSuffix)
	if err != nil {
		return nil, err
	}
	if err := userPlanPeriodValid(in.PlanID, in.Period); err != nil {
		return nil, err
	}
	if in.PlanID != nil && in.Period == "" {
		return nil, httpx.Invalid("请选择套餐周期")
	}
	if in.Password != "" {
		if err := validatePassword(in.Password); err != nil {
			return nil, err
		}
	}
	passwords := make([]string, in.Count)
	for i := range passwords {
		if in.Password != "" {
			passwords[i] = in.Password
		} else {
			passwords[i] = staffPassword()
		}
	}
	limited, cancel := context.WithTimeout(ctx, GenerateTimeout)
	defer cancel()
	hashes, err := hashAll(limited, passwords, in.Password != "")
	if err != nil {
		if limited.Err() != nil && ctx.Err() == nil {
			return nil, httpx.New(http.StatusServiceUnavailable, "busy", "生成时间过长，没有创建任何用户，请减少数量后重试")
		}
		return nil, err
	}
	var users []CreatedUser
	err = a.store.TxReadCommitted(limited, func(tx *sql.Tx, q *db.Queries) error {
		if err := operator.confirm(ctx, q); err != nil {
			return err
		}
		emails, err := a.randomEmails(ctx, q, suffix, in.Count)
		if err != nil {
			return err
		}
		var createErr error
		users, createErr = a.createUsersTx(ctx, tx, q, userCreateOptions{
			Source: ApprovalAdminCreate, Origin: "admin", PlanID: in.PlanID, Period: in.Period,
			ApprovedBy: operator.UserID,
		}, emails, passwords, hashes)
		return createErr
	})
	if err != nil && limited.Err() != nil && ctx.Err() == nil {
		return nil, httpx.New(http.StatusServiceUnavailable, "busy", "生成时间过长，没有创建任何用户，请减少数量后重试")
	}
	if err != nil {
		return nil, err
	}
	return users, nil
}
