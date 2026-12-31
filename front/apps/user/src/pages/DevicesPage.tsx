import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { ConfirmDialog } from "@goboard/shared/components/dialog"
import { DateTimeText, PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { Badge } from "@goboard/shared/components/status-badge"
import { Toast } from "@goboard/shared/components/toast"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { ApiError } from "@goboard/shared/lib/api-client"
import { t } from "@goboard/shared/lib/i18n"
import { Limit } from "@goboard/shared/lib/units"
import { useState } from "react"

import { devicesApi, type Device } from "../api/devices"

function statusLabel(status: number) {
  if (status === 1) return t("在线")
  if (status === 2) return t("已退出")
  if (status === 3) return t("已踢出")
  if (status === 4) return t("等待中")
  return t("未知")
}

export function DevicesPage() {
  const query = useQuery((signal) => devicesApi.list(signal), "")
  const [removing, setRemoving] = useState<Device>()
  return (
    <>
      <PageHeader title={t("我的设备")} />
      <p className="mb-4 text-sm text-muted-foreground">
        {t("设备名额超出时，订阅只下发 8 条提示节点。请在此踢出旧设备后重新加载订阅。")}
      </p>
      <QueryView query={query}>
        {(list) => (
          <>
            <p className="mb-3 text-sm text-muted-foreground tabular-nums">
              {t("设备")} {Limit.devicesUsage(list.active_devices, list.device_limit)}
            </p>
            <DataList
              label={t("设备")}
              rows={list.items}
              rowKey={(row) => row.id}
              empty={t("暂无设备")}
              columns={[
                {
                  header: t("设备"),
                  cell: (row) => (
                    <div className="min-w-0">
                      <p className="flex flex-wrap items-center gap-2 font-medium">
                        <span className="wrap-anywhere">{row.name || row.device_id}</span>
                        {row.current && <Badge tone="good">{t("本机")}</Badge>}
                      </p>
                      <p className="text-xs break-all text-muted-foreground">{row.device_id}</p>
                    </div>
                  ),
                  long: true,
                },
                { header: t("平台"), cell: (row) => row.platform || t("未知") },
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
                  cell: (row) => <span className="break-all">{row.ip}</span>,
                  long: true,
                },
                {
                  header: t("最近活动"),
                  cell: (row) =>
                    row.last_active_at ? (
                      <DateTimeText iso={row.last_active_at} />
                    ) : (
                      "-"
                    ),
                },
                {
                  header: t("设备配额"),
                  cell: () => (
                    <span className="whitespace-nowrap tabular-nums">
                      {Limit.devicesUsage(list.active_devices, list.device_limit)}
                    </span>
                  ),
                },
              ]}
              actions={(row) =>
                row.status === 1 || row.status === 2 ? (
                  <Button variant="outline" size="sm" onClick={() => setRemoving(row)}>
                    {t("踢出设备")}
                  </Button>
                ) : null
              }
            />
          </>
        )}
      </QueryView>
      {removing && (
        <ConfirmDialog
          title={t("踢出设备？")}
          description={t("设备将立即失去登录会话和订阅节点，名额立即释放。")}
          confirmLabel={t("踢出")}
          onClose={() => setRemoving(undefined)}
          onConfirm={async () => {
            try {
              await devicesApi.remove(removing.id)
              Toast.success(t("已踢出设备"))
              setRemoving(undefined)
              query.reload()
            } catch (error) {
              Toast.error(ApiError.messageOf(error))
            }
          }}
        />
      )}
    </>
  )
}
