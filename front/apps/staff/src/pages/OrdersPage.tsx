import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { SelectField } from "@goboard/shared/components/fields"
import { PageHeader } from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { OrderStatusBadge } from "@goboard/shared/components/order"
import { QueryView } from "@goboard/shared/components/query-view"
import { DateTimeText } from "@goboard/shared/components/page"
import { Badge } from "@goboard/shared/components/status-badge"
import { Toast } from "@goboard/shared/components/toast"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { orderTypeNames, periodNames } from "@goboard/shared/lib/billing"
import { Money } from "@goboard/shared/lib/money"
import { Paging } from "@goboard/shared/lib/paging"
import { Plus, RefreshCw } from "lucide-react"
import { useState } from "react"
import { useSearchParams } from "react-router"

import { approvalSources, staffApi } from "../api/staff"
import { CreateOrderDialog } from "./CreateOrderDialog"

export function OrdersPage() {
  const [params, setParams] = useSearchParams()
  const [page, setPage] = useState<Paging>(() => Paging.first())
  const [status, setStatus] = useState("")
  const [creating, setCreating] = useState(false)
  const rawClient = Number(params.get("client"))
  const client = Number.isInteger(rawClient) && rawClient > 0 ? rawClient : null
  const orders = useQuery(
    (signal) => staffApi.orders(page, { status, client }, signal),
    JSON.stringify([page.toString(), status, client])
  )

  return (
    <>
      <PageHeader title={t("订单管理")}>
        <div className="flex flex-wrap gap-2">
          <Button onClick={() => setCreating(true)}>
            <Plus />
            {t("创建订单")}
          </Button>
          <Button variant="outline" onClick={orders.reload}>
            <RefreshCw />
            {t("刷新")}
          </Button>
        </div>
      </PageHeader>
      <p className="mb-4 text-sm text-muted-foreground">
        {t("仅显示属于我的客户的订单。")}
      </p>
      <div className="mb-4 flex flex-wrap items-end gap-3">
        <SelectField
          label={t("状态")}
          value={status}
          onChange={(event) => {
            setStatus(event.target.value)
            setPage(page.to(1))
          }}
        >
          <option value="">{t("全部")}</option>
          <option value="pending">{t("待支付")}</option>
          <option value="processing">{t("已支付")}</option>
          <option value="completed">{t("已完成")}</option>
          <option value="cancelled">{t("已取消")}</option>
          <option value="surplused">{t("已折抵")}</option>
        </SelectField>
        {client && (
          <Button
            variant="outline"
            onClick={() => {
              params.delete("client")
              setParams(params, { replace: true })
              setPage(page.to(1))
            }}
          >
            {t("清除客户筛选")}
          </Button>
        )}
      </div>
      <QueryView query={orders}>
        {(data) => (
          <>
            <DataList
              label={t("订单")}
              rows={data.items}
              rowKey={(row) => row.id}
              empty={t("暂无订单")}
              columns={[
                {
                  header: t("订单号"),
                  cell: (row) => <span className="font-mono text-xs">{row.order_no}</span>,
                },
                { header: t("邮箱"), cell: (row) => <bdi>{row.email}</bdi> },
                { header: t("套餐", { context: "item" }), cell: (row) => row.plan_name },
                { header: t("周期"), cell: (row) => t(periodNames[row.period]) },
                { header: t("类型"), cell: (row) => t(orderTypeNames[row.type]) },
                {
                  header: t("金额"),
                  cell: (row) => Money.format(row.total_amount + row.handling_amount),
                },
                {
                  header: t("预计佣金"),
                  cell: (row) => Money.format(row.commission_amount),
                },
                {
                  header: t("状态"),
                  cell: (row) => <OrderStatusBadge status={row.status} />,
                },
                {
                  header: t("审批来源"),
                  cell: (row) =>
                    row.approval_source ? (
                      <Badge
                        tone={
                          row.approval_source === "staff_create"
                            ? "warning"
                            : "neutral"
                        }
                      >
                        {t(approvalSources[row.approval_source])}
                      </Badge>
                    ) : (
                      "—"
                    ),
                },
                {
                  header: t("创建时间"),
                  cell: (row) => <DateTimeText iso={row.created_at} />,
                },
              ]}
              mobileRow={(row) => (
                <div className="grid min-w-0 gap-1 px-3 py-2">
                  <div className="flex min-w-0 items-center gap-2">
                    <span className="min-w-0 flex-1 truncate font-mono text-xs">
                      {row.order_no}
                    </span>
                    <OrderStatusBadge status={row.status} />
                  </div>
                  <div className="flex min-w-0 flex-wrap gap-x-3 gap-y-0.5 text-xs text-muted-foreground">
                    <span className="truncate">{row.email}</span>
                    <span>{row.plan_name}</span>
                    <span>{t(orderTypeNames[row.type])}</span>
                    <span>{Money.format(row.total_amount + row.handling_amount)}</span>
                    <span>
                      {t("预计佣金")} {Money.format(row.commission_amount)}
                    </span>
                    {row.approval_source && (
                      <span>
                        {t(approvalSources[row.approval_source])}
                      </span>
                    )}
                    <DateTimeText iso={row.created_at} />
                  </div>
                </div>
              )}
            />
            <Pagination page={page} total={data.total} onChange={setPage} />
          </>
        )}
      </QueryView>
      {creating && (
        <CreateOrderDialog
          onClose={() => setCreating(false)}
          onDone={() => {
            setCreating(false)
            Toast.success(t("订单已创建"))
            orders.reload()
          }}
        />
      )}
    </>
  )
}
