package service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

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
	DailyLimit     int `json:"daily_limit"`
	UsedToday      int `json:"used_today"`
	RemainingToday int `json:"remaining_today"`
	// Unlimited is true for the Admin full-scope view. Staff callers get the
	// hard 100/day budget and keep using the numeric fields.
	Unlimited bool `json:"unlimited,omitempty"`
}

// StaffCreateUserInput is a single customer account created by staff.
type StaffCreateUserInput struct {
	Email     string     `json:"email"`
	Password  string     `json:"password"`
	PlanID    *int64     `json:"plan_id"`
	ExpiredAt *time.Time `json:"expired_at"`
	Remarks   string     `json:"remarks"`
	// InviterID is honored only for Admin full-scope calls. Staff callers
	// always get inviter_id = their own ID, regardless of this field.
	InviterID *int64 `json:"inviter_id"`
}

// StaffBatchCreateInput creates numbered customer accounts. Emails are
// email_prefix + 1..count + email_suffix, for example user1@example.com.
type StaffBatchCreateInput struct {
	EmailPrefix string     `json:"email_prefix"`
	EmailSuffix string     `json:"email_suffix"`
	Count       int        `json:"count"`
	Password    string     `json:"password"`
	PlanID      *int64     `json:"plan_id"`
	ExpiredAt   *time.Time `json:"expired_at"`
	Remarks     string     `json:"remarks"`
	// InviterID is honored only for Admin full-scope calls.
	InviterID *int64 `json:"inviter_id"`
}

// StaffCreatedUser contains one-time login credentials. Passwords are never
// persisted in plaintext and cannot be retrieved again after this response.
type StaffCreatedUser struct {
	Email    string `json:"email"`
	Password string `json:"password"`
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
// The Admin full-scope view is unlimited.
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

func validateStaffInviter(ctx context.Context, tx *sql.Tx, inviterID int64) error {
	var isStaff, isAdmin bool
	err := tx.QueryRowContext(ctx, `SELECT is_staff, is_admin FROM user WHERE id = ?`, inviterID).
		Scan(&isStaff, &isAdmin)
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.Invalid("邀请人不存在")
	}
	if err != nil {
		return err
	}
	if !isStaff || isAdmin {
		return httpx.Invalid("邀请人必须是 Staff")
	}
	return nil
}

func validateStaffPlanID(planID *int64) error {
	if planID != nil && *planID <= 0 {
		return httpx.Invalid("套餐不正确")
	}
	return nil
}

func staffPassword() string {
	return rand.Text()
}

// StaffCreateUser creates one customer account under the authenticated staff.
// inviter_id is forced to staffID, and the admin/staff flags are never set.
func (a *Accounts) StaffCreateUser(ctx context.Context, operator Actor, staffID int64, in StaffCreateUserInput) (*StaffCreatedUser, error) {
	if staffID < 0 {
		return nil, httpx.ErrUnauthorized
	}
	email, err := normalizeEmail(in.Email)
	if err != nil {
		return nil, err
	}
	if err := validateStaffPlanID(in.PlanID); err != nil {
		return nil, err
	}
	if in.ExpiredAt, err = normalizeExpiry(in.ExpiredAt); err != nil {
		return nil, err
	}
	if err := normalizeRemarks(&in.Remarks); err != nil {
		return nil, err
	}
	if in.Password != "" {
		if err := validatePassword(in.Password); err != nil {
			return nil, err
		}
	}

	var inviterID *int64
	if staffID > 0 {
		inviterID = &staffID
	} else {
		inviterID = in.InviterID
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
	users, err := a.insertStaffUsers(ctx, operator, staffID, inviterID, []string{email}, []string{password}, []string{hash},
		in.PlanID, in.ExpiredAt, in.Remarks)
	if err != nil {
		return nil, err
	}
	return &users[0], nil
}

// staffBatchEmails validates and expands a numbered batch. The returned emails
// are normalized and unique.
func staffBatchEmails(in StaffBatchCreateInput) ([]string, error) {
	prefix := strings.TrimSpace(in.EmailPrefix)
	suffix := strings.TrimSpace(in.EmailSuffix)
	if in.Count < 1 || in.Count > StaffDailyUserLimit {
		return nil, httpx.Invalidf("数量应在 1 到 %d 之间", StaffDailyUserLimit)
	}
	if prefix == "" {
		return nil, httpx.Invalid("请填写邮箱前缀")
	}
	if suffix == "" {
		return nil, httpx.Invalid("邮箱格式不正确")
	}
	if !strings.HasPrefix(suffix, "@") {
		suffix = "@" + suffix
	}
	emails := make([]string, in.Count)
	seen := make(map[string]struct{}, in.Count)
	for i := range emails {
		email, err := normalizeEmail(prefix + strconv.Itoa(i+1) + suffix)
		if err != nil {
			return nil, err
		}
		if _, exists := seen[email]; exists {
			return nil, httpx.Invalid("邮箱格式不正确")
		}
		seen[email] = struct{}{}
		emails[i] = email
	}
	return emails, nil
}

// StaffCreateUsers creates a numbered batch inside one transaction. If any
// email exists, nothing is created. All accounts are counted against the same
// 100/day quota as StaffCreateUser.
func (a *Accounts) StaffCreateUsers(ctx context.Context, operator Actor, staffID int64, in StaffBatchCreateInput) ([]StaffCreatedUser, error) {
	if staffID < 0 {
		return nil, httpx.ErrUnauthorized
	}
	emails, err := staffBatchEmails(in)
	if err != nil {
		return nil, err
	}
	if err := validateStaffPlanID(in.PlanID); err != nil {
		return nil, err
	}
	if in.ExpiredAt, err = normalizeExpiry(in.ExpiredAt); err != nil {
		return nil, err
	}
	if err := normalizeRemarks(&in.Remarks); err != nil {
		return nil, err
	}
	if in.Password != "" {
		if err := validatePassword(in.Password); err != nil {
			return nil, err
		}
	}

	var inviterID *int64
	if staffID > 0 {
		inviterID = &staffID
	} else {
		inviterID = in.InviterID
	}
	unlock := a.lockStaffCreation(staffID)
	defer unlock()

	taken, err := a.store.ExistingEmails(ctx, emails)
	if err != nil {
		return nil, err
	}
	if len(taken) > 0 {
		return nil, httpx.Conflictf("%d 个邮箱已被使用，如 %s", len(taken), taken[0])
	}

	passwords := make([]string, len(emails))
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
	users, err := a.insertStaffUsers(limited, operator, staffID, inviterID, emails, passwords, hashes,
		in.PlanID, in.ExpiredAt, in.Remarks)
	if err != nil && limited.Err() != nil && ctx.Err() == nil {
		return nil, httpx.New(http.StatusServiceUnavailable, "busy", "生成时间过长，没有创建任何用户，请减少数量后重试")
	}
	return users, err
}

// insertStaffUsers writes all accounts under the staff quota lock. It is
// all-or-nothing: duplicate emails or a quota violation roll back the batch.
func (a *Accounts) insertStaffUsers(ctx context.Context, operator Actor, staffID int64, inviterID *int64, emails, passwords, hashes []string,
	planID *int64, expiredAt *time.Time, remarks string) ([]StaffCreatedUser, error) {
	out := make([]StaffCreatedUser, len(emails))
	err := a.store.TxReadCommitted(ctx, func(tx *sql.Tx, q *db.Queries) error {
		if staffID > 0 {
			if err := a.lockStaffQuota(ctx, tx, q, operator, staffID, len(emails)); err != nil {
				return err
			}
			if planID != nil {
				if err := staffPlanAllowed(ctx, tx, staffID, *planID); err != nil {
					return err
				}
			}
		} else {
			if err := operator.confirm(ctx, q); err != nil {
				return err
			}
			if inviterID != nil {
				if err := validateStaffInviter(ctx, tx, *inviterID); err != nil {
					return err
				}
			}
		}
		for i, email := range emails {
			if _, err := a.insertUser(ctx, q, newUser{
				Email: email, PasswordHash: hashes[i], IsAdmin: false,
				PlanID: planID, ExpiredAt: expiredAt, InviterID: inviterID, Remarks: remarks,
			}); err != nil {
				return err
			}
			out[i] = StaffCreatedUser{Email: email, Password: passwords[i]}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
