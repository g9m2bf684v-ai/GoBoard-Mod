import { ActionMenu } from "@goboard/shared/components/action-menu"
import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { ConfirmDialog } from "@goboard/shared/components/dialog"
import { OrderStatusBadge } from "@goboard/shared/components/order"
import { Badge, type Tone } from "@goboard/shared/components/status-badge"
import { DateTimeText } from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { orderTypeNames, periodNames } from "@goboard/shared/lib/billing"
import { t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { X } from "lucide-react"
import { useState } from "react"

import {
  approvalSources,
  commissionStatuses,
  ordersApi,
  type ApprovalSource,
  type Order,
  type OrderFilter,
} from "../api/orders"
import { useListParams } from "../use-list-params"
import { OrderDetailModal } from "./OrderDetailModal"
import { UserLink } from "./UserLink"

const approvalTones: Record<ApprovalSource, Tone> = {
  payment: "good",
  admin_create: "primary",
  admin_approve: "neutral",
  staff_create: "warning",
  balance: "neutral",
  free_coupon: "neutral",
}

type OrderDialog =
  { kind: "detail"; id: number } | { kind: "pay" | "cancel"; order: Order }

// 订单列表及其操作。没有 onClearUser 时是某个用户的订单，不显示用户列
export function OrderList({
  filter,
  onClearUser,
}: {
  filter: Partial<OrderFilter>
  onClearUser?: () => void
}) {
  const { params, page, sort, setPage, setSort } = useListParams()
  const query = { ...filter, sort: params.get("sort") ?? "" }
  const orders = useQuery(
    (signal) => ordersApi.list(page, query, signal),
    JSON.stringify([page, query])
  )
  const [dialog, setDialog] = useState<OrderDialog>()
  const close = () => setDialog(undefined)
  const user = {
    header: t("用户", { context: "item" }),
    key: "user",
    long: true,
    cell: (order: Order) => <UserLink id={order.user_id} email={order.email} />,
  }

  return (
    <>
      <QueryView query={orders}>
        {({ items, total }) => (
          <>
            {filter.user_id && onClearUser && (
              <Button
                variant="outline"
                className="mb-4 h-auto min-h-11 max-w-full py-2 text-start wrap-anywhere whitespace-normal compact:h-auto compact:min-h-9"
                onClick={onClearUser}
              >
                {t("用户：{{name}}", {
                  name: items[0]?.email ?? filter.user_id,
                })}
                <X aria-label={t("清除")} />
              </Button>
            )}
            <DataList
              name="orders"
              label={t("订单")}
              rows={items}
              rowKey={(order) => order.id}
              empty={t("没有符合条件的订单")}
              sort={sort}
              onSort={setSort}
              columns={[
                {
                  header: t("订单号"),
                  cell: (order) => (
                    <span className="font-mono text-xs wrap-anywhere">
                      {order.order_no}
                    </span>
                  ),
                },
                ...(onClearUser ? [user] : []),
                {
                  header: t("套餐", { context: "item" }),
                  key: "plan",
                  long: true,
                  cell: (order) => (
                    <>
                      <bdi>{order.plan_name}</bdi> ·{" "}
                      {t(periodNames[order.period])}
                    </>
                  ),
                },
                {
                  header: t("类型"),
                  key: "type",
                  cell: (order) => t(orderTypeNames[order.type]),
                },
                {
                  header: t("状态"),
                  key: "status",
                  cell: (order) => <OrderStatusBadge status={order.status} />,
                },
                {
                  header: t("审批来源"),
                  key: "approval_source",
                  cell: (order) =>
                    order.approval_source ? (
                      <Badge tone={approvalTones[order.approval_source]}>
                        {t(approvalSources[order.approval_source])}
                      </Badge>
                    ) : (
                      "—"
                    ),
                },
                {
                  header: t("应付金额"),
                  key: "total_amount",
                  sortable: true,
                  cell: (order) =>
                    Money.format(order.total_amount + order.handling_amount),
                },
                {
                  header: t("佣金"),
                  key: "commission_amount",
                  hidden: true,
                  sortable: true,
                  cell: (order) =>
                    order.commission_status
                      ? `${Money.format(order.commission_amount)} · ${t(commissionStatuses[order.commission_status])}`
                      : "—",
                },
                {
                  header: t("创建时间"),
                  key: "created_at",
                  sortable: true,
                  cell: (order) => <DateTimeText iso={order.created_at} />,
                },
                {
                  header: t("支付时间"),
                  key: "paid_at",
                  hidden: true,
                  sortable: true,
                  cell: (order) =>
                    order.paid_at === null ? (
                      "—"
                    ) : (
                      <DateTimeText iso={order.paid_at} />
                    ),
                },
              ]}
              actions={(order) => (
                <ActionMenu
                  label={t("更多操作 {{name}}", { name: order.order_no })}
                  actions={[
                    {
                      label: t("详情"),
                      onSelect: () =>
                        setDialog({ kind: "detail", id: order.id }),
                    },
                    ...(order.status === "pending"
                      ? [
                          {
                            label: t("标记已支付"),
                            onSelect: () =>
                              setDialog({ kind: "pay", order }),
                          },
                          {
                            label: t("取消订单"),
                            destructive: true,
                            onSelect: () =>
                              setDialog({ kind: "cancel", order }),
                          },
                        ]
                      : []),
                  ]}
                />
              )}
              mobileRow={(order, parts) => (
                <div className="relative min-w-0 px-3 py-1.5">
                  <div className="flex min-w-0 items-center gap-2 pe-10">
                    <span className="min-w-0 flex-1 truncate font-mono text-xs">
                      {order.order_no}
                    </span>
                    <OrderStatusBadge status={order.status} />
                  </div>
                  <div className="mt-0.5 flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5 text-xs text-muted-foreground">
                    {onClearUser && (
                      <UserLink id={order.user_id} email={order.email} />
                    )}
                    <span className="truncate">
                      <bdi>{order.plan_name}</bdi> ·{" "}
                      {t(periodNames[order.period])}
                    </span>
                    <span className="font-medium text-foreground tabular-nums">
                      {Money.format(
                        order.total_amount + order.handling_amount
                      )}
                    </span>
                  </div>
                  <div className="mt-0.5 flex min-w-0 flex-wrap items-center gap-x-2 text-xs text-muted-foreground">
                    <span>{t(orderTypeNames[order.type])}</span>
                    {order.approval_source && (
                      <span>{t(approvalSources[order.approval_source])}</span>
                    )}
                    <span aria-hidden>•</span>
                    <DateTimeText iso={order.created_at} />
                  </div>
                  <div className="absolute end-1 top-1">{parts.actions}</div>
                </div>
              )}
            />
            <Pagination
              page={page}
              total={total}
              onChange={setPage}
            />
          </>
        )}
      </QueryView>
      {dialog && (
        <OrderDialogs
          dialog={dialog}
          onOpen={(id) => setDialog({ kind: "detail", id })}
          onDone={() => {
            close()
            orders.reload()
          }}
          onChange={orders.reload}
          onClose={close}
        />
      )}
    </>
  )
}

function OrderDialogs({
  dialog,
  onOpen,
  onDone,
  onChange,
  onClose,
}: {
  dialog: OrderDialog
  onOpen: (id: number) => void
  onDone: () => void
  // 订单已变化，但不关闭弹窗
  onChange: () => void
  onClose: () => void
}) {
  switch (dialog.kind) {
    case "detail":
      return (
        <OrderDetailModal
          id={dialog.id}
          onOpen={onOpen}
          onChange={onChange}
          onClose={onClose}
        />
      )
    case "pay":
      return (
        <ConfirmDialog
          title={t("标记为已支付？")}
          description={payDescription(dialog.order)}
          confirmLabel={t("标记已支付")}
          onClose={onClose}
          onConfirm={async () => {
            await ordersApi.markPaid(dialog.order.id)
            onDone()
          }}
        />
      )
    case "cancel":
      return (
        <ConfirmDialog
          title={t("取消订单？")}
          description={t("取消后无法恢复，抵扣的余额将退回用户。")}
          confirmLabel={t("取消订单")}
          onClose={onClose}
          onConfirm={async () => {
            await ordersApi.cancel(dialog.order.id)
            onDone()
          }}
        />
      )
    default:
      return dialog satisfies never
  }
}

function payDescription(order: Order): string {
  const values = {
    email: order.email,
    plan: order.plan_name,
    amount: Money.format(order.total_amount),
  }
  return order.credited > 0
    ? t(
        "将为 {{email}} 开通“{{plan}}”，入账 {{amount}}，不含手续费。此前收到的 {{credited}} 已存入用户余额。",
        { ...values, credited: Money.format(order.credited) }
      )
    : t("将为 {{email}} 开通“{{plan}}”，入账 {{amount}}，不含手续费。", values)
}
