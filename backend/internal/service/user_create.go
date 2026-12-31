package service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"math/big"
	"strings"
	"time"

	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/store/db"
)

// CreatedUser is returned once after account creation. Password is plaintext
// only in this response; only its bcrypt hash is persisted.
type CreatedUser struct {
	UserID   int64             `json:"-"`
	Email    string            `json:"email"`
	Password string            `json:"password"`
	OrderID  *int64            `json:"order_id,omitempty"`
	Order    *CreatedOrderInfo `json:"order,omitempty"`
}

// StaffCreatedUser is kept as a compatibility alias for the Staff API.
type StaffCreatedUser = CreatedUser

type userCreateOptions struct {
	// ScopeStaffID > 0 keeps Staff ownership/quota semantics. Zero is internal
	// Admin scope and is never reachable through the Staff HTTP routes.
	ScopeStaffID int64
	Source       ApprovalSource
	Origin       string
	InviterID    *int64
	PlanID       *int64
	Period       billing.Period
	ExpiredAt    *time.Time
	Remarks      string
	Balance      int64
	Discount     *int32
	ApprovedBy   int64
}

// createUsersTx inserts accounts and, when a plan+period were chosen, creates
// and auto-approves the corresponding order in the same transaction. The
// caller owns quota locking and session confirmation.
func (a *Accounts) createUsersTx(ctx context.Context, tx *sql.Tx, q *db.Queries, opts userCreateOptions, emails, passwords, hashes []string) ([]CreatedUser, error) {
	out := make([]CreatedUser, len(emails))
	autoOrder := opts.PlanID != nil && opts.Period != ""
	if autoOrder && a.Orders == nil && a.orderAssignTx == nil {
		return nil, errors.New("订单服务未初始化")
	}
	for i, email := range emails {
		user := newUser{
			Email: email, PasswordHash: hashes[i], IsAdmin: false,
			InviterID: opts.InviterID, Discount: opts.Discount, Remarks: opts.Remarks,
		}
		if !autoOrder {
			user.PlanID, user.ExpiredAt = opts.PlanID, opts.ExpiredAt
		}
		id, err := a.insertUser(ctx, q, user)
		if err != nil {
			return nil, err
		}
		if opts.Balance != 0 {
			operatorID := opts.ApprovedBy
			if err := (BalanceChange{
				UserID: id, Account: AccountBalance, Kind: BalanceByAdmin, Amount: opts.Balance, OperatorID: &operatorID,
			}).Apply(ctx, q); err != nil {
				return nil, err
			}
		}
		out[i] = CreatedUser{UserID: id, Email: email, Password: passwords[i]}
		if autoOrder {
			spec := assignOrderSpec{
				UserID: id, PlanID: *opts.PlanID, Period: opts.Period,
				AutoApprove: true, ScopeStaffID: opts.ScopeStaffID, Source: opts.Source,
				SourceOrigin: opts.Origin, ApprovedBy: opts.ApprovedBy,
			}
			var info *CreatedOrderInfo
			if a.orderAssignTx != nil {
				_, info, err = a.orderAssignTx(ctx, tx, q, spec)
			} else {
				_, info, err = a.Orders.assignOrderTx(ctx, tx, q, spec)
			}
			if err != nil {
				return nil, err
			}
			orderID := info.ID
			out[i].OrderID, out[i].Order = &orderID, info
		}
	}
	return out, nil
}

func normalizeEmailSuffix(raw string) (string, error) {
	suffix := strings.TrimSpace(raw)
	if suffix == "" {
		return "", httpx.Invalid("邮箱后缀不正确")
	}
	if !strings.HasPrefix(suffix, "@") {
		suffix = "@" + suffix
	}
	email, err := normalizeEmail("probe" + suffix)
	if err != nil {
		return "", httpx.Invalid("邮箱后缀不正确")
	}
	_, domain, _ := strings.Cut(email, "@")
	if !strings.Contains(domain, ".") || strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") {
		return "", httpx.Invalid("邮箱后缀不正确")
	}
	return "@" + domain, nil
}

const emailLocalAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"

func randomEmailLocal() (string, error) {
	length, err := rand.Int(rand.Reader, big.NewInt(5))
	if err != nil {
		return "", err
	}
	n := 8 + int(length.Int64())
	out := make([]byte, n)
	max := big.NewInt(int64(len(emailLocalAlphabet)))
	for i := range out {
		v, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		out[i] = emailLocalAlphabet[v.Int64()]
	}
	return string(out), nil
}

// randomEmails creates count unique crypto-random addresses under suffix.
// Duplicates already in the database or inside this batch are regenerated.
func (a *Accounts) randomEmails(ctx context.Context, q *db.Queries, suffix string, count int) ([]string, error) {
	for attempt := 0; attempt < 20; attempt++ {
		emails := make([]string, count)
		seen := make(map[string]struct{}, count)
		for i := range emails {
			for localAttempt := 0; localAttempt < 50; localAttempt++ {
				local, err := randomEmailLocal()
				if err != nil {
					return nil, err
				}
				email := local + suffix
				if _, exists := seen[email]; exists {
					continue
				}
				seen[email] = struct{}{}
				emails[i] = email
				break
			}
			if emails[i] == "" {
				return nil, errors.New("无法生成唯一邮箱")
			}
		}
		taken, err := q.ExistingEmails(ctx, emails)
		if err != nil {
			return nil, err
		}
		if len(taken) == 0 {
			return emails, nil
		}
	}
	return nil, httpx.Conflict("无法生成不重复的邮箱，请稍后重试")
}

func userPlanPeriodValid(planID *int64, period billing.Period) error {
	if planID != nil && *planID <= 0 {
		return httpx.Invalid("套餐不正确")
	}
	if period != "" {
		switch period {
		case billing.Weekly, billing.Monthly, billing.Quarterly, billing.HalfYearly, billing.Yearly,
			billing.TwoYearly, billing.ThreeYearly, billing.Onetime:
		default:
			return httpx.Invalid("计费周期不正确")
		}
	}
	if planID == nil && period != "" {
		return httpx.Invalid("计费周期不正确")
	}
	return nil
}
