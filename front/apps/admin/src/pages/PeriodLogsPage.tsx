import { DataList } from "@goboard/shared/components/data-list"
import { SelectField } from "@goboard/shared/components/fields"
import { ListFilters } from "@goboard/shared/components/list-filters"
import { DateTimeText, PageHeader } from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { SearchForm } from "@goboard/shared/components/search-form"
import { Badge } from "@goboard/shared/components/status-badge"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { Traffic } from "@goboard/shared/lib/units"

import { periodLogsApi } from "../api/period-logs"
import { useListParams } from "../use-list-params"

const types = {
  "1": { label: t("续期"), tone: "good" as const },
  "2": { label: t("覆盖套餐"), tone: "warning" as const },
}

function timeText(seconds: number) {
  return seconds > 0 ? new Date(seconds * 1000).toISOString() : ""
}

export function PeriodLogsPage() {
  const { params, page, setPage, setFilter } = useListParams()
  const filter = {
    type: params.get("type") ?? "",
    keyword: params.get("keyword") ?? "",
  }
  const logs = useQuery(
    (signal) => periodLogsApi.list(page, filter, signal),
    JSON.stringify([page, filter])
  )

  return (
    <>
      <PageHeader
        title={t("续期 / 覆盖记录")}
        description={t("记录已完成的续期与更换套餐，以及变更前后的套餐、到期时间与流量。")}
      />
      <ListFilters
        className="lg:grid-cols-[minmax(0,24rem)_12rem]"
        count={[filter.type].filter(Boolean).length}
        search={
          <SearchForm
            label={t("用户邮箱或订单号")}
            value={filter.keyword}
            onSearch={(keyword) => setFilter("keyword", keyword)}
          />
        }
      >
        <SelectField
          label={t("类型")}
          value={filter.type}
          onChange={({ target }) => setFilter("type", target.value)}
        >
          <option value="">{t("全部")}</option>
          {Object.entries(types).map(([value, item]) => (
            <option key={value} value={value}>
              {item.label}
            </option>
          ))}
        </SelectField>
      </ListFilters>
      <QueryView query={logs}>
        {({ items, total }) => (
          <>
            <DataList
              label={t("续期 / 覆盖记录")}
              rows={items}
              rowKey={(log) => log.id}
              empty={t("暂无续期或覆盖记录")}
              columns={[
                {
                  header: t("时间"),
                  cell: (log) => <DateTimeText iso={log.created_at} />,
                },
                {
                  header: t("用户", { context: "item" }),
                  cell: (log) => log.user_email,
                },
                {
                  header: t("类型"),
                  cell: (log) => (
                    <Badge tone={types[String(log.type) as "1" | "2"].tone}>
                      {types[String(log.type) as "1" | "2"].label}
                    </Badge>
                  ),
                },
                {
                  header: t("套餐变化"),
                  long: true,
                  cell: (log) =>
                    log.plan_name === log.new_plan_name
                      ? log.new_plan_name || "-"
                      : `${log.plan_name || "-"} → ${log.new_plan_name || "-"}`,
                },
                {
                  header: t("原到期"),
                  cell: (log) => {
                    const iso = timeText(log.old_expired_at)
                    return iso ? <DateTimeText iso={iso} /> : t("长期有效")
                  },
                },
                {
                  header: t("新到期"),
                  cell: (log) => {
                    const iso = timeText(log.new_expired_at)
                    return iso ? <DateTimeText iso={iso} /> : t("长期有效")
                  },
                },
                {
                  header: t("已用 / 原套餐流量"),
                  long: true,
                  cell: (log) =>
                    `${Traffic.format(log.u + log.d)} / ${Traffic.format(log.transfer_enable)}`,
                },
                {
                  header: t("订单号"),
                  long: true,
                  cell: (log) => log.order_no || "-",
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
