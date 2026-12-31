import { ActionMenu } from "@goboard/shared/components/action-menu"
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
import { t } from "@goboard/shared/lib/i18n"
import { Limit } from "@goboard/shared/lib/units"
import { useState } from "react"

import { devicesApi, type AdminDevice } from "../api/devices"
import { useListParams } from "../use-list-params"

function stateMeta(state: AdminDevice["state"]): { label: string; tone: Tone } {
  switch (state) {
    case "active":
      return { label: t("有效"), tone: "good" }
    case "idle":
      return { label: t("空闲"), tone: "neutral" }
    default:
      return { label: t("已撤销"), tone: "warning" }
  }
}

export function DevicesPage() {
  const { params, page, setPage, setFilter } = useListParams()
  const q = params.get("q") ?? ""
  const user = params.get("user") ?? ""
  const device = params.get("device") ?? ""
  const ip = params.get("ip") ?? ""
  const status = params.get("status") ?? ""
  const query = useQuery(
    (signal) =>
      devicesApi.list(page, { q, user, device, ip, status }, signal),
    JSON.stringify([page, q, user, device, ip, status])
  )
  const [kicking, setKicking] = useState<AdminDevice>()
  const [kickingUser, setKickingUser] = useState<AdminDevice>()

  return (
    <>
      <PageHeader
        title={t("设备管理")}
        description={t("查看全站设备并踢出异常设备；具体配额仍按用户套餐执行。")}
      />
      <ListFilters
        className="lg:grid-cols-5"
        count={[user, status, device, ip].filter(Boolean).length}
        search={
          <SearchForm
            label={t("邮箱、设备名、设备 ID 或 IP")}
            value={q}
            onSearch={(value) => setFilter("q", value)}
          />
        }
      >
        <SelectField
          label={t("状态")}
          value={status}
          onChange={(event) => setFilter("status", event.target.value)}
        >
          <option value="">{t("全部")}</option>
          <option value="active">{t("有效")}</option>
          <option value="idle">{t("空闲")}</option>
          <option value="revoked">{t("已撤销")}</option>
        </SelectField>
        <SearchForm
          landmark={false}
          label={t("用户邮箱")}
          value={user}
          onSearch={(value) => setFilter("user", value)}
        />
        <SearchForm
          landmark={false}
          label={t("设备")}
          value={device}
          onSearch={(value) => setFilter("device", value)}
        />
        <SearchForm
          landmark={false}
          label={t("IP")}
          value={ip}
          onSearch={(value) => setFilter("ip", value)}
        />
      </ListFilters>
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
                  cell: (row) => <bdi>{row.user_email}</bdi>,
                },
                {
                  header: t("平台"),
                  cell: (row) => row.platform || t("未知"),
                },
                {
                  header: t("状态"),
                  cell: (row) => {
                    const meta = stateMeta(row.state)
                    return <Badge tone={meta.tone}>{meta.label}</Badge>
                  },
                },
                {
                  header: t("IP"),
                  long: true,
                  cell: (row) => row.ip || "—",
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
              actions={(row) => (
                <ActionMenu
                  label={t("更多操作 {{name}}", {
                    name: row.name || row.device_id,
                  })}
                  actions={[
                    ...(row.state !== "revoked"
                      ? [
                          {
                            label: t("踢出"),
                            destructive: true,
                            onSelect: () => setKicking(row),
                          },
                        ]
                      : []),
                    {
                      label: t("踢出全部"),
                      destructive: true,
                      onSelect: () => setKickingUser(row),
                    },
                  ]}
                />
              )}
              mobileRow={(row, parts) => {
                const meta = stateMeta(row.state)
                return (
                  <div className="grid min-w-0 gap-1 px-3 py-2">
                    <div className="flex min-w-0 items-start gap-2">
                      <div className="min-w-0 flex-1">
                        <p className="truncate text-sm font-medium">
                          <bdi>{row.user_email}</bdi>
                        </p>
                        <p className="truncate text-xs text-muted-foreground">
                          {row.name || row.device_id}
                        </p>
                      </div>
                      <div className="flex shrink-0 items-center gap-1">
                        <Badge tone={meta.tone}>{meta.label}</Badge>
                        {parts.actions}
                      </div>
                    </div>
                    <div className="flex min-w-0 flex-wrap gap-x-3 gap-y-0.5 text-xs text-muted-foreground">
                      <span>{row.platform || t("未知")}</span>
                      <span className="break-all">{row.ip || "—"}</span>
                      <span className="whitespace-nowrap tabular-nums">
                        {t("设备配额")}{" "}
                        {Limit.devicesUsage(
                          row.device_count,
                          row.effective_device_limit
                        )}
                      </span>
                      <span>
                        {row.last_active_at ? (
                          <DateTimeText iso={row.last_active_at} />
                        ) : (
                          "—"
                        )}
                      </span>
                    </div>
                  </div>
                )
              }}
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
              await devicesApi.kick(kicking.id)
            } catch (error) {
              Toast.error(ApiError.messageOf(error))
              throw error
            }
            setKicking(undefined)
            query.reload()
          }}
        />
      )}
      {kickingUser && (
        <ConfirmDialog
          title={`${t("踢出全部")} · ${kickingUser.user_email}`}
          description={t("该用户全部设备会立即下线，设备名额全部释放。")}
          confirmLabel={t("踢出全部")}
          onClose={() => setKickingUser(undefined)}
          onConfirm={async () => {
            try {
              await devicesApi.kickUser(kickingUser.user_id)
            } catch (error) {
              Toast.error(ApiError.messageOf(error))
              throw error
            }
            Toast.success(t("已踢出该用户全部设备"))
            setKickingUser(undefined)
            query.reload()
          }}
        />
      )}
    </>
  )
}
