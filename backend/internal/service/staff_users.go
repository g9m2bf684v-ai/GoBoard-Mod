package service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/store/db"
)

const (
	// StaffDailyUserLimit is the hard number of customer accounts one staff
	// member may create per UTC day, across single and batch creation.
	StaffDailyUserLimit = 100
)

// StaffUserQuota is the daily account-creation allowance for one staff member.
type StaffUserQuota struct {
	DailyLimit     int  `json:"daily_limit"`
	UsedToday      int  `json:"used_today"`
	RemainingToday int  `json:"remaining_today"`
	Unlimited      bool `json:"unlimited,omitempty"`
}

// StaffIgnoredFields absorbs sensitive or legacy payload fields that the Staff
// API must never apply. Using any avoids type errors while still accepting the
// request so the rest of the creation can be safely processed and audited.
// StaffBatchCreateResult carries credentials and the quota snapshot computed
// in the same transaction as the batch.
type StaffBatchCreateResult struct {
	Items []CreatedUser  `json:"items"`
	Quota StaffUserQuota `json:"quota"`
}

type StaffIgnoredFields struct {
	Balance        any `json:"balance"`
	Discount       any `json:"discount"`
	CommissionRate any `json:"commission_rate"`
	CommissionMode any `json:"commission_mode"`
	IsAdmin        any `json:"is_admin"`
	IsStaff        any `json:"is_staff"`
	InviterID      any `json:"inviter_id"`
	InviterEmail   any `json:"inviter_email"`
	Remarks        any `json:"remarks"`
	DeviceLimit    any `json:"device_limit"`
	SpeedLimit     any `json:"speed_limit"`
	TrafficLimit   any `json:"traffic_limit"`
	TransferEnable any `json:"transfer_enable"`
	ExpiredAt      any `json:"expired_at"`
	EmailPrefix    any `json:"email_prefix"`
	Upload         any `json:"upload"`
	Download       any `json:"download"`
	RemindExpire   any `json:"remind_expire"`
	RemindTraffic  any `json:"remind_traffic"`
}

// StaffCreateUserInput is a single customer account created by staff.
type StaffCreateUserInput struct {
	Email    string         `json:"email"`
	Password string         `json:"password"`
	PlanID   *int64         `json:"plan_id"`
	Period   billing.Period `json:"period"`
	StaffIgnoredFields
}

// StaffBatchCreateInput creates crypto-random customer accounts. The optional
// EmailPrefix field is accepted only for backwards compatibility and ignored.
type StaffBatchCreateInput struct {
	EmailSuffix string         `json:"email_suffix"`
	Count       int            `json:"count"`
	Password    string         `json:"password"`
	PlanID      *int64         `json:"plan_id"`
	Period      billing.Period `json:"period"`
	StaffIgnoredFields
}

func (a *Accounts) lockStaffCreation(staffID int64) func() {
	index := uint64(staffID) % uint64(len(a.staffCreationLocks))
	lock := &a.staffCreationLocks[index]
	lock.Lock()
	return lock.Unlock
}

func staffDayStart(now time.Time) time.Time {
	now = now.UTC()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

type rowQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func countStaffUsersCreatedSince(ctx context.Context, query rowQuerier, staffID int64, since time.Time) (int64, error) {
	var count int64
	err := query.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM user
		WHERE inviter_id = ? AND is_admin = FALSE AND is_staff = FALSE AND created_at >= ?`,
		staffID, since).Scan(&count)
	return count, err
}

// StaffUserQuota returns the counters used by the portal to show remaining
// daily quota. Counters include every customer under this staff created today.
// Zero is reserved for internal Admin tests and never reached by a Staff route.
func (a *Accounts) StaffUserQuota(ctx context.Context, staffID int64) (StaffUserQuota, error) {
	if staffID < 0 {
		return StaffUserQuota{}, httpx.ErrUnauthorized
	}
	if staffID == 0 {
		return StaffUserQuota{Unlimited: true}, nil
	}
	used, err := countStaffUsersCreatedSince(ctx, a.store.DB, staffID, staffDayStart(time.Now()))
	if err != nil {
		return StaffUserQuota{}, err
	}
	quota := StaffUserQuota{DailyLimit: StaffDailyUserLimit, UsedToday: int(used)}
	quota.RemainingToday = max(0, quota.DailyLimit-quota.UsedToday)
	return quota, nil
}

// lockStaffQuota serializes quota use for one staff member. FOR UPDATE on the
// staff account row is the cross-process lock; the in-process striped mutex
// upstream only avoids duplicate hashing work. It rejects the request when
// today's accounts plus adding would exceed the daily limit.
func (a *Accounts) lockStaffQuota(ctx context.Context, tx *sql.Tx, q *db.Queries, operator Actor, staffID int64, adding int) error {
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM user WHERE id = ? AND is_staff = TRUE FOR UPDATE`, staffID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.ErrUnauthorized
	}
	if err != nil {
		return err
	}
	if err := operator.confirm(ctx, q); err != nil {
		return err
	}
	used, err := countStaffUsersCreatedSince(ctx, tx, staffID, staffDayStart(time.Now()))
	if err != nil {
		return err
	}
	remaining := max(0, StaffDailyUserLimit-int(used))
	if adding > remaining {
		return httpx.Newf(http.StatusTooManyRequests, "staff_user_quota_exceeded",
			"今日创建额度不足，剩余 %d 个", remaining)
	}
	return nil
}

// staffPlanAllowed applies an optional per-site plan allow-list. A staff
// without a configured staff_site (or with an empty allow-list) may use any
// valid plan; when the list is configured, it must contain the requested plan.
func staffPlanAllowed(ctx context.Context, tx *sql.Tx, staffID, planID int64) error {
	var raw []byte
	err := tx.QueryRowContext(ctx, `SELECT permissions FROM staff_site WHERE staff_id = ?`, staffID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var permissions SubSitePermissions
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &permissions); err != nil {
			return err
		}
	}
	if len(permissions.AllowedPlanIDs) == 0 || slices.Contains(permissions.AllowedPlanIDs, planID) {
		return nil
	}
	return httpx.Invalid("套餐不正确")
}

func staffPassword() string {
	return rand.Text()
}

func validateStaffUserPlan(planID *int64, period billing.Period) error {
	if err := userPlanPeriodValid(planID, period); err != nil {
		return err
	}
	if planID != nil && period == "" {
		return httpx.Invalid("请选择套餐周期")
	}
	return nil
}

// StaffCreateUser creates one customer account under the authenticated staff.
// inviter_id is forced to staffID, admin/staff flags are never set, and all
// sensitive payload fields are ignored.
func (a *Accounts) StaffCreateUser(ctx context.Context, operator Actor, staffID int64, in StaffCreateUserInput) (*StaffCreatedUser, error) {
	if staffID <= 0 {
		return nil, httpx.ErrUnauthorized
	}
	email, err := normalizeEmail(in.Email)
	if err != nil {
		return nil, err
	}
	if err := validateStaffUserPlan(in.PlanID, in.Period); err != nil {
		return nil, err
	}
	if in.Password != "" {
		if err := validatePassword(in.Password); err != nil {
			return nil, err
		}
	}

	unlock := a.lockStaffCreation(staffID)
	defer unlock()

	taken, err := a.store.ExistingEmails(ctx, []string{email})
	if err != nil {
		return nil, err
	}
	if len(taken) > 0 {
		return nil, errEmailTaken
	}
	password := in.Password
	if password == "" {
		password = staffPassword()
	}
	hash, err := a.hash(ctx, password)
	if err != nil {
		return nil, err
	}
	var users []CreatedUser
	err = a.store.TxReadCommitted(ctx, func(tx *sql.Tx, q *db.Queries) error {
		if err := a.lockStaffQuota(ctx, tx, q, operator, staffID, 1); err != nil {
			return err
		}
		var createErr error
		users, createErr = a.createUsersTx(ctx, tx, q, userCreateOptions{
			ScopeStaffID: staffID, Source: ApprovalStaffCreate, Origin: "staff",
			InviterID: &staffID, PlanID: in.PlanID, Period: in.Period, ApprovedBy: staffID,
		}, []string{email}, []string{password}, []string{hash})
		return createErr
	})
	if err != nil {
		return nil, err
	}
	return &users[0], nil
}

// StaffCreateUsers creates a crypto-random batch inside one transaction. Emails
// are regenerated on collisions, individual passwords are random, and all
// accounts share the same 100/day quota with single creation.
func (a *Accounts) StaffCreateUsers(ctx context.Context, operator Actor, staffID int64, in StaffBatchCreateInput) (*StaffBatchCreateResult, error) {
	if staffID <= 0 {
		return nil, httpx.ErrUnauthorized
	}
	if in.Count < 1 || in.Count > StaffDailyUserLimit {
		return nil, httpx.Invalidf("数量应在 1 到 %d 之间", StaffDailyUserLimit)
	}
	suffix, err := normalizeEmailSuffix(in.EmailSuffix)
	if err != nil {
		return nil, err
	}
	if err := validateStaffUserPlan(in.PlanID, in.Period); err != nil {
		return nil, err
	}
	if in.Password != "" {
		if err := validatePassword(in.Password); err != nil {
			return nil, err
		}
	}

	unlock := a.lockStaffCreation(staffID)
	defer unlock()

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
	var result *StaffBatchCreateResult
	err = a.store.TxReadCommitted(limited, func(tx *sql.Tx, q *db.Queries) error {
		if err := a.lockStaffQuota(ctx, tx, q, operator, staffID, in.Count); err != nil {
			return err
		}
		emails, err := a.randomEmails(ctx, q, suffix, in.Count)
		if err != nil {
			return err
		}
		users, err := a.createUsersTx(ctx, tx, q, userCreateOptions{
			ScopeStaffID: staffID, Source: ApprovalStaffCreate, Origin: "staff",
			InviterID: &staffID, PlanID: in.PlanID, Period: in.Period, ApprovedBy: staffID,
		}, emails, passwords, hashes)
		if err != nil {
			return err
		}
		used, err := countStaffUsersCreatedSince(ctx, tx, staffID, staffDayStart(time.Now()))
		if err != nil {
			return err
		}
		quota := StaffUserQuota{DailyLimit: StaffDailyUserLimit, UsedToday: int(used)}
		quota.RemainingToday = max(0, quota.DailyLimit-quota.UsedToday)
		result = &StaffBatchCreateResult{Items: users, Quota: quota}
		return nil
	})
	if err != nil && limited.Err() != nil && ctx.Err() == nil {
		return nil, httpx.New(http.StatusServiceUnavailable, "busy", "生成时间过长，没有创建任何用户，请减少数量后重试")
	}
	if err != nil {
		return nil, err
	}
	return result, nil
}
