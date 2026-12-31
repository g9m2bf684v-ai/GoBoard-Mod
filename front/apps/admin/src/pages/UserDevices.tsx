import { ActionMenu } from "@goboard/shared/components/action-menu"
import { DataList } from "@goboard/shared/components/data-list"
import { ConfirmDialog } from "@goboard/shared/components/dialog"
import { DateTimeText } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { Badge } from "@goboard/shared/components/status-badge"
import { Toast } from "@goboard/shared/components/toast"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { ApiError } from "@goboard/shared/lib/api-client"
import { t } from "@goboard/shared/lib/i18n"
import { Limit } from "@goboard/shared/lib/units"
import { useState } from "react"

import { usersApi, type Device } from "../api/users"

function statusLabel(status: number): string {
  switch (status) {
    case 1:
      return t("在线")
    case 2:
      return t("已退出")
    case 3:
      return t("已踢出")
    case 4:
      return t("等待中")
    default:
      return t("未知")
  }
}

export function UserDevices({ id }: { id: number }) {
  const query = useQuery((signal) => usersApi.devices(id, signal), String(id))
  const [removing, setRemoving] = useState<Device>()

  return (
    <>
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
                      <p className="text-xs break-all text-muted-foreground">{row.device_id}</p>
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
                {
                  header: t("来源"),
                  cell: (row) => row.source || "-",
                },
              ]}
              actions={(row) =>
                row.status === 1 || row.status === 2 ? (
                  <ActionMenu
                    label={t("更多操作 {{name}}", {
                      name: row.name || row.device_id,
                    })}
                    actions={[
                      {
                        label: t("踢出设备"),
                        destructive: true,
                        onSelect: () => setRemoving(row),
                      },
                    ]}
                  />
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
              await usersApi.kickDevice(id, removing.id)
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
