package service

import (
	"context"
	"strings"
	"time"

	"goboard/internal/httpx"
)

// BalanceLogFilter is the global balance-log filter. Empty fields mean all.
type BalanceLogFilter struct {
	Account string
	Kind    string
	Keyword string
}

// BalanceLogItem is one row of the global balance history.
type BalanceLogItem struct {
	ID            int64     `json:"id"`
	UserID        int64     `json:"user_id"`
	UserEmail     string    `json:"user_email"`
	Account       string    `json:"account"`
	Kind          string    `json:"kind"`
	Amount        int64     `json:"amount"`
	BalanceAfter  int64     `json:"balance_after"`
	Ref           string    `json:"ref"`
	Note          string    `json:"note"`
	CreatedAt     time.Time `json:"created_at"`
	OperatorEmail string    `json:"operator_email"`
}

// BalanceLogSummary is the income/expense totals for the current filter.
type BalanceLogSummary struct {
	Income  int64 `json:"income"`
	Expense int64 `json:"expense"`
}

func validBalanceKind(kind string) bool {
	switch BalanceKind(kind) {
	case BalanceByAdmin, BalanceOrder, BalanceRefund, BalancePayment, BalanceSurplus,
		BalanceCommission, BalanceTransfer, BalanceWithdraw, BalanceGiftCard:
		return true
	default:
		return false
	}
}

// AllBalanceLogs returns all balance and commission changes, newest first.
func (a *Accounts) AllBalanceLogs(ctx context.Context, f BalanceLogFilter, page httpx.Page) ([]BalanceLogItem, int64, BalanceLogSummary, error) {
	var summary BalanceLogSummary
	f.Account = strings.TrimSpace(f.Account)
	f.Kind = strings.TrimSpace(f.Kind)
	f.Keyword = strings.TrimSpace(f.Keyword)
	if f.Account != string(AccountBalance) && f.Account != string(AccountCommission) {
		if f.Account != "" {
			return nil, 0, summary, httpx.Invalid("余额类型不正确")
		}
	}
	if f.Kind != "" && !validBalanceKind(f.Kind) {
		return nil, 0, summary, httpx.Invalid("变动类型不正确")
	}
	if len([]rune(f.Keyword)) > 255 {
		return nil, 0, summary, httpx.Invalid("关键词不能超过 255 个字符")
	}
	where := []string{"1=1"}
	args := []any{}
	if f.Account != "" {
		where = append(where, "l.account = ?")
		args = append(args, f.Account)
	}
	if f.Kind != "" {
		where = append(where, "l.kind = ?")
		args = append(args, f.Kind)
	}
	if f.Keyword != "" {
		like := "%" + f.Keyword + "%"
		where = append(where, "(u.email LIKE ? OR l.ref LIKE ? OR l.note LIKE ?)")
		args = append(args, like, like, like)
	}
	from := ` FROM balance_log l LEFT JOIN user u ON u.id = l.user_id LEFT JOIN user op ON op.id = l.operator_id`
	cond := " WHERE " + strings.Join(where, " AND ")
	var total int64
	if err := a.store.DB.QueryRowContext(ctx,
		`SELECT COUNT(*), COALESCE(SUM(CASE WHEN l.amount > 0 THEN l.amount ELSE 0 END), 0),
		        COALESCE(SUM(CASE WHEN l.amount < 0 THEN l.amount ELSE 0 END), 0)`+from+cond, args...).
		Scan(&total, &summary.Income, &summary.Expense); err != nil {
		return nil, 0, summary, err
	}
	queryArgs := append(append([]any{}, args...), page.Limit, page.Offset)
	rows, err := a.store.DB.QueryContext(ctx, `SELECT l.id, l.user_id, COALESCE(u.email, ''), l.account, l.kind,
		l.amount, l.balance_after, l.ref, l.note, l.created_at, COALESCE(op.email, '')`+from+cond+
		` ORDER BY l.id DESC LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, summary, err
	}
	defer rows.Close()
	items := make([]BalanceLogItem, 0, page.Limit)
	for rows.Next() {
		var item BalanceLogItem
		if err := rows.Scan(&item.ID, &item.UserID, &item.UserEmail, &item.Account, &item.Kind,
			&item.Amount, &item.BalanceAfter, &item.Ref, &item.Note, &item.CreatedAt, &item.OperatorEmail); err != nil {
			return nil, 0, summary, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, summary, err
	}
	return items, total, summary, nil
}
