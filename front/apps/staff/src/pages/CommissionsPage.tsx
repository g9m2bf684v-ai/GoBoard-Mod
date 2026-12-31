import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { FormModal } from "@goboard/shared/components/dialog"
import { InputField, MoneyField, SelectField } from "@goboard/shared/components/fields"
import { PageHeader } from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { StatCard } from "@goboard/shared/components/stat-card"
import { Tabs } from "@goboard/shared/components/tabs"
import { Toast } from "@goboard/shared/components/toast"
import {
  MAX_WITHDRAWAL_ACCOUNT,
  WithdrawalStatusBadge,
} from "@goboard/shared/components/withdrawal"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { ApiError } from "@goboard/shared/lib/api-client"
import { DateTimeText } from "@goboard/shared/components/page"
import { t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { Paging } from "@goboard/shared/lib/paging"
import { Coins, HandCoins, Wallet } from "lucide-react"
import { useState } from "react"

import { staffApi } from "../api/staff"

export function CommissionsPage() {
  const [commissionPage, setCommissionPage] = useState<Paging>(() => Paging.first())
  const [withdrawalPage, setWithdrawalPage] = useState<Paging>(() => Paging.first())
  const [withdrawOpen, setWithdrawOpen] = useState(false)
  const overview = useQuery((signal) => staffApi.invites(signal), "")
  const commissions = useQuery(
    (signal) => staffApi.commissions(commissionPage, signal),
    commissionPage.toString()
  )
  const withdrawals = useQuery(
    (signal) => staffApi.withdrawals(withdrawalPage, signal),
    withdrawalPage.toString()
  )
  const data = overview.data
  const methods = data?.withdraw_methods ?? []
  const canWithdraw =
    !!data &&
    data.withdraw_enabled &&
    !data.withdrawal_pending &&
    data.commission_balance >= data.withdraw_min &&
    methods.length > 0

  return (
    <>
      <PageHeader title={t("佣金与提现")}>
        <Button disabled={!canWithdraw} onClick={() => setWithdrawOpen(true)}>
          <HandCoins />
          {t("申请提现")}
        </Button>
      </PageHeader>
      <QueryView query={overview}>
        {() => (
          <>
            <ul className="mb-5 grid grid-cols-2 gap-3 md:grid-cols-3">
              <StatCard
                icon={Wallet}
                label={t("可提现佣金")}
                value={Money.format(data?.commission_balance ?? 0)}
              />
              <StatCard
                icon={Coins}
                label={t("累计佣金")}
                value={Money.format(data?.earned ?? 0)}
              />
              <StatCard
                icon={HandCoins}
                label={t("待结算")}
                value={Money.format(data?.pending ?? 0)}
                hint={t("佣金比例 {{rate}}%", { rate: data?.commission_rate ?? 0 })}
              />
            </ul>
            {data?.withdrawal_pending && (
              <p className="mb-4 text-sm text-muted-foreground">
                {t("已有一笔提现正在审核中，审核完成后才能再次申请。")}
              </p>
            )}
            {data && !data.withdraw_enabled && (
              <p className="mb-4 text-sm text-muted-foreground">
                {t("当前未开放在线提现。")}
              </p>
            )}
            <Tabs
              label={t("佣金与提现")}
              tabs={[
                {
                  value: "commissions",
                  label: t("佣金记录"),
                  content: () => (
                    <QueryView query={commissions}>
                      {(page) => (
                        <>
                          <DataList
                            label={t("佣金")}
                            rows={page.items}
                            rowKey={(row) => row.id}
                            empty={t("暂无佣金记录")}
                            columns={[
                              { header: t("级别"), cell: (row) => `#${row.level}` },
                              { header: t("购买用户"), cell: (row) => <bdi>{row.email}</bdi> },
                              {
                                header: t("订单号"),
                                cell: (row) => <span className="font-mono text-xs">{row.order_no}</span>,
                              },
                              {
                                header: t("订单金额"),
                                cell: (row) => Money.format(row.order_amount),
                              },
                              { header: t("佣金"), cell: (row) => Money.format(row.amount) },
                              {
                                header: t("时间"),
                                cell: (row) => <DateTimeText iso={row.created_at} />,
                              },
                            ]}
                            mobileRow={(row) => (
                              <div className="grid min-w-0 gap-1 px-3 py-2">
                                <div className="flex items-center gap-2">
                                  <span className="min-w-0 flex-1 truncate text-sm">{row.email}</span>
                                  <span className="font-medium">{Money.format(row.amount)}</span>
                                </div>
                                <div className="flex flex-wrap gap-x-3 text-xs text-muted-foreground">
                                  <span>#{row.level}</span>
                                  <span className="font-mono">{row.order_no}</span>
                                  <DateTimeText iso={row.created_at} />
                                </div>
                              </div>
                            )}
                          />
                          <Pagination
                            page={commissionPage}
                            total={page.total}
                            onChange={setCommissionPage}
                          />
                        </>
                      )}
                    </QueryView>
                  ),
                },
                {
                  value: "withdrawals",
                  label: t("提现记录"),
                  content: () => (
                    <QueryView query={withdrawals}>
                      {(page) => (
                        <>
                          <DataList
                            label={t("提现")}
                            rows={page.items}
                            rowKey={(row) => row.id}
                            empty={t("暂无提现记录")}
                            columns={[
                              { header: t("金额"), cell: (row) => Money.format(row.amount) },
                              { header: t("方式"), cell: (row) => row.method },
                              { header: t("收款账号"), cell: (row) => <bdi>{row.account}</bdi> },
                              {
                                header: t("状态"),
                                cell: (row) => <WithdrawalStatusBadge status={row.status} />,
                              },
                              { header: t("备注"), cell: (row) => row.note || "—" },
                              {
                                header: t("申请时间"),
                                cell: (row) => <DateTimeText iso={row.created_at} />,
                              },
                            ]}
                            mobileRow={(row) => (
                              <div className="grid min-w-0 gap-1 px-3 py-2">
                                <div className="flex items-center gap-2">
                                  <span className="min-w-0 flex-1">{Money.format(row.amount)}</span>
                                  <WithdrawalStatusBadge status={row.status} />
                                </div>
                                <div className="flex flex-wrap gap-x-3 text-xs text-muted-foreground">
                                  <span>{row.method}</span>
                                  <bdi className="truncate">{row.account}</bdi>
                                  <DateTimeText iso={row.created_at} />
                                </div>
                              </div>
                            )}
                          />
                          <Pagination
                            page={withdrawalPage}
                            total={page.total}
                            onChange={setWithdrawalPage}
                          />
                        </>
                      )}
                    </QueryView>
                  ),
                },
              ]}
            />
          </>
        )}
      </QueryView>
      {withdrawOpen && data && (
        <FormModal
          title={t("申请提现")}
          onClose={() => setWithdrawOpen(false)}
          onSubmit={async (values) => {
            const amount = values.cents("amount") ?? 0
            if (amount <= 0) {
              throw new ApiError(400, "invalid_amount", t("提现金额必须大于 0"))
            }
            if (amount < data.withdraw_min) {
              throw new ApiError(400, "invalid_amount", t("未达到最低提现金额"))
            }
            if (amount > data.commission_balance) {
              throw new ApiError(400, "insufficient_balance", t("提现金额不能超过可提现佣金"))
            }
            await staffApi.requestWithdrawal({
              amount,
              method: values.text("method"),
              account: values.text("account"),
            })
            Toast.success(t("提现申请已提交"))
            setWithdrawOpen(false)
            overview.reload()
            withdrawals.reload()
          }}
        >
          <MoneyField label={t("提现金额")} name="amount" required />
          <p className="text-xs text-muted-foreground">
            {t("最低提现 {{amount}}，可提现 {{balance}}。", {
              amount: Money.format(data.withdraw_min),
              balance: Money.format(data.commission_balance),
            })}
          </p>
          <SelectField label={t("提现方式")} name="method" required>
            {methods.map((method) => (
              <option key={method} value={method}>
                {method}
              </option>
            ))}
          </SelectField>
          <InputField
            label={t("收款账号")}
            name="account"
            required
            maxLength={MAX_WITHDRAWAL_ACCOUNT}
          />
        </FormModal>
      )}
    </>
  )
}
