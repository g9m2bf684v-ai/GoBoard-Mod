import { Button } from "@goboard/shared/components/button"
import { CopyButton } from "@goboard/shared/components/copy-button"
import { DataList } from "@goboard/shared/components/data-list"
import { EmptyState } from "@goboard/shared/components/empty-state"
import { SelectField } from "@goboard/shared/components/fields"
import { ListFilters } from "@goboard/shared/components/list-filters"
import { DateTimeText, PageHeader } from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { SearchForm } from "@goboard/shared/components/search-form"
import { StatusBadge } from "@goboard/shared/components/status-badge"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { Paging } from "@goboard/shared/lib/paging"
import { Limit, Traffic } from "@goboard/shared/lib/units"
import { ListPlus, RefreshCw, UserPlus } from "lucide-react"
import { useState } from "react"
import { Link } from "react-router"

import {
  staffApi,
  type StaffClientStatus,
  type StaffCreatedUser,
} from "../api/staff"
import { inviteLink } from "../invite-link"
import { ClientModeNote } from "../site-config"
import { BatchCreateUsersDialog } from "./BatchCreateUsersDialog"
import { ClientDetailModal } from "./ClientDetailModal"
import { CreateUserDialog } from "./CreateUserDialog"
import { CreatedUsersDialog } from "./CreatedUsersDialog"

const clientStatus: Record<StaffClientStatus, "active" | "expired" | "exhausted" | "banned"> = {
  active: "active",
  expired: "expired",
  traffic: "exhausted",
  banned: "banned",
}

export function ClientsPage() {
  const [page, setPage] = useState<Paging>(() => Paging.first())
  const [q, setQ] = useState("")
  const [status, setStatus] = useState("")
  const [planID, setPlanID] = useState("")
  const [selected, setSelected] = useState<number>()
  const [creating, setCreating] = useState<"single" | "batch">()
  const [created, setCreated] = useState<StaffCreatedUser[]>()
  const filter = { q, status, plan_id: planID ? Number(planID) : null }
  const clients = useQuery(
    (signal) => staffApi.clients(page, filter, signal),
    JSON.stringify([page.toString(), filter])
  )
  const plans = useQuery((signal) => staffApi.plans(signal), "")
  const invites = useQuery((signal) => staffApi.invites(signal), "")
  const link = inviteLink(invites.data?.site_url, invites.data?.codes?.find((code) => !code.used)?.code)

  return (
    <>
      <PageHeader title={t("我的客户")}>
        <div className="flex flex-wrap gap-2">
          <Button variant="outline" onClick={() => setCreating("single")}>
            <UserPlus />
            {t("新建用户")}
          </Button>
          <Button variant="outline" onClick={() => setCreating("batch")}>
            <ListPlus />
            {t("批量生成用户")}
          </Button>
          <Button variant="outline" onClick={clients.reload}>
            <RefreshCw />
            {t("刷新")}
          </Button>
        </div>
      </PageHeader>
      <div className="mb-4 grid gap-1">
        <p className="text-sm text-muted-foreground">
          {t("仅显示归属于你的客户：通过邀请链接注册或由你创建。")}
        </p>
        <ClientModeNote />
      </div>
      <ListFilters
        count={(status ? 1 : 0) + (planID ? 1 : 0)}
        search={
          <SearchForm
            label={t("搜索邮箱或公开 ID")}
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
          <option value="expired">{t("已过期")}</option>
          <option value="traffic">{t("流量耗尽")}</option>
          <option value="banned">{t("已封禁")}</option>
        </SelectField>
        <SelectField
          label={t("套餐", { context: "item" })}
          value={planID}
          onChange={(event) => {
            setPlanID(event.target.value)
            setPage(page.to(1))
          }}
        >
          <option value="">{t("全部")}</option>
          {(plans.data ?? []).map((plan) => (
            <option key={plan.id} value={plan.id}>
              {plan.name}
            </option>
          ))}
        </SelectField>
      </ListFilters>
      <QueryView query={clients}>
        {(data) => (
          <>
            {data.items.length === 0 ? (
              <EmptyState
                action={
                  link ? (
                    <CopyButton text={link} label={t("复制邀请链接")} />
                  ) : (
                    <Button render={<Link to="/" />}>{t("生成邀请链接")}</Button>
                  )
                }
              >
                {t("暂无客户，分享专属邀请链接即可开始。")}
              </EmptyState>
            ) : (
              <DataList
                label={t("客户")}
                rows={data.items}
                rowKey={(row) => row.id}
                empty={t("暂无客户")}
                columns={[
                  {
                    header: t("客户"),
                    cell: (row) => (
                      <button
                        type="button"
                        className="min-w-0 text-start"
                        onClick={() => setSelected(row.id)}
                      >
                        <span className="block font-medium wrap-anywhere hover:underline">
                          {row.email}
                        </span>
                        <span className="block text-xs text-muted-foreground">
                          {t("公开 ID")} {row.id}
                        </span>
                      </button>
                    ),
                    long: true,
                  },
                  {
                    header: t("套餐", { context: "item" }),
                    cell: (row) => row.display_name || t("没有套餐"),
                  },
                  {
                    header: t("到期时间"),
                    cell: (row) =>
                      row.expired_at ? <DateTimeText iso={row.expired_at} /> : "—",
                  },
                  {
                    header: t("流量"),
                    cell: (row) =>
                      row.traffic_limit > 0
                        ? `${Traffic.format(row.upload + row.download)} / ${Traffic.format(row.traffic_limit)}`
                        : `${Traffic.format(row.upload + row.download)} / ∞`,
                  },
                  {
                    header: t("IP 在线"),
                    cell: (row) => I18n.number(row.alive_ip),
                  },
                  {
                    header: t("设备"),
                    cell: (row) => (
                      <Link
                        to={`/clients/${row.id}`}
                        className="inline-flex min-h-9 items-center whitespace-nowrap underline-offset-4 hover:underline"
                      >
                        {Limit.devicesUsage(
                          row.device_count,
                          row.effective_device_limit
                        )}
                      </Link>
                    ),
                  },
                  {
                    header: t("状态"),
                    cell: (row) => <StatusBadge status={clientStatus[row.status]} />,
                  },
                ]}
                actions={(row) => (
                  <Button variant="outline" size="sm" onClick={() => setSelected(row.id)}>
                    {t("详情")}
                  </Button>
                )}
                mobileRow={(row) => (
                  <div className="grid min-w-0 gap-1 px-3 py-2">
                    <button
                      type="button"
                      className="grid min-w-0 gap-1 text-start"
                      onClick={() => setSelected(row.id)}
                    >
                      <span className="flex min-w-0 items-center gap-2">
                        <span className="min-w-0 flex-1 truncate text-sm font-medium">
                          {row.email}
                        </span>
                        <StatusBadge status={clientStatus[row.status]} />
                      </span>
                      <span className="flex min-w-0 flex-wrap gap-x-3 gap-y-0.5 text-xs text-muted-foreground">
                        <span>{row.display_name || t("没有套餐")}</span>
                        <span>{row.expired_at ? <DateTimeText iso={row.expired_at} /> : "—"}</span>
                        <span>
                          {Traffic.format(row.upload + row.download)} /{" "}
                          {row.traffic_limit > 0 ? Traffic.format(row.traffic_limit) : "∞"}
                        </span>
                      </span>
                    </button>
                    <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-0.5 text-xs text-muted-foreground">
                      <span>{t("IP 在线")} {I18n.number(row.alive_ip)}</span>
                      <Link
                        to={`/clients/${row.id}`}
                        className="inline-flex min-h-9 items-center text-primary underline-offset-4 hover:underline"
                      >
                        {t("设备")}{" "}
                        {Limit.devicesUsage(
                          row.device_count,
                          row.effective_device_limit
                        )}
                      </Link>
                    </div>
                  </div>
                )}
              />
            )}
            <Pagination page={page} total={data.total} onChange={setPage} />
          </>
        )}
      </QueryView>
      {selected && (
        <ClientDetailModal
          pubid={selected}
          onClose={() => setSelected(undefined)}
          onChanged={clients.reload}
        />
      )}
      {creating === "single" && (
        <CreateUserDialog
          plans={plans.data ?? []}
          onClose={() => setCreating(undefined)}
          onCreated={(user) => {
            setCreating(undefined)
            setCreated([user])
            clients.reload()
          }}
        />
      )}
      {creating === "batch" && (
        <BatchCreateUsersDialog
          plans={plans.data ?? []}
          onClose={() => setCreating(undefined)}
          onCreated={(users) => {
            setCreating(undefined)
            setCreated(users)
            clients.reload()
          }}
        />
      )}
      {created && (
        <CreatedUsersDialog
          users={created}
          onClose={() => setCreated(undefined)}
        />
      )}
    </>
  )
}
