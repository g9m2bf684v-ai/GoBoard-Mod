import { ActionMenu } from "@goboard/shared/components/action-menu"
import { DataList } from "@goboard/shared/components/data-list"
import { ConfirmDialog } from "@goboard/shared/components/dialog"
import { DateTimeText, PageHeader } from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { SearchForm } from "@goboard/shared/components/search-form"
import { Badge } from "@goboard/shared/components/status-badge"
import { Toast } from "@goboard/shared/components/toast"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { ApiError } from "@goboard/shared/lib/api-client"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import { devicesApi, type AdminDevice } from "../api/devices"
import { useListParams } from "../use-list-params"

function statusLabel(status: number): string {
  switch (status) {
    case 1:
      return t("在线")
    case 2:
      return t("已退出")
    case 3:
      return t("已踢出")
    case 4:
      return t("等待")
    default:
      return t("未知")
  }
}

export function DevicesPage() {
  const { params, page, setPage, setFilter } = useListParams()
  const q = params.get("q") ?? ""
  const query = useQuery(
    (signal) => devicesApi.list(page, q, signal),
    JSON.stringify([page, q])
  )
  const [kicking, setKicking] = useState<AdminDevice>()

  return (
    <>
      <PageHeader
        title={t("设备管理")}
        description={t("查看全站设备并踢出异常设备；具体配额仍按用户套餐执行。")}
      />
      <div className="mb-4 max-w-lg">
        <SearchForm
          label={t("邮箱、设备名、设备 ID 或 IP")}
          value={q}
          onSearch={(value) => setFilter("q", value)}
        />
      </div>
      <QueryView query={query}>
        {({ items, total }) => (
          <>
            <DataList
              label={t("设备管理")}
              rows={items}
              rowKey={(row) => row.id}
              empty={t("暂无设备")}
              columns={[
                {
                  header: t("设备"),
                  long: true,
                  cell: (row) => (
                    <span className="grid gap-0.5">
                      <bdi className="font-medium">
                        {row.name || row.device_id}
                      </bdi>
                      <span className="text-xs break-all text-muted-foreground">
                        {row.device_id}
                      </span>
                    </span>
                  ),
                },
                {
                  header: t("用户", { context: "item" }),
                  cell: (row) => row.user_email,
                },
                {
                  header: t("平台"),
                  cell: (row) => row.platform || t("未知"),
                },
                {
                  header: t("状态"),
                  cell: (row) => (
                    <Badge tone={row.status === 1 ? "good" : "neutral"}>
                      {statusLabel(row.status)}
                    </Badge>
                  ),
                },
                {
                  header: t("IP"),
                  long: true,
                  cell: (row) => row.ip || "—",
                },
                {
                  header: t("最近活动"),
                  cell: (row) =>
                    row.last_active_at ? (
                      <DateTimeText iso={row.last_active_at} />
                    ) : (
                      "—"
                    ),
                },
              ]}
              actions={(row) =>
                row.status === 1 ? (
                  <ActionMenu
                    label={t("更多操作 {{name}}", {
                      name: row.name || row.device_id,
                    })}
                    actions={[
                      {
                        label: t("踢出"),
                        destructive: true,
                        onSelect: () => setKicking(row),
                      },
                    ]}
                  />
                ) : null
              }
            />
            <Pagination page={page} total={total} onChange={setPage} />
          </>
        )}
      </QueryView>
      {kicking && (
        <ConfirmDialog
          title={t("踢出设备“{{name}}”？", {
            name: kicking.name || kicking.device_id,
          })}
          description={t("设备会立即下线，用户可以重新登录。")}
          confirmLabel={t("踢出")}
          onClose={() => setKicking(undefined)}
          onConfirm={async () => {
            try {
              await devicesApi.kick(kicking.user_id, kicking.id)
            } catch (error) {
              Toast.error(ApiError.messageOf(error))
              throw error
            }
            setKicking(undefined)
            query.reload()
          }}
        />
      )}
    </>
  )
}
