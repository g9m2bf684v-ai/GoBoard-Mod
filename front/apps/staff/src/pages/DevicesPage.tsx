import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { ConfirmDialog } from "@goboard/shared/components/dialog"
import { SelectField } from "@goboard/shared/components/fields"
import { ListFilters } from "@goboard/shared/components/list-filters"
import { DateTimeText, PageHeader } from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { SearchForm } from "@goboard/shared/components/search-form"
import { Badge, type Tone } from "@goboard/shared/components/status-badge"
import { Toast } from "@goboard/shared/components/toast"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { ApiError } from "@goboard/shared/lib/api-client"
import { msg, t } from "@goboard/shared/lib/i18n"
import { Paging } from "@goboard/shared/lib/paging"
import { Limit } from "@goboard/shared/lib/units"
import { RefreshCw } from "lucide-react"
import { useState } from "react"

import {
  staffApi,
  type StaffDeviceState,
  type StaffManagedDevice,
} from "../api/staff"

const states: Record<StaffDeviceState, { label: string; tone: Tone }> = {
  active: { label: msg("有效"), tone: "good" },
  idle: { label: msg("空闲"), tone: "neutral" },
  revoked: { label: msg("已撤销"), tone: "warning" },
}

export function DevicesPage() {
  const [page, setPage] = useState<Paging>(() => Paging.first())
  const [q, setQ] = useState("")
  const [status, setStatus] = useState("")
  const [kick, setKick] = useState<StaffManagedDevice>()
  const devices = useQuery(
    (signal) => staffApi.managedDevices(page, { q, status }, signal),
    JSON.stringify([page.toString(), q, status])
  )

  return (
    <>
      <PageHeader title={t("设备管理")}>
        <Button variant="outline" onClick={devices.reload}>
          <RefreshCw />
          {t("刷新")}
        </Button>
      </PageHeader>
      <p className="mb-4 text-sm text-muted-foreground">
        {t("仅显示属于你的客户的设备。设备配额来自面板登记设备；IP 在线来自节点实时连接，两者可能不同。")}
      </p>
      <ListFilters
        count={status ? 1 : 0}
        search={
          <SearchForm
            label={t("搜索邮箱、设备名或 IP")}
            value={q}
            onSearch={(value) => {
              setQ(value)
              setPage(page.to(1))
            }}
          />
        }
      >
        <SelectField
          label={t("状态")}
          value={status}
          onChange={(event) => {
            setStatus(event.target.value)
            setPage(page.to(1))
          }}
        >
          <option value="">{t("全部")}</option>
          <option value="active">{t("有效")}</option>
          <option value="idle">{t("空闲")}</option>
          <option value="revoked">{t("已撤销")}</option>
        </SelectField>
      </ListFilters>
      <QueryView query={devices}>
        {(data) => (
          <>
            <DataList
              label={t("设备")}
              rows={data.items}
              rowKey={(row) => row.id}
              empty={t("暂无设备")}
              columns={[
                {
                  header: t("客户"),
                  cell: (row) => (
                    <div className="min-w-0">
                      <p className="font-medium wrap-anywhere">
                        <bdi>{row.user_email}</bdi>
                      </p>
                      <p className="text-xs text-muted-foreground">
                        {t("公开 ID")} {row.user_pubid}
                      </p>
                    </div>
                  ),
                  long: true,
                },
                {
                  header: t("设备"),
                  cell: (row) => (
                    <div className="min-w-0">
                      <p className="font-medium wrap-anywhere">
                        {row.name || row.device_id}
                      </p>
                      <p className="text-xs break-all text-muted-foreground">
                        {row.ua || row.platform}
                      </p>
                    </div>
                  ),
                  long: true,
                },
                { header: "IP", cell: (row) => row.ip || "—" },
                {
                  header: t("最近活动"),
                  cell: (row) =>
                    row.last_active_at ? (
                      <DateTimeText iso={row.last_active_at} />
                    ) : (
                      "—"
                    ),
                },
                {
                  header: t("状态"),
                  cell: (row) => (
                    <Badge tone={states[row.state].tone}>
                      {t(states[row.state].label)}
                    </Badge>
                  ),
                },
                {
                  header: t("IP 在线"),
                  cell: (row) => row.alive_ip,
                },
                {
                  header: t("设备配额"),
                  cell: (row) => (
                    <span className="whitespace-nowrap tabular-nums">
                      {Limit.devicesUsage(
                        row.device_count,
                        row.effective_device_limit
                      )}
                    </span>
                  ),
                },
              ]}
              actions={(row) =>
                row.state === "active" || row.state === "idle" ? (
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => setKick(row)}
                  >
                    {t("踢出")}
                  </Button>
                ) : null
              }
              mobileRow={(row) => (
                <div className="grid gap-1 px-3 py-2">
                  <div className="flex min-w-0 items-center gap-2">
                    <span className="min-w-0 flex-1 truncate text-sm font-medium">
                      <bdi>{row.user_email}</bdi>
                    </span>
                    <Badge tone={states[row.state].tone}>
                      {t(states[row.state].label)}
                    </Badge>
                  </div>
                  <p className="truncate text-sm">
                    {row.name || row.device_id}
                  </p>
                  <p className="truncate text-xs text-muted-foreground">
                    {row.ua || row.platform}
                  </p>
                  <div className="flex flex-wrap gap-x-3 gap-y-0.5 text-xs text-muted-foreground">
                    <span>{row.ip || "—"}</span>
                    <span>
                      {row.last_active_at ? (
                        <DateTimeText iso={row.last_active_at} />
                      ) : (
                        "—"
                      )}
                    </span>
                    <span>
                      {t("IP 在线")} {row.alive_ip}
                    </span>
                    <span>
                      {t("设备配额")}{" "}
                      {Limit.devicesUsage(
                        row.device_count,
                        row.effective_device_limit
                      )}
                    </span>
                  </div>
                </div>
              )}
            />
            <Pagination page={page} total={data.total} onChange={setPage} />
          </>
        )}
      </QueryView>
      {kick && (
        <ConfirmDialog
          title={t("踢出设备？")}
          description={t("设备将立即失去登录会话和订阅节点，名额立即释放。")}
          confirmLabel={t("踢出")}
          onClose={() => setKick(undefined)}
          onConfirm={async () => {
            try {
              await staffApi.kickManagedDevice(kick.id)
              Toast.success(t("已踢出设备"))
              setKick(undefined)
              devices.reload()
            } catch (error) {
              Toast.error(ApiError.messageOf(error))
            }
          }}
        />
      )}
    </>
  )
}
