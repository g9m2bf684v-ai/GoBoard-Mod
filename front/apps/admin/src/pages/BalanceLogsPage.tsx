import { DataList } from "@goboard/shared/components/data-list"
import { SelectField } from "@goboard/shared/components/fields"
import { ListFilters } from "@goboard/shared/components/list-filters"
import { DateTimeText, PageHeader } from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { SearchForm } from "@goboard/shared/components/search-form"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { I18n, msg, t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"

import { balanceLogsApi } from "../api/balance-logs"
import { useListParams } from "../use-list-params"

const accounts = {
  balance: msg("余额"),
  commission: msg("佣金余额"),
}

const kinds: Record<string, string> = {
  admin: msg("管理员调整"),
  order: msg("下单抵扣"),
  refund: msg("取消订单退回"),
  payment: msg("收款存入"),
  surplus: msg("换套餐差额"),
  commission: msg("邀请佣金"),
  transfer: msg("佣金转余额"),
  withdraw: msg("提现"),
  gift_card: msg("礼品卡"),
}

export function BalanceLogsPage() {
  const { params, page, setPage, setFilter } = useListParams()
  const filter = {
    account: params.get("account") ?? "",
    kind: params.get("kind") ?? "",
    keyword: params.get("keyword") ?? "",
  }
  const logs = useQuery(
    (signal) => balanceLogsApi.list(page, filter, signal),
    JSON.stringify([page, filter])
  )

  return (
    <>
      <PageHeader
        title={t("余额明细")}
        description={t("全站用户的余额与佣金余额变动记录。")}
      />
      <ListFilters
        className="lg:grid-cols-[minmax(0,24rem)_11rem_11rem]"
        count={[filter.account, filter.kind].filter(Boolean).length}
        search={
          <SearchForm
            label={t("邮箱、关联单号或备注")}
            value={filter.keyword}
            onSearch={(keyword) => setFilter("keyword", keyword)}
          />
        }
      >
        <SelectField
          label={t("账户")}
          value={filter.account}
          onChange={({ target }) => setFilter("account", target.value)}
        >
          <option value="">{t("全部")}</option>
          {Object.entries(accounts).map(([value, label]) => (
            <option key={value} value={value}>
              {t(label)}
            </option>
          ))}
        </SelectField>
        <SelectField
          label={t("变动类型")}
          value={filter.kind}
          onChange={({ target }) => setFilter("kind", target.value)}
        >
          <option value="">{t("全部")}</option>
          {Object.entries(kinds).map(([value, label]) => (
            <option key={value} value={value}>
              {t(label)}
            </option>
          ))}
        </SelectField>
      </ListFilters>
      <QueryView query={logs}>
        {({ items, total, income, expense }) => (
          <>
            <p className="mb-4 flex flex-wrap gap-x-6 gap-y-1 text-sm text-muted-foreground">
              <span>
                {t("共 {{count}} 条", { count: I18n.number(total) })}
              </span>
              <span>
                {t("增加合计")}{" "}
                <span className="font-medium text-emerald-600 tabular-nums">
                  {Money.format(income)}
                </span>
              </span>
              <span>
                {t("减少合计")}{" "}
                <span className="font-medium text-destructive tabular-nums">
                  {Money.format(expense)}
                </span>
              </span>
              <span>
                {t("净变动")}{" "}
                <span className="font-medium tabular-nums">
                  {Money.format(income + expense)}
                </span>
              </span>
            </p>
            <DataList
              label={t("余额明细")}
              rows={items}
              rowKey={(log) => log.id}
              empty={t("暂无余额变动记录")}
              columns={[
                {
                  header: t("时间"),
                  cell: (log) => <DateTimeText iso={log.created_at} />,
                },
                {
                  header: t("用户", { context: "item" }),
                  cell: (log) => log.user_email || `#${log.user_id}`,
                },
                {
                  header: t("账户"),
                  cell: (log) => t(accounts[log.account]),
                },
                {
                  header: t("变动类型"),
                  cell: (log) => t(kinds[log.kind] ?? log.kind),
                },
                {
                  header: t("变动"),
                  cell: (log) => (
                    <span
                      className={
                        log.amount >= 0
                          ? "text-emerald-600 tabular-nums"
                          : "text-destructive tabular-nums"
                      }
                    >
                      {log.amount > 0 ? "+" : ""}
                      {Money.format(log.amount)}
                    </span>
                  ),
                },
                {
                  header: t("变动后余额"),
                  cell: (log) => (
                    <span className="tabular-nums">
                      {Money.format(log.balance_after)}
                    </span>
                  ),
                },
                {
                  header: t("关联单号"),
                  long: true,
                  cell: (log) => log.ref || "-",
                },
                {
                  header: t("说明"),
                  long: true,
                  cell: (log) =>
                    [log.note, log.operator_email && t("管理员 {{email}}", { email: log.operator_email })]
                      .filter(Boolean)
                      .join(" · ") || "-",
                },
              ]}
            />
            <Pagination page={page} total={total} onChange={setPage} />
          </>
        )}
      </QueryView>
    </>
  )
}
