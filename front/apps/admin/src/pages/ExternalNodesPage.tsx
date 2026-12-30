import { ActionMenu } from "@goboard/shared/components/action-menu"
import { Badge } from "@goboard/shared/components/status-badge"
import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import {
  ConfirmDialog,
  FormModal,
  Modal,
  ModalBody,
} from "@goboard/shared/components/dialog"
import {
  CheckboxField,
  InputField,
  MultiSelectField,
  SecretField,
  SelectField,
  SwitchField,
  TextareaField,
} from "@goboard/shared/components/fields"
import { FilterPills, type FilterPillItem } from "@goboard/shared/components/filter-pills"
import { HelpHint } from "@goboard/shared/components/help-hint"
import { Input } from "@goboard/shared/components/input"
import { Label } from "@goboard/shared/components/label"
import { ListFilters } from "@goboard/shared/components/list-filters"
import { DateTimeText, PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { ListSkeleton } from "@goboard/shared/components/skeleton"
import { Tabs } from "@goboard/shared/components/tabs"
import { Toast } from "@goboard/shared/components/toast"
import { useAction } from "@goboard/shared/hooks/use-action"
import { useAutoRefresh, useQuery, type Query } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { Selections, type Selection } from "@goboard/shared/lib/list-state"
import { ApiError } from "@goboard/shared/lib/api-client"
import { protocolNames } from "@goboard/shared/lib/protocol"
import {
  Activity,
  CircleCheck,
  FolderCog,
  HeartPulse,
  LoaderCircle,
  Plus,
  RefreshCw,
  Search,
  Settings as SettingsIcon,
  Trash2,
  TriangleAlert,
  Waypoints,
} from "lucide-react"
import { useEffect, useId, useMemo, useState } from "react"

import {
  externalNodeGroupsApi,
  externalNodesApi,
  externalNodesImportApi,
  normalizeImportResult,
  type ExternalImportResult,
  type ExternalNode,
  type ExternalNodeGroup,
  type ExternalNodeInput,
  type ProxyTestResult,
} from "../api/external-nodes"
import { groupsApi, type Group } from "../api/groups"
import { plansApi, type Plan } from "../api/plans"
import {
  settingsApi,
  type ExternalSettings,
  type ServerInfo,
  type Settings,
} from "../api/settings"
import {
  ExternalBulkGroupModal,
  ExternalBulkGroupsModal,
  ExternalBulkProxyModal,
} from "./ExternalBulkDialogs"
import { NumberField, Section } from "./settings/SettingsForm"

const refreshInterval = 30_000
const ungrouped = "ungrouped"

type ExternalDialog = { kind: "create" } | { kind: "edit"; node: ExternalNode }

type ExternalImportSource = "clash" | "links"

type ExternalData = {
  nodes: ExternalNode[]
  groups: Group[]
  plans: Plan[]
  nodeGroups: ExternalNodeGroup[]
}

type MonitorFilter = "all" | "online" | "alert"

export function ExternalNodesPage() {
  const query = useQuery(async (signal) => {
    const [nodes, groups, plans, nodeGroups] = await Promise.all([
      externalNodesApi.list(signal),
      groupsApi.list(signal),
      plansApi.list(signal),
      externalNodeGroupsApi.list(signal),
    ])
    // Defensive normalisation: a missing field from an older API must not
    // crash the whole page through `.map()` / `.filter()`.
    return {
      nodes: (Array.isArray(nodes) ? nodes : []).map((node) => ({
        ...node,
        group_ids: Array.isArray(node.group_ids) ? node.group_ids : [],
        plan_ids: Array.isArray(node.plan_ids) ? node.plan_ids : [],
      })),
      groups: Array.isArray(groups) ? groups : [],
      plans: Array.isArray(plans) ? plans : [],
      nodeGroups: Array.isArray(nodeGroups) ? nodeGroups : [],
    }
  })
  useAutoRefresh(query, false, refreshInterval)
  const settings = useQuery((signal) => settingsApi.get(signal), "")
  const [dialog, setDialog] = useState<ExternalDialog>()
  const [importSource, setImportSource] = useState<ExternalImportSource>()
  const [groupsOpen, setGroupsOpen] = useState(false)
  const { pending, error, run } = useAction()

  const close = () => setDialog(undefined)
  const done = () => {
    close()
    query.reload()
  }
  const reload = () => query.reload()
  const data = query.data

  return (
    <>
      <PageHeader
        title={t("外部节点")}
        description={t("管理外部节点、分组、DDNS 和健康检查。")}
      />
      {error && (
        <p
          role="alert"
          className="mb-4 rounded-lg border border-destructive/30 bg-destructive/5 px-3 py-2 text-sm text-destructive"
        >
          {error}
        </p>
      )}
      <QueryView query={query} loading={<ListSkeleton />}>
        {(loaded) => (
          <Tabs
            label={t("外部节点")}
            tabs={[
              {
                value: "nodes",
                label: t("外部节点"),
                icon: Waypoints,
                content: () => (
                  <ExternalNodesTab
                    data={loaded}
                    pending={pending}
                    run={run}
                    onReload={reload}
                    onAdd={() => setDialog({ kind: "create" })}
                    onEdit={(node) => setDialog({ kind: "edit", node })}
                    onImport={(source) => setImportSource(source)}
                    onManageGroups={() => setGroupsOpen(true)}
                  />
                ),
              },
              {
                value: "monitor",
                label: t("DDNS 健康监控"),
                icon: Activity,
                content: () => (
                  <ExternalMonitorTab
                    data={loaded}
                    settings={settings}
                    pending={pending}
                    run={run}
                    onReload={reload}
                    onEdit={(node) => setDialog({ kind: "edit", node })}
                  />
                ),
              },
            ]}
          />
        )}
      </QueryView>
      {(dialog?.kind === "create" || dialog?.kind === "edit") && (
        <ExternalNodeModal
          key={dialog.kind === "edit" ? `edit-${dialog.node.id}` : "create"}
          node={dialog.kind === "edit" ? dialog.node : undefined}
          groups={data?.groups ?? []}
          plans={data?.plans ?? []}
          nodeGroups={data?.nodeGroups ?? []}
          onClose={close}
          onDone={done}
        />
      )}
      {importSource && (
        <ExternalImportModal
          key={importSource}
          source={importSource}
          groups={data?.groups ?? []}
          plans={data?.plans ?? []}
          nodeGroups={data?.nodeGroups ?? []}
          onClose={() => {
            setImportSource(undefined)
            query.reload()
          }}
          onDone={() => {
            setImportSource(undefined)
            query.reload()
          }}
        />
      )}
      {groupsOpen && (
        <ExternalGroupsModal
          groups={data?.nodeGroups ?? []}
          onClose={() => {
            setGroupsOpen(false)
            query.reload()
          }}
          onChanged={query.reload}
        />
      )}
    </>
  )
}

function ExternalNodesTab({
  data,
  pending,
  run,
  onReload,
  onAdd,
  onEdit,
  onImport,
  onManageGroups,
}: {
  data: ExternalData
  pending: boolean
  run: (fn: () => Promise<void>) => Promise<void>
  onReload: () => void
  onAdd: () => void
  onEdit: (node: ExternalNode) => void
  onImport: (source: ExternalImportSource) => void
  onManageGroups: () => void
}) {
  const [search, setSearch] = useState("")
  const [groupFilter, setGroupFilter] = useState("")
  const [selection, setSelection] = useState<Selection>(Selections.none)
  const [deleting, setDeleting] = useState<number[]>()
  const [proxyOpen, setProxyOpen] = useState(false)
  const [bulkGroupOpen, setBulkGroupOpen] = useState(false)
  const [bulkGroupsOpen, setBulkGroupsOpen] = useState(false)

  useEffect(() => {
    setSelection(Selections.none)
  }, [groupFilter, search])

  // 删除、导入或批量操作后节点集合会变化，清掉已经不存在的选择，避免批量栏
  // 继续对旧 ID 操作。
  useEffect(() => {
    setSelection((current) => {
      if (current.all) return current
      const ids = new Set(data.nodes.map((node) => node.id))
      const next = new Set([...current.ids].filter((id) => ids.has(id)))
      if (next.size === current.ids.size) return current
      return { ids: next, all: false }
    })
  }, [data.nodes])

  const nodeGroupName = (id: number | null) =>
    data.nodeGroups.find((group) => group.id === id)?.name

  const groupCounts = useMemo(() => {
    const counts = new Map<number, number>()
    let none = 0
    for (const node of data.nodes) {
      if (node.node_group_id === null) none++
      else counts.set(node.node_group_id, (counts.get(node.node_group_id) ?? 0) + 1)
    }
    return { counts, none }
  }, [data.nodes])

  const groupItems: FilterPillItem<string>[] = [
    { value: "", label: t("全部"), count: data.nodes.length },
    {
      value: ungrouped,
      label: t("未分组"),
      count: groupCounts.none,
    },
    ...data.nodeGroups.map((group) => ({
      value: String(group.id),
      label: group.name,
      count: groupCounts.counts.get(group.id) ?? 0,
    })),
  ]

  const needle = search.trim().toLowerCase()
  const nodes = data.nodes.filter((node) => {
    if (groupFilter === ungrouped && node.node_group_id !== null) return false
    if (
      groupFilter &&
      groupFilter !== ungrouped &&
      node.node_group_id !== Number(groupFilter)
    ) {
      return false
    }
    return (
      needle === "" ||
      node.name.toLowerCase().includes(needle) ||
      `${node.host}:${node.port}`.toLowerCase().includes(needle)
    )
  })

  const selectedIDs = selection.all
    ? nodes.map((node) => node.id)
    : Array.from(selection.ids)
  const selectedNodes = data.nodes.filter((node) =>
    selectedIDs.includes(node.id)
  )
  const commonProxy =
    selectedNodes.length > 0 &&
    selectedNodes.every((node) => node.proxy_url === selectedNodes[0]!.proxy_url)
      ? selectedNodes[0]!.proxy_url
      : undefined

  function toggleShow(node: ExternalNode, show: boolean) {
    void run(async () => {
      await externalNodesApi.setShow(node.id, show)
      onReload()
    })
  }

  async function deleteSelected() {
    if (!deleting) return
    await externalNodesApi.batchDelete(deleting)
    setSelection(Selections.none)
    setDeleting(undefined)
    onReload()
  }

  function batchShow(show: boolean) {
    void run(async () => {
      await externalNodesApi.batchSetShow(selectedIDs, show)
      onReload()
    })
  }

  function batchSyncDoh() {
    void run(async () => {
      const result = await externalNodesApi.batchSyncDoh(selectedIDs)
      if (result.failed === 0) {
        Toast.success(
          t("已同步 {{count}} 个外部节点", { count: result.synced })
        )
      } else {
        Toast.error(
          t("已同步 {{synced}} 个，失败 {{failed}} 个", {
            synced: result.synced,
            failed: result.failed,
          })
        )
      }
      onReload()
    })
  }

  return (
    <>
      <div className="mb-3 grid gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <Button
            variant="outline"
            size="icon"
            aria-label={t("刷新")}
            title={t("刷新")}
            onClick={onReload}
          >
            <RefreshCw />
          </Button>
          <Button onClick={onAdd}>
            <Plus />
            {t("添加")}
          </Button>
          <ActionMenu
            showLabel
            label={t("导入")}
            actions={[
              {
                label: t("批量导入 Clash"),
                onSelect: () => onImport("clash"),
              },
              {
                label: t("解析链接"),
                onSelect: () => onImport("links"),
              },
            ]}
          />
          <Button
            variant="outline"
            size="icon"
            aria-label={t("管理分组")}
            title={t("管理分组")}
            onClick={onManageGroups}
          >
            <FolderCog />
          </Button>
        </div>
        <ListFilters
          className="mb-0 lg:grid-cols-[minmax(0,20rem)_minmax(0,1fr)]"
          count={groupFilter ? 1 : 0}
          search={<SearchInput value={search} onChange={setSearch} />}
        >
          <FilterPills
            className="col-span-2 lg:col-span-1"
            label={t("节点分组")}
            value={groupFilter}
            onChange={setGroupFilter}
            items={groupItems}
          />
        </ListFilters>
      </div>

      {selectedIDs.length > 0 && (
        <div className="mb-3 grid gap-2 rounded-xl border bg-card px-3 py-2 shadow-xs">
          <div className="flex items-center justify-between gap-2">
            <span role="status" className="text-sm font-medium tabular-nums">
              {t("批量操作 · 已选 {{count}} 个", {
                count: selectedIDs.length,
              })}
            </span>
            <Button
              size="sm"
              variant="ghost"
              disabled={pending}
              onClick={() => setSelection(Selections.none)}
            >
              {t("取消选择")}
            </Button>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" disabled={pending} onClick={batchSyncDoh}>
              <RefreshCw />
              {t("批量立即同步 DoH")}
            </Button>
            <Button
              size="sm"
              variant="outline"
              disabled={pending}
              onClick={() => setProxyOpen(true)}
            >
              {t("批量修改代理地址")}
            </Button>
            <ActionMenu
              showLabel
              label={t("更多批量操作")}
              actions={[
                {
                  label: t("批量显示"),
                  disabled: pending,
                  onSelect: () => batchShow(true),
                },
                {
                  label: t("批量隐藏"),
                  disabled: pending,
                  onSelect: () => batchShow(false),
                },
                {
                  label: t("批量修改分组"),
                  disabled: pending,
                  onSelect: () => setBulkGroupOpen(true),
                },
                {
                  label: t("批量修改权限组"),
                  disabled: pending,
                  onSelect: () => setBulkGroupsOpen(true),
                },
                {
                  label: t("批量删除"),
                  destructive: true,
                  disabled: pending,
                  onSelect: () => setDeleting(selectedIDs),
                },
              ]}
            />
          </div>
        </div>
      )}

      <DataList
        label={t("外部节点")}
        rows={nodes}
        rowKey={(node) => node.id}
        empty={t("暂无匹配的外部节点")}
        selection={{
          value: selection,
          onChange: setSelection,
          total: nodes.length,
          actions: null,
        }}
        selectionBar={false}
        columns={[
          {
            header: t("节点 ID"),
            cell: (node) => (
              <span className="inline-flex flex-wrap items-center gap-1.5">
                <span className="font-mono text-xs text-muted-foreground">
                  #{node.id}
                </span>
                <Badge tone="primary">{protocolLabel(node.protocol)}</Badge>
              </span>
            ),
          },
          {
            header: t("显示"),
            cell: (node) => (
              <SwitchField
                label=""
                checked={node.show}
                disabled={pending}
                aria-label={node.show ? t("隐藏") : t("显示")}
                title={node.show ? t("隐藏") : t("显示")}
                onChange={(event) => toggleShow(node, event.target.checked)}
              />
            ),
          },
          {
            header: t("节点"),
            long: true,
            cell: (node) => (
              <button
                type="button"
                aria-label={t("编辑 {{name}}", { name: node.name })}
                onClick={() => onEdit(node)}
                className="grid w-full min-w-0 cursor-pointer gap-1 rounded-md text-start outline-none transition-colors hover:bg-muted/50 focus-visible:ring-3 focus-visible:ring-ring/60"
              >
                <bdi className="font-medium">{node.name}</bdi>
                <span className="font-mono text-xs wrap-anywhere text-muted-foreground">
                  {node.host}:{node.port}
                </span>
                <span className="flex flex-wrap gap-1 text-xs">
                  {node.node_group_id !== null && (
                    <Badge tone="neutral">
                      {nodeGroupName(node.node_group_id) ?? t("未分组")}
                    </Badge>
                  )}
                  {data.groups
                    .filter(({ id }) => node.group_ids.includes(id))
                    .map(({ id, name }) => (
                      <Badge key={`group-${id}`} tone="neutral">
                        {name}
                      </Badge>
                    ))}
                  {data.plans
                    .filter(({ id }) => node.plan_ids.includes(id))
                    .map(({ id, name }) => (
                      <Badge key={`plan-${id}`} tone="primary">
                        {name}
                      </Badge>
                    ))}
                  {node.group_ids.length === 0 &&
                    node.plan_ids.length === 0 && (
                      <Badge tone="warning">{t("未分配")}</Badge>
                    )}
                </span>
              </button>
            ),
          },
        ]}
        mobileRow={(node, parts) => {
          const labels = [
            node.node_group_id !== null
              ? nodeGroupName(node.node_group_id) ?? t("未分组")
              : null,
            ...data.groups
              .filter(({ id }) => node.group_ids.includes(id))
              .map(({ name }) => name),
            ...data.plans
              .filter(({ id }) => node.plan_ids.includes(id))
              .map(({ name }) => name),
          ].filter((label): label is string => label !== null)
          const extra = labels.length - 2
          return (
            <div className="flex min-w-0 items-center gap-2 px-2 py-1">
              <div className="flex w-[80px] shrink-0 items-center gap-1">
                {parts.selection && (
                  <label
                    onClick={(event) => event.stopPropagation()}
                    className="flex size-10 shrink-0 cursor-pointer items-center justify-center"
                  >
                    <input
                      type="checkbox"
                      aria-label={parts.selection.label}
                      className="size-4 accent-primary"
                      checked={parts.selection.checked}
                      onChange={(event) =>
                        parts.selection!.toggle(event.target.checked)
                      }
                    />
                  </label>
                )}
                <span className="grid min-w-0 gap-0.5">
                  <Badge
                    tone="primary"
                    className="px-1 py-0 text-[10px] leading-4"
                  >
                    {protocolTag(node.protocol)}
                  </Badge>
                  <span className="font-mono text-[10px] leading-4 text-muted-foreground">
                    #{node.id}
                  </span>
                </span>
              </div>
              <div
                onClick={(event) => event.stopPropagation()}
                className="flex w-11 shrink-0 justify-center"
              >
                <SwitchField
                  label=""
                  fieldClassName="min-h-8 min-w-9 gap-0 justify-center"
                  checked={node.show}
                  disabled={pending}
                  aria-label={node.show ? t("隐藏") : t("显示")}
                  title={node.show ? t("隐藏") : t("显示")}
                  onChange={(event) =>
                    toggleShow(node, event.target.checked)
                  }
                />
              </div>
              <button
                type="button"
                aria-label={t("编辑 {{name}}", { name: node.name })}
                onClick={() => onEdit(node)}
                className="min-w-0 flex-1 cursor-pointer rounded-md text-start outline-none transition-colors hover:bg-muted/50 focus-visible:ring-3 focus-visible:ring-ring/60"
              >
                <div className="flex min-w-0 items-center gap-1">
                  <bdi className="min-w-0 flex-1 truncate text-sm font-medium">
                    {node.name}
                  </bdi>
                </div>
                <span className="block truncate font-mono text-xs text-muted-foreground">
                  {node.host}:{node.port}
                </span>
                <span className="mt-0.5 flex flex-wrap gap-1 text-[10px] leading-4">
                  {labels.length === 0 ? (
                    <Badge
                      tone="warning"
                      className="px-1 py-0 text-[10px] leading-4"
                    >
                      {t("未分配")}
                    </Badge>
                  ) : (
                    <>
                      {labels.slice(0, 2).map((label, index) => (
                        <Badge
                          key={`${label}-${index}`}
                          tone="neutral"
                          className="max-w-full px-1 py-0 text-[10px] leading-4"
                        >
                          <span className="truncate">{label}</span>
                        </Badge>
                      ))}
                      {extra > 0 && (
                        <Badge
                          tone="neutral"
                          className="px-1 py-0 text-[10px] leading-4"
                        >
                          +{extra}
                        </Badge>
                      )}
                    </>
                  )}
                </span>
              </button>
            </div>
          )
        }}
      />
      {deleting && (
        <ConfirmDialog
          title={t("删除选中的外部节点？")}
          description={t("将删除 {{count}} 个节点，无法恢复。", {
            count: deleting.length,
          })}
          confirmLabel={t("删除")}
          onClose={() => setDeleting(undefined)}
          onConfirm={deleteSelected}
        />
      )}
      {proxyOpen && (
        <ExternalBulkProxyModal
          ids={selectedIDs}
          defaultValue={commonProxy}
          onClose={() => setProxyOpen(false)}
          onDone={() => {
            setProxyOpen(false)
            onReload()
          }}
        />
      )}
      {bulkGroupOpen && (
        <ExternalBulkGroupModal
          ids={selectedIDs}
          nodeGroups={data.nodeGroups}
          onClose={() => setBulkGroupOpen(false)}
          onDone={() => {
            setBulkGroupOpen(false)
            onReload()
          }}
        />
      )}
      {bulkGroupsOpen && (
        <ExternalBulkGroupsModal
          ids={selectedIDs}
          groups={data.groups}
          onClose={() => setBulkGroupsOpen(false)}
          onDone={() => {
            setBulkGroupsOpen(false)
            onReload()
          }}
        />
      )}
    </>
  )
}

function ExternalMonitorTab({
  data,
  settings,
  pending,
  run,
  onReload,
  onEdit,
}: {
  data: ExternalData
  settings: Query<Settings & ServerInfo>
  pending: boolean
  run: (fn: () => Promise<void>) => Promise<void>
  onReload: () => void
  onEdit: (node: ExternalNode) => void
}) {
  const [filter, setFilter] = useState<MonitorFilter>("all")
  const [settingsOpen, setSettingsOpen] = useState(false)
  const [runningID, setRunningID] = useState<string>()

  const filterItems: FilterPillItem<MonitorFilter>[] = [
    { value: "all", label: t("全部"), count: data.nodes.length },
    {
      value: "online",
      label: t("在线"),
      count: data.nodes.filter(isOnline).length,
      icon: CircleCheck,
    },
    {
      value: "alert",
      label: t("异常报警"),
      count: data.nodes.filter(isAlert).length,
      icon: TriangleAlert,
    },
  ]

  const nodes =
    filter === "all"
      ? data.nodes
      : data.nodes.filter((node) => (filter === "online" ? isOnline(node) : isAlert(node)))

  function runAction(
    node: ExternalNode,
    kind: "ddns" | "health",
    action: () => Promise<unknown>,
    message: string
  ) {
    const key = `${kind}:${node.id}`
    setRunningID(key)
    void run(async () => {
      await action()
      Toast.success(message)
      onReload()
    }).finally(() => setRunningID(undefined))
  }

  return (
    <>
      <div className="mb-4 grid gap-3">
        <div className="flex flex-wrap items-start justify-between gap-2">
          <div className="flex min-w-0 items-start gap-1">
            <p className="min-w-0 text-sm text-muted-foreground">
              {t("按节点周期同步 DDNS 并执行轻量健康检查。")}
            </p>
            <HelpHint label={t("说明")}>
              {t(
                "仅对启用 DDNS 或健康检查的节点执行；单节点异常只记录在该节点上，不阻塞订阅和内部节点。"
              )}
            </HelpHint>
          </div>
          <div className="flex shrink-0 gap-1">
            <Button
              variant="ghost"
              size="icon"
              aria-label={t("刷新")}
              title={t("刷新")}
              onClick={onReload}
            >
              <RefreshCw />
            </Button>
            <Button
              variant="ghost"
              size="icon"
              aria-label={t("后台任务设置")}
              title={t("后台任务设置")}
              disabled={!settings.data}
              onClick={() => setSettingsOpen(true)}
            >
              <SettingsIcon />
            </Button>
          </div>
        </div>
        <FilterPills
          label={t("状态筛选")}
          value={filter}
          onChange={setFilter}
          items={filterItems}
        />
      </div>

      <DataList
        label={t("DDNS 健康监控")}
        rows={nodes}
        rowKey={(node) => node.id}
        empty={t("暂无匹配的外部节点")}
        columns={[
          {
            header: t("节点名称"),
            long: true,
            cell: (node) => (
              <button
                type="button"
                aria-label={t("编辑 {{name}}", { name: node.name })}
                onClick={() => onEdit(node)}
                className="grid w-full min-w-0 cursor-pointer gap-1 rounded-md text-start outline-none transition-colors hover:bg-muted/50 focus-visible:ring-3 focus-visible:ring-ring/60"
              >
                <bdi className="font-medium">{node.name}</bdi>
                {node.ddns_enabled && node.ddns_domain && (
                  <span className="text-xs text-muted-foreground">
                    {node.ddns_domain}
                  </span>
                )}
                <span className="flex flex-wrap gap-1">
                  {node.health_enabled && (
                    <Badge tone="neutral">
                      {node.health_mode === "tcp"
                        ? "TCP"
                        : node.health_mode === "icmp"
                          ? "ICMP"
                          : "URL"}
                    </Badge>
                  )}
                  {node.ddns_enabled && (
                    <Badge tone="neutral">
                      {recordTypeLabel(node.ddns_record_type)}
                    </Badge>
                  )}
                </span>
              </button>
            ),
          },
          {
            header: t("IP:端口"),
            long: true,
            cell: (node) => (
              <span className="grid gap-0.5">
                <span className="font-mono text-xs wrap-anywhere">
                  {node.host}:{node.port}
                </span>
                {node.ddns_enabled &&
                  (node.ddns_last_ip || node.ddns_last_ipv6) && (
                    <span className="break-all text-xs text-muted-foreground">
                      {[node.ddns_last_ip, node.ddns_last_ipv6]
                        .filter(Boolean)
                        .join(" · ")}
                    </span>
                  )}
              </span>
            ),
          },
          {
            header: t("状态"),
            long: true,
            cell: (node) => {
              const status = monitorStatus(node, runningID === `health:${node.id}`)
              return (
                <span className="grid gap-1">
                  <Badge tone={status.tone}>{status.label}</Badge>
                  {node.health_last_check_at && (
                    <span className="text-xs text-muted-foreground">
                      {node.health_last_latency_ms > 0
                        ? `${node.health_last_latency_ms} ms · `
                        : ""}
                      <DateTimeText iso={node.health_last_check_at} />
                    </span>
                  )}
                  {node.health_last_error && (
                    <span className="break-words text-xs text-destructive">
                      {node.health_last_error}
                    </span>
                  )}
                </span>
              )
            },
          },
        ]}
        actions={(node) => (
          <span className="flex items-center gap-0.5">
            <Button
              variant="ghost"
              size="icon"
              disabled={pending || !node.ddns_enabled}
              aria-label={t("同步 DDNS")}
              title={t("同步 DDNS")}
              onClick={() =>
                runAction(
                  node,
                  "ddns",
                  () => externalNodesApi.sync(node.id),
                  t("DDNS 已同步")
                )
              }
            >
              <RefreshCw />
            </Button>
            <Button
              variant="ghost"
              size="icon"
              disabled={pending || !node.health_enabled}
              aria-label={t("健康检查")}
              title={t("健康检查")}
              onClick={() =>
                runAction(
                  node,
                  "health",
                  () => externalNodesApi.health(node.id),
                  t("健康检查完成")
                )
              }
            >
              <HeartPulse />
            </Button>
          </span>
        )}
      />
      {settingsOpen && settings.data && (
        <ExternalSettingsModal
          settings={settings.data.external}
          onClose={() => setSettingsOpen(false)}
          onSaved={settings.reload}
        />
      )}
    </>
  )
}

function ExternalSettingsModal({
  settings,
  onClose,
  onSaved,
}: {
  settings: ExternalSettings
  onClose: () => void
  onSaved: () => void
}) {
  return (
    <FormModal
      title={t("后台任务设置")}
      className="sm:max-w-lg"
      onClose={onClose}
      onSubmit={async (values) => {
        await settingsApi.save("external", {
          enabled: values.checked("enabled"),
          scan_interval_seconds: values.number("scan_interval_seconds"),
          health_interval_seconds: values.number("health_interval_seconds"),
          timeout_millis: values.number("timeout_millis"),
          max_concurrency: values.number("max_concurrency"),
        })
        Toast.success(t("已保存"))
        onSaved()
        onClose()
      }}
    >
      <SwitchField
        fieldClassName="sm:col-span-2"
        label={t("启用外部节点后台任务")}
        name="enabled"
        defaultChecked={settings.enabled}
      />
      <NumberField
        label={t("扫描周期（秒）")}
        name="scan_interval_seconds"
        min={60}
        max={86400}
        defaultValue={settings.scan_interval_seconds}
      />
      <NumberField
        label={t("默认健康检查周期（秒）")}
        name="health_interval_seconds"
        min={15}
        max={3600}
        defaultValue={settings.health_interval_seconds}
      />
      <NumberField
        label={t("操作超时（毫秒）")}
        name="timeout_millis"
        min={500}
        max={30000}
        defaultValue={settings.timeout_millis}
      />
      <NumberField
        label={t("并发数")}
        name="max_concurrency"
        min={1}
        max={16}
        defaultValue={settings.max_concurrency}
      />
      <p className="text-xs text-muted-foreground sm:col-span-2">
        {t("按节点周期异步执行，单节点异常不会阻塞订阅和内部节点。")}
      </p>
    </FormModal>
  )
}

function SearchInput({
  value,
  onChange,
}: {
  value: string
  onChange: (value: string) => void
}) {
  const label = t("搜索节点名称 / 地址")
  return (
    <div className="relative min-w-0">
      <Search
        aria-hidden
        className="pointer-events-none absolute start-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground"
      />
      <Input
        value={value}
        onChange={(event) => onChange(event.target.value)}
        placeholder={label}
        aria-label={label}
        type="search"
        className="ps-9"
        autoCapitalize="none"
      />
    </div>
  )
}

function protocolLabel(protocol: string) {
  return protocolNames[protocol as keyof typeof protocolNames] ?? protocol.toUpperCase()
}

// 紧凑行里使用短标签，避免 “Shadowsocks” 之类的名称挤占内容列
const protocolTags: Record<string, string> = {
  vmess: "vmess",
  vless: "vless",
  trojan: "trojan",
  shadowsocks: "ss",
  hysteria: "hy2",
  hysteria1: "hy1",
  tuic: "tuic",
  naive: "naive",
  ssr: "ssr",
  wireguard: "wg",
  anytls: "anytls",
  mieru: "mieru",
  socks: "socks",
}

function protocolTag(protocol: string) {
  return protocolTags[protocol] ?? protocol
}

function recordTypeLabel(type: string) {
  switch (type) {
    case "v4":
      return "IPv4"
    case "v6":
      return "IPv6"
    case "both":
      return "IPv4 + IPv6"
    default:
      return type.toUpperCase()
  }
}

function isOnline(node: ExternalNode) {
  return (
    node.health_enabled &&
    !node.health_alert &&
    node.health_state === "online"
  )
}

function isAlert(node: ExternalNode) {
  return (
    node.health_enabled &&
    (node.health_alert ||
      node.health_state === "alert" ||
      node.health_state === "retrying")
  )
}

function monitorStatus(node: ExternalNode, checking: boolean) {
  if (checking) return { tone: "warning" as const, label: t("检查中") }
  if (!node.health_enabled)
    return { tone: "neutral" as const, label: t("未启用") }
  if (!node.health_last_check_at || node.health_state === "")
    return { tone: "warning" as const, label: t("检查中") }
  if (isAlert(node)) return { tone: "danger" as const, label: t("异常") }
  if (isOnline(node)) return { tone: "good" as const, label: t("在线") }
  return {
    tone: "neutral" as const,
    label: node.health_state || t("未检查"),
  }
}

function parseObject(text: string, label: string): Record<string, unknown> {
  if (text.trim() === "") return {}
  const value: unknown = JSON.parse(text)
  if (value === null || typeof value !== "object" || Array.isArray(value)) {
    throw new Error(t("{{label}}必须为 JSON 对象", { label }))
  }
  return value as Record<string, unknown>
}

function ExternalNodeModal({
  node,
  groups,
  plans,
  nodeGroups,
  onClose,
  onDone,
}: {
  node?: ExternalNode
  groups: Group[]
  plans: Plan[]
  nodeGroups: ExternalNodeGroup[]
  onClose: () => void
  onDone: () => void
}) {
  const credentialsHelp = t(
    "外部节点使用固定凭据：VMess/VLess/TUIC 用 fixed_uuid，Trojan/Shadowsocks/Hysteria/AnyTLS/SSR 用 fixed_password，Naive/Mieru/Socks 用 fixed_username + fixed_password，Reality 用 reality_public_key + reality_short_id。"
  )
  const proxyInputID = useId()
  const [testingProxy, setTestingProxy] = useState(false)
  const [proxyTest, setProxyTest] = useState<ProxyTestResult>()
  const [confirmingDelete, setConfirmingDelete] = useState(false)

  async function runProxyTest(form: HTMLFormElement | null) {
    if (!form || testingProxy) return
    const valueOf = (name: string) =>
      (form.elements.namedItem(name) as HTMLInputElement | null)?.value ?? ""
    const allowPrivate =
      (form.elements.namedItem("allow_private") as HTMLInputElement | null)
        ?.checked ?? false
    setTestingProxy(true)
    setProxyTest(undefined)
    try {
      setProxyTest(
        await externalNodesApi.testProxy({
          proxy_url: valueOf("proxy_url"),
          proxy_dns_url: valueOf("proxy_dns_url"),
          ddns_source_domain: valueOf("ddns_source_domain"),
          allow_private: allowPrivate,
        })
      )
    } catch (error) {
      setProxyTest({
        ok: false,
        latency_ms: 0,
        error: ApiError.messageOf(error),
      })
    } finally {
      setTestingProxy(false)
    }
  }

  return (
    <>
      <FormModal
      title={node ? t("编辑外部节点") : t("新建外部节点")}
      className="sm:max-w-2xl"
      onClose={onClose}
      onSubmit={async (values) => {
        const config = parseObject(values.raw("config_json"), t("节点配置"))
        const client = parseObject(values.raw("client_json"), t("客户端配置"))
        const nodeGroup = values.text("node_group_id")
        const input: ExternalNodeInput = {
          name: values.text("name"),
          group_ids: values.list("group_ids").map(Number),
          plan_ids: values.list("plan_ids").map(Number),
          show: values.checked("show"),
          node_group_id: nodeGroup === "" ? null : Number(nodeGroup),
          sort: values.number("sort"),
          allow_private: values.checked("allow_private"),
          protocol: values.text("protocol"),
          host: values.text("host"),
          port: values.number("port"),
          config,
          client,
          ddns_enabled: values.checked("ddns_enabled"),
          ddns_domain: values.text("ddns_domain"),
          ddns_source_domain: values.text("ddns_source_domain"),
          ddns_update_url: values.text("ddns_update_url"),
          doh_conf_url: values.text("doh_conf_url"),
          proxy_dns_url: values.text("proxy_dns_url"),
          proxy_url: values.text("proxy_url"),
          cf_api_token: values.raw("cf_api_token"),
          cf_api_token_clear: values.checked("cf_api_token_clear"),
          cf_zone_id: values.text("cf_zone_id"),
          ddns_record_type: values.text(
            "ddns_record_type"
          ) as ExternalNodeInput["ddns_record_type"],
          ddns_interval: values.number("ddns_interval"),
          health_enabled: values.checked("health_enabled"),
          health_mode: values.text(
            "health_mode"
          ) as ExternalNodeInput["health_mode"],
          health_url: values.text("health_url"),
          health_interval: values.number("health_interval"),
          health_timeout_ms: values.number("health_timeout_ms"),
        }
        if (node) await externalNodesApi.update(node.id, input)
        else await externalNodesApi.create(input)
        onDone()
      }}
    >
      <InputField
        label={t("名称")}
        name="name"
        defaultValue={node?.name}
        maxLength={255}
        required
      />
      <SelectField
        label={t("协议")}
        name="protocol"
        defaultValue={node?.protocol ?? "vless"}
        required
      >
        {Object.entries(protocolNames).map(([value, label]) => (
          <option key={value} value={value}>
            {label}
          </option>
        ))}
      </SelectField>
      <InputField
        label={t("连接地址")}
        name="host"
        defaultValue={node?.host}
        autoCapitalize="none"
        required
      />
      <NumberField
        label={t("连接端口")}
        name="port"
        min={1}
        max={65535}
        defaultValue={node?.port ?? 443}
        required
      />
      <SelectField
        label={t("节点分组")}
        name="node_group_id"
        defaultValue={node?.node_group_id ?? ""}
      >
        <option value="">{t("未分组")}</option>
        {nodeGroups.map((group) => (
          <option key={group.id} value={group.id}>
            {group.name}
          </option>
        ))}
      </SelectField>
      <SwitchField
        label={t("对用户显示")}
        name="show"
        defaultChecked={node?.show ?? true}
      />
      <NumberField label={t("排序")} name="sort" defaultValue={node?.sort ?? 0} />
      <SwitchField
        fieldClassName="sm:col-span-2"
        label={t("允许内网地址（仅限可信节点/测试）")}
        name="allow_private"
        defaultChecked={node?.allow_private ?? false}
      />
      <MultiSelectField
        label={t("权限组")}
        name="group_ids"
        options={groups.map(({ id, name }) => ({ value: id, label: name }))}
        defaultValues={node?.group_ids ?? []}
      />
      <MultiSelectField
        label={t("套餐")}
        name="plan_ids"
        options={plans.map(({ id, name }) => ({ value: id, label: name }))}
        defaultValues={node?.plan_ids ?? []}
      />
      <p className="text-sm text-muted-foreground sm:col-span-2">
        {t("至少选择一个权限组或套餐，否则该节点不会下发到任何用户。")}
      </p>
      <TextareaField
        fieldClassName="sm:col-span-2"
        label={t("节点配置（JSON）")}
        name="config_json"
        className="font-mono"
        rows={8}
        defaultValue={JSON.stringify(node?.config ?? {}, null, 2)}
        placeholder='{"stream_type":"ws","tls_type":"tls","path":"/ws"}'
      />
      <TextareaField
        fieldClassName="sm:col-span-2"
        label={t("客户端配置（JSON）")}
        name="client_json"
        className="font-mono"
        rows={6}
        defaultValue={JSON.stringify(node?.client ?? {}, null, 2)}
        placeholder='{"sni":"example.com","fixed_uuid":"...","fixed_password":"...","reality_public_key":"..."}'
      />
      <div className="flex items-start gap-1 sm:col-span-2">
        <HelpHint label={t("说明")}>{credentialsHelp}</HelpHint>
        <p className="min-w-0 text-sm text-muted-foreground">
          {t("外部节点使用固定凭据，详细字段说明见问号。")}
        </p>
      </div>

      <Section title={t("DDNS")}>
        <div className="grid gap-1 sm:col-span-2">
          <SwitchField
            label={t("启用 Cloudflare DDNS")}
            name="ddns_enabled"
            defaultChecked={node?.ddns_enabled ?? false}
          />
          <p className="text-xs text-muted-foreground">
            {t("开启后按周期通过 Cloudflare 更新 DDNS 记录。")}
          </p>
        </div>
        <InputField
          label={t("源域名")}
          name="ddns_source_domain"
          defaultValue={node?.ddns_source_domain}
          placeholder="myip.example.com"
          autoCapitalize="none"
        />
        <InputField
          fieldClassName="sm:col-span-2"
          label={t("自动获取 DoH 的 .conf 链接 (可选)")}
          name="doh_conf_url"
          defaultValue={node?.doh_conf_url}
          placeholder="https://example.com/dns.conf"
          autoCapitalize="none"
          spellCheck={false}
        />
        <InputField
          fieldClassName="sm:col-span-2"
          label={t("Proxy DNS (DoH)")}
          name="proxy_dns_url"
          defaultValue={node?.proxy_dns_url}
          placeholder="https://47.112.222.217:16666/dns-query"
          autoCapitalize="none"
          spellCheck={false}
        />
        <div className="grid w-full min-w-0 content-start gap-2 sm:col-span-2">
          <Label htmlFor={proxyInputID}>
            {t("代理地址 (SOCKS5 / HTTP / 节点链接)")}
          </Label>
          <div className="flex items-end gap-2">
            <div className="min-w-0 flex-1">
              <Input
                id={proxyInputID}
                name="proxy_url"
                defaultValue={node?.proxy_url}
                placeholder="socks5://user:pass@host:1080"
                autoCapitalize="none"
                spellCheck={false}
              />
            </div>
            <Button
              type="button"
              variant="outline"
              disabled={testingProxy}
              onClick={(event) => void runProxyTest(event.currentTarget.form)}
              className="shrink-0"
            >
              {testingProxy && (
                <LoaderCircle className="size-4 animate-spin" />
              )}
              {testingProxy ? t("测试中…") : t("测试代理")}
            </Button>
          </div>
          <p className="text-xs text-muted-foreground">
            {t(
              "支持 socks5://、socks5h://、http://、https:// 以及受支持的节点链接（vless://、vmess://、ss://、trojan://、hysteria2://、hy2://、tuic://、anytls://、naive+https://、mierus://）。节点链接需要服务器安装 mihomo。"
            )}
          </p>
          {proxyTest && (
            <p
              role="status"
              className={
                proxyTest.ok
                  ? "text-xs text-emerald-600 dark:text-emerald-400"
                  : "text-xs wrap-anywhere text-destructive"
              }
            >
              {proxyTest.ok
                ? `${t("成功")} · ${proxyTest.latency_ms} ms${proxyTest.ip ? ` · ${proxyTest.ip}` : ""}`
                : `${t("失败")}：${proxyTest.error ?? ""}`}
            </p>
          )}
        </div>
        <InputField
          label={t("DDNS 域名 (Cloudflare 子域名)")}
          name="ddns_domain"
          defaultValue={node?.ddns_domain}
          placeholder="node.example.com"
          autoCapitalize="none"
        />
        <SecretField
          label={t("Cloudflare API Token")}
          name="cf_api_token"
          defaultValue={node?.cf_api_token}
          placeholder={t("编辑时留空则保留原 Token")}
          autoComplete="off"
        />
        <CheckboxField
          label={t("清除 Cloudflare Token")}
          name="cf_api_token_clear"
        />
        <InputField
          label={t("Cloudflare Zone ID (可选)")}
          name="cf_zone_id"
          defaultValue={node?.cf_zone_id}
          placeholder={t("留空自动查询")}
          autoCapitalize="none"
        />
        <SelectField
          label={t("DDNS 记录类型")}
          name="ddns_record_type"
          defaultValue={node?.ddns_record_type ?? "v4"}
        >
          <option value="v4">{t("仅 IPv4 (A)")}</option>
          <option value="v6">{t("仅 IPv6 (AAAA)")}</option>
          <option value="both">{t("双栈 (A + AAAA)")}</option>
        </SelectField>
        <NumberField
          label={t("同步周期（分钟）")}
          name="ddns_interval"
          min={1}
          max={525600}
          defaultValue={node?.ddns_interval ?? 360}
        />
        <InputField
          fieldClassName="sm:col-span-2"
          label={t("备用 DDNS 更新地址（非 Cloudflare，可选）")}
          name="ddns_update_url"
          defaultValue={node?.ddns_update_url}
          placeholder="https://dyn.example.com/update?ip={ip}&domain={domain}"
        />
      </Section>
      <Section title={t("健康检查")}>
        <SwitchField
          label={t("启用健康检查")}
          name="health_enabled"
          defaultChecked={node?.health_enabled ?? true}
        />
        <p className="text-xs text-muted-foreground sm:col-span-2">
          {t("连续失败 2 次才触发同步 DoH")}
        </p>
        <NumberField
          label={t("健康检查周期（秒）")}
          name="health_interval"
          min={15}
          max={3600}
          defaultValue={node?.health_interval ?? 60}
        />
        <SelectField
          label={t("检测方式")}
          name="health_mode"
          defaultValue={
            node ? (node.health_mode === "http" ? "url" : node.health_mode) : "url"
          }
        >
          <option value="url">{t("URL 测速（推荐）")}</option>
          <option value="icmp">{t("ICMP Ping")}</option>
          <option value="tcp">{t("TCP 端口")}</option>
        </SelectField>
        <InputField
          fieldClassName="sm:col-span-2"
          label={t("测速 URL（留空使用 generate_204）")}
          name="health_url"
          defaultValue={node?.health_url}
          placeholder="https://cp.cloudflare.com/generate_204"
        />
        <NumberField
          label={t("超时（毫秒）")}
          name="health_timeout_ms"
          min={500}
          max={30000}
          defaultValue={node?.health_timeout_ms ?? 3000}
        />
      </Section>
      {node && (
        <div className="grid gap-2 border-t pt-4 sm:col-span-2">
          <p className="text-sm text-muted-foreground">
            {t("删除后无法恢复，订阅中也会立即移除该节点。")}
          </p>
          <Button
            type="button"
            variant="destructive"
            className="justify-self-start"
            onClick={() => setConfirmingDelete(true)}
          >
            {t("删除")}
          </Button>
        </div>
      )}
    </FormModal>
    {confirmingDelete && node && (
      <ConfirmDialog
        title={t("删除外部节点“{{name}}”？", { name: node.name })}
        description={t("删除后无法恢复，订阅中也会立即移除该节点。")}
        confirmLabel={t("删除")}
        onClose={() => setConfirmingDelete(false)}
        onConfirm={async () => {
          await externalNodesApi.delete(node.id)
          onDone()
        }}
      />
    )}
    </>
  )
}

function ExternalImportModal({
  source,
  groups,
  plans,
  nodeGroups,
  onClose,
  onDone,
}: {
  source: ExternalImportSource
  groups: Group[]
  plans: Plan[]
  nodeGroups: ExternalNodeGroup[]
  onClose: () => void
  onDone: () => void
}) {
  const [result, setResult] = useState<ExternalImportResult>()
  const isClash = source === "clash"
  // The API may return `errors: null` for a fully successful import (a nil Go
  // slice). Always render from a normalised, array-shaped result.
  const errors = Array.isArray(result?.errors) ? result.errors : []
  return (
    <FormModal
      title={isClash ? t("批量导入 Clash") : t("解析节点链接")}
      submitLabel={isClash ? t("导入") : t("解析并导入")}
      className="sm:max-w-2xl"
      onClose={onClose}
      onSubmit={async (values) => {
        const response = normalizeImportResult(
          await externalNodesImportApi.import({
            source,
            content: values.raw("content"),
            group_ids: values.list("group_ids").map(Number),
            plan_ids: values.list("plan_ids").map(Number),
            node_group_id: values.text("node_group_id")
              ? Number(values.text("node_group_id"))
              : null,
            show: values.checked("show"),
            health_enabled: values.checked("health_enabled"),
          })
        )
        setResult(response)
        if (response.errors.length === 0) {
          Toast.success(
            t("已导入 {{count}} 个外部节点", { count: response.imported })
          )
          onDone()
        } else {
          Toast.error(
            t("已导入 {{imported}} 个，失败 {{skipped}} 个", {
              imported: response.imported,
              skipped: response.skipped,
            })
          )
        }
      }}
    >
      <input type="hidden" name="source" value={source} />
      <SelectField label={t("节点分组")} name="node_group_id" defaultValue="">
        <option value="">{t("未分组")}</option>
        {nodeGroups.map((group) => (
          <option key={group.id} value={group.id}>
            {group.name}
          </option>
        ))}
      </SelectField>
      <TextareaField
        fieldClassName="sm:col-span-2"
        label={isClash ? t("Clash YAML") : t("节点链接（每行一个）")}
        name="content"
        className="font-mono"
        rows={isClash ? 12 : 7}
        required
        placeholder={
          isClash
            ? "proxies:\n  - name: ...\n    type: ..."
            : "vless://...\nvmess://...\ntrojan://..."
        }
      />
      <MultiSelectField
        label={t("权限组")}
        name="group_ids"
        options={groups.map(({ id, name }) => ({ value: id, label: name }))}
      />
      <MultiSelectField
        label={t("套餐")}
        name="plan_ids"
        options={plans.map(({ id, name }) => ({ value: id, label: name }))}
      />
      <SwitchField label={t("对用户显示")} name="show" defaultChecked />
      <SwitchField
        label={t("启用健康检查")}
        name="health_enabled"
        defaultChecked
      />
      <p className="text-sm text-muted-foreground sm:col-span-2">
        {t(
          "批量导入的节点使用固定凭据并默认关闭 DDNS；至少选择一个权限组或套餐后才会下发。单次最多 500 个。"
        )}
      </p>
      {result && (
        <div className="grid gap-2 rounded-lg border p-3 text-sm sm:col-span-2">
          <p>
            {t("导入结果：成功 {{imported}} 个，失败 {{skipped}} 个", {
              imported: result.imported,
              skipped: result.skipped,
            })}
          </p>
          {errors.length > 0 && (
            <ul className="list-disc break-words text-destructive ps-5">
              {errors.slice(0, 10).map((error, index) => (
                <li key={`${index}-${error}`}>{error}</li>
              ))}
              {errors.length > 10 && (
                <li>
                  {t("……以及另外 {{count}} 条错误", {
                    count: errors.length - 10,
                  })}
                </li>
              )}
            </ul>
          )}
        </div>
      )}
    </FormModal>
  )
}

function ExternalGroupsModal({
  groups,
  onClose,
  onChanged,
}: {
  groups: ExternalNodeGroup[]
  onClose: () => void
  onChanged: () => void
}) {
  const [items, setItems] = useState(groups.map((group) => ({ ...group })))
  const [name, setName] = useState("")
  const [deleting, setDeleting] = useState<ExternalNodeGroup>()
  const { pending, error, run } = useAction()

  return (
    <Modal title={t("外部节点分组")} onClose={onClose}>
      <ModalBody className="grid gap-3">
        {error && (
          <p role="alert" className="text-sm text-destructive">
            {error}
          </p>
        )}
        {items.length === 0 && (
          <p className="text-sm text-muted-foreground">{t("暂无分组")}</p>
        )}
        {items.map((group, index) => (
          <div key={group.id} className="flex flex-wrap items-end gap-2">
            <InputField
              label={t("分组名称")}
              value={group.name}
              onChange={(event) =>
                setItems((current) =>
                  current.map((item, i) =>
                    i === index ? { ...item, name: event.target.value } : item
                  )
                )
              }
              fieldClassName="min-w-48 flex-1"
              maxLength={64}
            />
            <Button
              variant="outline"
              disabled={pending}
              onClick={() =>
                void run(async () => {
                  const saved = await externalNodeGroupsApi.update(group.id, {
                    name: group.name,
                    sort: group.sort,
                  })
                  setItems((current) =>
                    current.map((item) => (item.id === saved.id ? saved : item))
                  )
                  Toast.success(t("已保存分组"))
                  onChanged()
                })
              }
            >
              {t("保存")}
            </Button>
            <Button
              variant="ghost"
              size="icon"
              aria-label={t("删除分组")}
              onClick={() => setDeleting(group)}
            >
              <Trash2 className="size-4" />
            </Button>
          </div>
        ))}
        <div className="flex flex-wrap items-end gap-2 border-t pt-3">
          <InputField
            label={t("新分组名称")}
            value={name}
            onChange={(event) => setName(event.target.value)}
            fieldClassName="min-w-48 flex-1"
            maxLength={64}
          />
          <Button
            disabled={pending || name.trim() === ""}
            onClick={() =>
              void run(async () => {
                const created = await externalNodeGroupsApi.create({
                  name: name.trim(),
                  sort: 0,
                })
                setItems((current) => [...current, created])
                setName("")
                Toast.success(t("已添加分组"))
                onChanged()
              })
            }
          >
            {t("添加分组")}
          </Button>
        </div>
        <div className="flex justify-end border-t pt-3">
          <Button variant="outline" onClick={onClose}>
            {t("关闭")}
          </Button>
        </div>
      </ModalBody>
      {deleting && (
        <ConfirmDialog
          title={t("删除分组“{{name}}”？", { name: deleting.name })}
          description={t("分组内节点会变为未分组，节点本身不会被删除。")}
          confirmLabel={t("删除")}
          onClose={() => setDeleting(undefined)}
          onConfirm={async () => {
            await externalNodeGroupsApi.delete(deleting.id)
            setItems((current) =>
              current.filter((item) => item.id !== deleting.id)
            )
            setDeleting(undefined)
            Toast.success(t("已删除分组"))
            onChanged()
          }}
        />
      )}
    </Modal>
  )
}
