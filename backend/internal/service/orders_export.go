package service

import (
	"context"
	"io"
	"slices"
	"strconv"
	"strings"

	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/store/db"
)

// Export streams the filtered order list as CSV. It walks the same filter
// builder as List so the export cannot silently use a different predicate.
func (o *Orders) Export(ctx context.Context, f OrderFilter) (func(io.Writer, httpx.Translate) error, error) {
	emptyQuery := !isVisibleASCII(strings.TrimSpace(f.Query)) || !isVisibleASCII(strings.TrimSpace(f.Inviter))
	q, err := f.query()
	if err != nil {
		return nil, err
	}
	return func(w io.Writer, translate httpx.Translate) error {
		out, err := newCSV(w)
		if err != nil {
			return err
		}
		header := []httpx.Term{
			"订单号", "邮箱", "所属员工", "套餐", "周期", "订单金额", "状态", "支付方式", "审批来源", "审批人", "创建时间", "支付时间",
		}
		cells := make([]string, len(header))
		for i, term := range header {
			cells[i] = translate(term)
		}
		if err := out.row(cells...); err != nil {
			return err
		}
		if emptyQuery {
			return out.finish()
		}
		var after int64
		for {
			args := append(append([]any{}, q.args...), after, batchSize)
			ids, err := o.ids(ctx, "SELECT id"+q.from()+" AND id > ? ORDER BY id LIMIT ?", args...)
			if err != nil {
				return err
			}
			if len(ids) == 0 {
				break
			}
			rows, err := o.store.OrdersByIDs(ctx, ids)
			if err != nil {
				return err
			}
			audits, err := o.OrderAudit(ctx, ids)
			if err != nil {
				return err
			}
			payments := make([]*int64, 0, len(rows))
			for i := range rows {
				payments = append(payments, rows[i].Order.PaymentID)
			}
			names, err := o.paymentNames(ctx, payments...)
			if err != nil {
				return err
			}
			slices.SortFunc(rows, func(a, b db.OrdersByIDsRow) int {
				return slices.Index(ids, a.Order.ID) - slices.Index(ids, b.Order.ID)
			})
			for i := range rows {
				row := &rows[i]
				order := &row.Order
				amount := order.TotalAmount + order.HandlingAmount
				payment := ""
				if order.PaymentID != nil {
					payment = names[*order.PaymentID]
				}
				audit := audits[order.ID]
				approvalLabel := translate(approvalSourceTerm(ApprovalSource(audit.ApprovalSource)))
				if audit.ApprovalSource == "" {
					approvalLabel = ""
				}
				if err := out.row(
					order.OrderNo,
					row.Email,
					audit.StaffEmail,
					order.PlanName,
					translate(periodTerm(order.Period)),
					csvMoney(amount),
					translate(orderStatusTerm(order.Status)),
					payment,
					approvalLabel,
					audit.ApproverEmail,
					csvTime(&order.CreatedAt, ""),
					csvTime(order.PaidAt, ""),
				); err != nil {
					return err
				}
			}
			if len(ids) < batchSize {
				break
			}
			after = ids[len(ids)-1]
		}
		return out.finish()
	}, nil
}

func orderStatusTerm(status billing.OrderStatus) httpx.Term {
	switch status {
	case billing.OrderPending:
		return "待支付"
	case billing.OrderProcessing:
		return "开通中"
	case billing.OrderCompleted:
		return "已完成"
	case billing.OrderCancelled:
		return "已取消"
	case billing.OrderSurplused:
		return "已折抵"
	default:
		return httpx.Term(strconv.Quote(string(status)))
	}
}

func periodTerm(period billing.Period) httpx.Term {
	switch period {
	case billing.Weekly:
		return "1周"
	case billing.Monthly:
		return "月付"
	case billing.Quarterly:
		return "季付"
	case billing.HalfYearly:
		return "半年付"
	case billing.Yearly:
		return "年付"
	case billing.TwoYearly:
		return "两年付"
	case billing.ThreeYearly:
		return "三年付"
	case billing.Onetime:
		return "一次性"
	case billing.ResetTraffic:
		return "流量重置"
	default:
		return httpx.Term(string(period))
	}
}

func approvalSourceTerm(source ApprovalSource) httpx.Term {
	switch source {
	case ApprovalPayment:
		return "支付回调"
	case ApprovalAdminCreate:
		return "管理员创建"
	case ApprovalAdminApprove:
		return "管理员手动审批"
	case ApprovalStaffCreate:
		return "员工创建"
	case ApprovalBalance:
		return "余额支付"
	case ApprovalFreeCoupon:
		return "优惠券/免费"
	default:
		return "未知"
	}
}
