import { Button } from "@goboard/shared/components/button"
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
import { Paging } from "@goboard/shared/lib/paging"
import { RefreshCw } from "lucide-react"
import { useState } from "react"
import { Link, useSearchParams } from "react-router"

import { staffApi, type StaffTicket } from "../api/staff"

function ticketStatus(ticket: StaffTicket) {
  if (ticket.status === "closed") return { label: t("已关闭"), tone: "neutral" as const }
  if (ticket.reply_status === "waiting") return { label: t("待处理"), tone: "warning" as const }
  return { label: t("已回复"), tone: "good" as const }
}

export function TicketsPage() {
  const [params, setParams] = useSearchParams()
  const [page, setPage] = useState<Paging>(() => Paging.first())
  const status = params.get("status") ?? ""
  const q = params.get("q") ?? ""
  const tickets = useQuery(
    (signal) => staffApi.tickets(page, { status, q }, signal),
    JSON.stringify([page.toString(), status, q])
  )

  function updateParam(name: string, value: string) {
    const next = new URLSearchParams(params)
    if (value) next.set(name, value)
    else next.delete(name)
    setParams(next, { replace: true })
    setPage(page.to(1))
  }

  return (
    <>
      <PageHeader title={t("工单管理")}>
        <Button variant="outline" onClick={tickets.reload}>
          <RefreshCw />
          {t("刷新")}
        </Button>
      </PageHeader>
      <p className="mb-4 text-sm text-muted-foreground">
        {t("仅显示属于我的客户的工单。")}
      </p>
      <ListFilters
        count={status ? 1 : 0}
        search={
          <SearchForm
            label={t("搜索主题或邮箱")}
            value={q}
            onSearch={(value) => updateParam("q", value)}
          />
        }
      >
        <SelectField label={t("状态")} value={status} onChange={(event) => updateParam("status", event.target.value)}>
          <option value="">{t("全部")}</option>
          <option value="waiting">{t("待处理")}</option>
          <option value="replied">{t("已回复")}</option>
          <option value="closed">{t("已关闭")}</option>
        </SelectField>
      </ListFilters>
      <QueryView query={tickets}>
        {(data) => (
          <>
            <DataList
              label={t("工单")}
              rows={data.items}
              rowKey={(row) => row.id}
              empty={t("暂无工单")}
              columns={[
                {
                  header: t("主题"),
                  cell: (row) => (
                    <Link to={`/tickets/${row.id}`} className="font-medium hover:underline">
                      {row.subject}
                    </Link>
                  ),
                  long: true,
                },
                { header: t("客户"), cell: (row) => <bdi>{row.email}</bdi> },
                {
                  header: t("状态"),
                  cell: (row) => {
                    const badge = ticketStatus(row)
                    return <Badge tone={badge.tone}>{badge.label}</Badge>
                  },
                },
                {
                  header: t("最后消息"),
                  cell: (row) => <DateTimeText iso={row.last_message_at} />,
                },
              ]}
              mobileRow={(row) => {
                const badge = ticketStatus(row)
                return (
                  <Link to={`/tickets/${row.id}`} className="grid min-w-0 gap-1 px-3 py-2">
                    <span className="flex min-w-0 items-center gap-2">
                      <span className="min-w-0 flex-1 truncate text-sm font-medium">{row.subject}</span>
                      <Badge tone={badge.tone}>{badge.label}</Badge>
                    </span>
                    <span className="flex min-w-0 flex-wrap gap-x-3 text-xs text-muted-foreground">
                      <span className="truncate">{row.email}</span>
                      <DateTimeText iso={row.last_message_at} />
                    </span>
                  </Link>
                )
              }}
            />
            <Pagination page={page} total={data.total} onChange={setPage} />
          </>
        )}
      </QueryView>
    </>
  )
}
