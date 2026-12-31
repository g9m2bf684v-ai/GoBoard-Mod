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
import { ArrowLeft } from "lucide-react"
import { useState } from "react"
import { Link, useParams } from "react-router"

import { staffApi, type Device } from "../api/staff"

function statusLabel(status: number) {
  if (status === 1) return t("在线")
  if (status === 2) return t("已退出")
  if (status === 3) return t("已踢出")
  if (status === 4) return t("等待中")
  return t("未知")
}

export function ClientDevicesPage() {
  const pubid = Number(useParams().pubid)
  const query = useQuery(
    (signal) => staffApi.devices(pubid, signal),
    String(pubid)
  )
  const [removing, setRemoving] = useState<Device>()

  return (
    <>
      <Link
        to="/clients"
        className="mb-3 inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground"
      >
        <ArrowLeft className="size-4" />
        {t("返回客户列表")}
      </Link>
      <PageHeader title={t("设备管理")} />
      <p className="mb-3 text-sm text-muted-foreground">
        {t("客户公开 ID：{{id}}", { id: pubid })}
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
                      <p className="font-medium wrap-anywhere">{row.name || row.device_id}</p>
                      <p className="text-xs break-all text-muted-foreground">{row.ip}</p>
                    </div>
                  ),
                  long: true,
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
                {
                  header: "UA",
                  cell: (row) => (
                    <span className="block max-w-80 break-all text-xs">{row.ua}</span>
                  ),
                  long: true,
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
              await staffApi.kickDevice(pubid, removing.id)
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
