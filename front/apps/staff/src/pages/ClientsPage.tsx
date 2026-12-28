import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { PageHeader } from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { SearchForm } from "@goboard/shared/components/search-form"
import { Badge } from "@goboard/shared/components/status-badge"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { Paging } from "@goboard/shared/lib/paging"
import { useState } from "react"
import { Link } from "react-router"

import { staffApi } from "../api/staff"

export function ClientsPage() {
  const [page, setPage] = useState<Paging>(() => Paging.first())
  const [q, setQ] = useState("")
  const query = useQuery(
    (signal) => staffApi.clients(page, q, signal),
    `${page.toString()}|${q}`
  )

  return (
    <>
      <PageHeader title={t("我的客户")} />
      <p className="mb-4 text-sm text-muted-foreground">
        {t("仅显示通过你的邀请链接注册的客户。")}
      </p>
      <SearchForm
        className="mb-4 max-w-md"
        label={t("搜索邮箱或公开 ID")}
        value={q}
        onSearch={(value) => {
          setQ(value)
          setPage(page.to(1))
        }}
      />
      <QueryView query={query}>
        {(data) => (
          <>
            <DataList
              label={t("客户")}
              rows={data.items}
              rowKey={(row) => row.id}
              empty={t("暂无客户")}
              columns={[
                {
                  header: t("客户"),
                  cell: (row) => (
                    <div className="min-w-0">
                      <p className="font-medium wrap-anywhere">{row.email}</p>
                      <p className="text-xs text-muted-foreground">
                        {t("公开 ID")} {row.id}
                      </p>
                    </div>
                  ),
                  long: true,
                },
                {
                  header: t("套餐"),
                  cell: (row) => row.display_name || t("没有套餐"),
                },
                {
                  header: t("设备"),
                  cell: (row) => row.active_devices,
                },
                {
                  header: t("状态"),
                  cell: (row) =>
                    row.banned ? (
                      <Badge tone="danger">{t("已封禁")}</Badge>
                    ) : (
                      <Badge tone="good">{t("正常")}</Badge>
                    ),
                },
              ]}
              actions={(row) => (
                <Button variant="outline" size="sm" render={<Link to={`/clients/${row.id}`} />}>
                  {t("设备管理")}
                </Button>
              )}
            />
            <Pagination
              page={page}
              total={data.total}
              onChange={(update) => setPage((current) => update(current))}
            />
          </>
        )}
      </QueryView>
    </>
  )
}
