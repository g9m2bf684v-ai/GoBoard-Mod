import { ActionMenu, type MenuAction } from "@goboard/shared/components/action-menu"
import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { Modal, ModalBody } from "@goboard/shared/components/dialog"
import { DateTimeText, PageHeader } from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { Badge, StatusBadge } from "@goboard/shared/components/status-badge"
import { TrafficMeter } from "@goboard/shared/components/traffic-meter"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { DateTime } from "@goboard/shared/lib/date-time"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { Selections, type Selection } from "@goboard/shared/lib/list-state"
import { Money } from "@goboard/shared/lib/money"
import { ReturnPath } from "@goboard/shared/lib/return-path"
import { Limit } from "@goboard/shared/lib/units"
import { Plus, RefreshCw } from "lucide-react"
import { useState } from "react"
import { Link, useLocation, useNavigate } from "react-router"

import { groupsApi } from "../api/groups"
import { plansApi } from "../api/plans"
import {
  usersApi,
  UserScopes,
  type User,
  type UserCondition,
  type UserFilter,
} from "../api/users"
import { SubscribeUrl } from "../subscribe-url"
import { useListParams } from "../use-list-params"
import { UserConditions } from "../user-conditions"
import { LastOnline } from "./LastOnline"
import {
  batchLabels,
  UserBatchDialogs,
  UserBatches,
  useUserBatches,
  type BatchDialog,
} from "./UserBatches"
import { UserDevices } from "./UserDevices"
import { UserDialogs, type UserDialog } from "./UserDialogs"
import { UserFilters } from "./UserFilters"

const batchActions = [
  "extend",
  "set_plan",
  "reset_traffic",
  "reset_subscription",
  "ban",
  "unban",
] as const

// 距离到期或到期后的整天数
function expiryDistance(iso: string): string {
  const days = DateTime.daysUntil(iso)
  if (days >= 1) return t("剩余 {{count}} 天", { count: Math.floor(days) })
  if (days > 0) return t("剩余不足 1 天")
  if (days > -1) return t("已过期不足 1 天")
  return t("已过期 {{count}} 天", { count: Math.floor(-days) })
}

export function UsersPage() {
  const { params, page, sort, setPage, setFilters, setSort } = useListParams()
  const order = params.get("sort") ?? ""
  const navigate = useNavigate()
  const location = useLocation()
  // 离开页面后不保留
  const [secrets, setSecrets] = useState<UserCondition[]>([])
  const filter: UserFilter = {
    q: params.get("q") ?? "",
    plan_id: Number(params.get("plan_id")) || null,
    status: params.get("status") ?? "",
    match: params.get("match") === "any" ? "any" : "all",
    conditions: [
      ...UserConditions.split(UserConditions.parse(params.get("conditions")))
        .open,
      ...secrets,
    ],
  }
  const filterKey = JSON.stringify(filter)
  const users = useQuery(
    (signal) => usersApi.list(page, filter, order, signal),
    JSON.stringify([page, order, filterKey])
  )
  const plans = useQuery((signal) => plansApi.list(signal))
  const groups = useQuery((signal) => groupsApi.list(signal))
  const batches = useUserBatches()
  const [dialog, setDialog] = useState<UserDialog>()
  const [devices, setDevices] = useState<User>()
  const [batch, setBatch] = useState<BatchDialog>()
  const close = () => setDialog(undefined)

  // 选择只对选择时的筛选条件有效，条件变化后视为没有选择
  const [picked, setPicked] = useState({
    filterKey,
    selection: Selections.none,
  })
  const selection =
    picked.filterKey === filterKey ? picked.selection : Selections.none
  const select = (selection: Selection) => setPicked({ filterKey, selection })
  const selectedCount = users.data
    ? Selections.count(selection, users.data.total)
    : 0

  function menuActions(user: User): MenuAction[] {
    return [
      {
        label: t("编辑"),
        disabled: !plans.data,
        onSelect: () => setDialog({ kind: "edit", user }),
      },
      {
        label: t("复制订阅地址"),
        onSelect: () => void SubscribeUrl.copy(user.id),
      },
      {
        label: t("邀请的用户"),
        onSelect: () => void navigate(UserConditions.link("inviter_id", user.id)),
      },
      {
        label: t("流量记录"),
        onSelect: () =>
          void navigate(`/users/${user.id}?tab=traffic`, {
            state: ReturnPath.state(location),
          }),
      },
      {
        label: t("修改密码"),
        onSelect: () => setDialog({ kind: "password", user }),
      },
      {
        label: t("分配订单"),
        onSelect: () => setDialog({ kind: "assign-order", user }),
      },
      {
        label: t("查看订单"),
        onSelect: () => void navigate(`/orders?user_id=${user.id}`),
      },
      {
        label: t("调整余额"),
        onSelect: () => setDialog({ kind: "balance", user }),
      },
      {
        label: t("重置流量"),
        onSelect: () => setDialog({ kind: "reset-traffic", user }),
      },
      {
        label: t("重置订阅"),
        onSelect: () => setDialog({ kind: "reset-subscription", user }),
      },
      {
        label: t("删除"),
        destructive: true,
        onSelect: () => setDialog({ kind: "delete", user }),
      },
    ]
  }

  function changeFilters(values: Record<string, string>) {
    if (values.conditions === undefined) {
      setFilters(values)
      return
    }
    const { open, secret } = UserConditions.split(
      UserConditions.parse(values.conditions)
    )
    setSecrets(secret)
    setFilters({ ...values, conditions: UserConditions.stringify(open) })
  }

  return (
    <>
      <PageHeader title={t("用户管理")}>
        <div className="flex flex-wrap gap-2">
          <ActionMenu
            showLabel
            label={t("操作")}
            actions={[
              {
                label: t("批量生成用户"),
                disabled: !plans.data,
                onSelect: () => setDialog({ kind: "generate" }),
              },
              ...batchActions.map((action) => ({
                label: t(batchLabels[action]),
                disabled: selectedCount === 0,
                onSelect: () => setBatch(action),
              })),
              {
                label: t("群发邮件"),
                disabled: selectedCount === 0,
                onSelect: () => setBatch("mail"),
              },
              {
                label: t(batchLabels.delete),
                destructive: true,
                disabled: selectedCount === 0,
                onSelect: () => setBatch("delete"),
              },
            ]}
          />
          <Button
            disabled={!plans.data}
            onClick={() => setDialog({ kind: "create" })}
          >
            <Plus />
            {t("新建用户")}
          </Button>
          <Button
            variant="outline"
            aria-label={t("刷新")}
            onClick={users.reload}
          >
            <RefreshCw />
            {t("刷新")}
          </Button>
        </div>
      </PageHeader>
      <UserFilters
        filter={filter}
        options={{ plans: plans.data ?? [], groups: groups.data ?? [] }}
        onChange={changeFilters}
      />
      <UserBatches batches={batches} onFinish={users.reload} />
      <QueryView query={users}>
        {({ items, total }) => (
          <>
            <DataList
              name="users"
              label={t("用户")}
              rows={items}
              rowKey={(user) => user.id}
              empty={t("没有符合条件的用户")}
              sort={sort}
              onSort={setSort}
              selection={{
                value: selection,
                onChange: select,
                total,
                actions: (
                  <>
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={() => setBatch("export")}
                    >
                      {t("导出")}
                    </Button>
                    <ActionMenu
                      showLabel
                      label={t("批量操作")}
                      actions={[
                        ...batchActions.map((action) => ({
                          label: t(batchLabels[action]),
                          onSelect: () => setBatch(action),
                        })),
                        {
                          label: t("群发邮件"),
                          onSelect: () => setBatch("mail"),
                        },
                        {
                          label: t(batchLabels.delete),
                          destructive: true,
                          onSelect: () => setBatch("delete"),
                        },
                      ]}
                    />
                  </>
                ),
              }}
              columns={[
                {
                  header: t("邮箱"),
                  key: "email",
                  sortable: true,
                  cell: (user) => (
                    <span className="inline-flex flex-wrap items-center gap-x-2">
                      <Link
                        to={`/users/${user.id}`}
                        state={ReturnPath.state(location)}
                        className="-my-2.5 inline-block py-2.5 hover:underline compact:my-0 compact:py-0"
                      >
                        <bdi>{user.email}</bdi>
                      </Link>
                      {user.is_admin && (
                        <Badge tone="neutral">{t("管理员")}</Badge>
                      )}
                    </span>
                  ),
                },
                {
                  header: t("用户 ID"),
                  key: "id",
                  sortable: true,
                  hidden: true,
                  cell: (user) => user.id,
                },
                {
                  header: t("状态"),
                  key: "status",
                  cell: (user) => <StatusBadge status={user.status} />,
                },
                {
                  header: t("套餐", { context: "item" }),
                  key: "plan",
                  long: true,
                  cell: (user) => user.plan_name ?? "—",
                },
                {
                  header: t("权限组"),
                  key: "group",
                  long: true,
                  hidden: true,
                  cell: (user) => user.group_name ?? "—",
                },
                {
                  header: t("流量"),
                  key: "traffic_used",
                  sortable: true,
                  cell: (user) =>
                    user.plan_id === null ? (
                      "—"
                    ) : (
                      <TrafficMeter
                        className="min-w-36"
                        used={user.upload + user.download}
                        limit={user.traffic_limit}
                      />
                    ),
                },
                {
                  header: t("到期时间"),
                  key: "expired_at",
                  sortable: true,
                  cell: (user) =>
                    user.plan_id === null ? (
                      "—"
                    ) : user.expired_at === null ? (
                      t("长期有效")
                    ) : (
                      <>
                        <DateTimeText iso={user.expired_at} />
                        <span className="block text-xs text-muted-foreground">
                          {expiryDistance(user.expired_at)}
                        </span>
                      </>
                    ),
                },
                {
                  header: t("下次重置"),
                  key: "next_reset_at",
                  hidden: true,
                  cell: (user) =>
                    user.next_reset_at === null ? (
                      t("不重置")
                    ) : (
                      <DateTimeText iso={user.next_reset_at} />
                    ),
                },
                {
                  header: t("IP 在线"),
                  key: "online_devices",
                  sortable: true,
                  cell: (user) => (
                    <span className="inline-block min-w-10 tabular-nums">
                      {I18n.number(user.alive_ip)}
                    </span>
                  ),
                },
                {
                  header: t("设备"),
                  key: "device_count",
                  cell: (user) => (
                    <button
                      type="button"
                      aria-label={`${t("设备管理")} ${user.email}`}
                      className="inline-flex min-h-9 items-center text-start underline-offset-4 hover:underline"
                      onClick={() => setDevices(user)}
                    >
                      {Limit.devicesUsage(
                        user.device_count,
                        user.effective_device_limit
                      )}
                    </button>
                  ),
                },
                {
                  header: t("余额"),
                  key: "balance",
                  sortable: true,
                  cell: (user) => Money.format(user.balance),
                },
                {
                  header: t("佣金余额"),
                  key: "commission_balance",
                  sortable: true,
                  hidden: true,
                  cell: (user) => Money.format(user.commission_balance),
                },
                {
                  header: t("备注"),
                  key: "remarks",
                  long: true,
                  hidden: true,
                  cell: (user) => user.remarks || "—",
                },
                {
                  header: t("最近登录"),
                  key: "last_login_at",
                  sortable: true,
                  hidden: true,
                  cell: (user) =>
                    user.last_login_at === null ? (
                      "—"
                    ) : (
                      <DateTimeText iso={user.last_login_at} />
                    ),
                },
                {
                  header: t("最后在线"),
                  key: "last_online_at",
                  sortable: true,
                  hidden: true,
                  cell: (user) => <LastOnline user={user} />,
                },
                {
                  header: t("注册时间"),
                  key: "created_at",
                  sortable: true,
                  hidden: true,
                  cell: (user) => <DateTimeText iso={user.created_at} />,
                },
              ]}
              actions={(user) => (
                <ActionMenu
                  label={t("更多操作 {{name}}", { name: user.email })}
                  actions={menuActions(user)}
                />
              )}
              mobileRow={(user, parts) => {
                const actions = menuActions(user)
                if (parts.selection) {
                  actions.unshift({
                    label: parts.selection.checked
                      ? t("取消选择")
                      : t("选择此用户"),
                    onSelect: () =>
                      parts.selection!.toggle(!parts.selection!.checked),
                  })
                }
                return (
                  <div className="grid min-h-12 min-w-0 gap-1 px-3 py-2">
                    <div className="flex min-w-0 items-center gap-2">
                      <Link
                        to={`/users/${user.id}`}
                        state={ReturnPath.state(location)}
                        title={user.email}
                        className="flex min-w-0 flex-1 items-center gap-2"
                      >
                        <span className="w-12 shrink-0 font-mono text-xs text-muted-foreground">
                          #{user.id}
                        </span>
                        <span
                          aria-hidden
                          className={`size-2 shrink-0 rounded-full ${
                            user.alive_ip > 0
                              ? "bg-emerald-500"
                              : "bg-muted-foreground/40"
                          }`}
                        />
                        <span className="min-w-0 flex-1 truncate text-sm font-medium">
                          <bdi>{user.email}</bdi>
                        </span>
                        <span className="shrink-0">
                          <StatusBadge status={user.status} />
                        </span>
                      </Link>
                      <div className="shrink-0">
                        <ActionMenu
                          showLabel
                          label={t("操作")}
                          actions={actions}
                        />
                      </div>
                    </div>
                    <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-0.5 ps-14 text-xs text-muted-foreground">
                      <span className="tabular-nums">
                        {t("IP 在线")} {I18n.number(user.alive_ip)}
                      </span>
                      <button
                        type="button"
                        className="inline-flex min-h-9 items-center text-start text-primary underline-offset-4 hover:underline"
                        onClick={() => setDevices(user)}
                      >
                        {t("设备")}{" "}
                        {Limit.devicesUsage(
                          user.device_count,
                          user.effective_device_limit
                        )}
                      </button>
                    </div>
                  </div>
                )
              }}
            />
            <Pagination
              page={page}
              total={total}
              onChange={setPage}
            />
          </>
        )}
      </QueryView>
      {dialog && (
        <UserDialogs
          dialog={dialog}
          plans={plans.data ?? []}
          onDone={() => {
            close()
            users.reload()
          }}
          onClose={close}
        />
      )}
      {batch && users.data && (
        <UserBatchDialogs
          dialog={batch}
          scope={UserScopes.of(selection, filter)}
          count={Selections.count(selection, users.data.total)}
          plans={plans.data ?? []}
          onStart={() => {
            setBatch(undefined)
            select(Selections.none)
            batches.reload()
          }}
          onClose={() => setBatch(undefined)}
        />
      )}
      {devices && (
        <Modal
          title={`${t("设备管理")} · ${devices.email}`}
          onClose={() => setDevices(undefined)}
        >
          <ModalBody>
            <UserDevices id={devices.id} />
          </ModalBody>
        </Modal>
      )}
    </>
  )
}
