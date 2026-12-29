package service

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"

	"goboard/internal/httpx"
)

// PeriodLog is one completed renewal or subscription-change event. Times are Unix
// seconds, matching the v3board history format so existing imports stay readable.
type PeriodLog struct {
	ID             int64     `json:"id"`
	UserID         int64     `json:"user_id"`
	UserEmail      string    `json:"user_email"`
	Type           int       `json:"type"`
	OrderID        *int64    `json:"order_id"`
	OrderNo        string    `json:"order_no"`
	PlanID         *int64    `json:"plan_id"`
	PlanName       string    `json:"plan_name"`
	NewPlanID      *int64    `json:"new_plan_id"`
	NewPlanName    string    `json:"new_plan_name"`
	DeductDays     int64     `json:"deduct_days"`
	OldExpiredAt   int64     `json:"old_expired_at"`
	NewExpiredAt   int64     `json:"new_expired_at"`
	Upload         int64     `json:"u"`
	Download       int64     `json:"d"`
	TransferEnable int64     `json:"transfer_enable"`
	CreatedAt      time.Time `json:"created_at"`
}

// PeriodLogFilter is the admin list filter; zero values mean all records.
type PeriodLogFilter struct {
	// Type is 1 for an early renewal, 2 for a plan change, 0 for all.
	Type    int
	Keyword string
}

// PeriodLogs lists completed renewals and plan changes, newest first.
func (o *Orders) PeriodLogs(ctx context.Context, f PeriodLogFilter, page httpx.Page) ([]PeriodLog, int64, error) {
	if f.Type != 0 && f.Type != 1 && f.Type != 2 {
		return nil, 0, httpx.Invalid("记录类型不正确")
	}
	f.Keyword = strings.TrimSpace(f.Keyword)
	if len([]rune(f.Keyword)) > 255 {
		return nil, 0, httpx.Invalid("关键词不能超过 255 个字符")
	}
	where := []string{"1=1"}
	args := []any{}
	if f.Type != 0 {
		where = append(where, "l.type = ?")
		args = append(args, f.Type)
	}
	if f.Keyword != "" {
		if id, err := strconv.ParseInt(f.Keyword, 10, 64); err == nil && id > 0 {
			where = append(where, "l.order_id = ?")
			args = append(args, id)
		} else {
			like := "%" + f.Keyword + "%"
			where = append(where, "(u.email LIKE ? OR o.order_no LIKE ?)")
			args = append(args, like, like)
		}
	}
	from := ` FROM new_period_log l
		LEFT JOIN user u ON u.id = l.user_id
		LEFT JOIN orders o ON o.id = l.order_id
		LEFT JOIN plan p ON p.id = l.plan_id
		LEFT JOIN plan np ON np.id = l.new_plan_id`
	cond := " WHERE " + strings.Join(where, " AND ")
	var total int64
	if err := o.store.DB.QueryRowContext(ctx, "SELECT COUNT(*)"+from+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	queryArgs := append(append([]any{}, args...), page.Limit, page.Offset)
	rows, err := o.store.DB.QueryContext(ctx, `SELECT l.id, l.user_id, COALESCE(u.email, ''), l.type,
		l.order_id, COALESCE(o.order_no, ''), l.plan_id, COALESCE(p.name, ''), l.new_plan_id, COALESCE(np.name, ''),
		l.deduct_days, l.old_expired_at, l.new_expired_at, l.u, l.d, l.transfer_enable, l.created_at`+from+cond+
		` ORDER BY l.id DESC LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]PeriodLog, 0, page.Limit)
	for rows.Next() {
		var item PeriodLog
		var orderID, planID, newPlanID sql.NullInt64
		if err := rows.Scan(&item.ID, &item.UserID, &item.UserEmail, &item.Type,
			&orderID, &item.OrderNo, &planID, &item.PlanName, &newPlanID, &item.NewPlanName,
			&item.DeductDays, &item.OldExpiredAt, &item.NewExpiredAt, &item.Upload, &item.Download,
			&item.TransferEnable, &item.CreatedAt); err != nil {
			return nil, 0, err
		}
		if orderID.Valid {
			id := orderID.Int64
			item.OrderID = &id
		}
		if planID.Valid {
			id := planID.Int64
			item.PlanID = &id
		}
		if newPlanID.Valid {
			id := newPlanID.Int64
			item.NewPlanID = &id
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}
