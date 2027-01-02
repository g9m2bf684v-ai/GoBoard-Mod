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
import { ListFilters } from "@goboard/shared/components/list-filters"
import { PageHeader } from "@goboard/shared/components/page"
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
  Flag,
  FolderCog,
  HeartPulse,
  History,
  LoaderCircle,
  Plus,
  RefreshCw,
  Search,
  Settings as SettingsIcon,
  Trash2,
  TriangleAlert,
  Waypoints,
} from "lucide-react"
import { useEffect, useMemo, useRef, useState, type MouseEvent } from "react"

import {
  externalNodeGroupsApi,
  externalNodesApi,
  externalNodesImportApi,
  normalizeImportResult,
  type ExternalDDNSHistoryItem,
  type ExternalHealthItem,
  type ExternalHeartbeat,
  type ExternalImportInput,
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
  ExternalBulkCloudflareModal,
  ExternalBulkDDNSEnabledModal,
  ExternalBulkDDNSIntervalModal,
  ExternalBulkDoHModal,
  ExternalBulkGroupModal,
  ExternalBulkGroupsModal,
  ExternalBulkHealthIntervalModal,
  ExternalBulkHealthModeModal,
  ExternalBulkProxyModal,
  ExternalBulkRecordTypeModal,
} from "./ExternalBulkDialogs"
import { proxyPoolEntryCount } from "../proxy-pool"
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

type ExternalBulkAction =
  | "ddns_enabled"
  | "ddns_interval"
  | "ddns_record_type"
  | "health_interval"
  | "health_mode"
  | "doh"
  | "cf"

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
                    settings={settings}
                    pending={pending}
                    run={run}
                    onReload={reload}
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
  const [bulkAction, setBulkAction] = useState<ExternalBulkAction>()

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
                  label: t("启用 / 禁用 Cloudflare DDNS"),
                  disabled: pending,
                  onSelect: () => setBulkAction("ddns_enabled"),
                },
                {
                  label: t("修改同步周期（分钟）"),
                  disabled: pending,
                  onSelect: () => setBulkAction("ddns_interval"),
                },
                {
                  label: t("批量修改 IPv4/IPv6 记录类型"),
                  disabled: pending,
                  onSelect: () => setBulkAction("ddns_record_type"),
                },
                {
                  label: t("修改健康检查周期（秒）"),
                  disabled: pending,
                  onSelect: () => setBulkAction("health_interval"),
                },
                {
                  label: t("修改检测方式 URL / ICMP / TCP"),
                  disabled: pending,
                  onSelect: () => setBulkAction("health_mode"),
                },
                {
                  label: t("修改 DoH / Update URL"),
                  disabled: pending,
                  onSelect: () => setBulkAction("doh"),
                },
                {
                  label: t("修改 Cloudflare API Token / Zone ID"),
                  disabled: pending,
                  onSelect: () => setBulkAction("cf"),
                },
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
      {bulkAction && (
        <ExternalBulkMoreModal
          action={bulkAction}
          ids={selectedIDs}
          onClose={() => setBulkAction(undefined)}
          onDone={() => {
            setBulkAction(undefined)
            onReload()
          }}
        />
      )}
    </>
  )
}

function ExternalBulkMoreModal({
  action,
  ids,
  onClose,
  onDone,
}: {
  action: ExternalBulkAction
  ids: number[]
  onClose: () => void
  onDone: () => void
}) {
  switch (action) {
    case "ddns_enabled":
      return (
        <ExternalBulkDDNSEnabledModal
          ids={ids}
          onClose={onClose}
          onDone={onDone}
        />
      )
    case "ddns_interval":
      return (
        <ExternalBulkDDNSIntervalModal
          ids={ids}
          onClose={onClose}
          onDone={onDone}
        />
      )
    case "ddns_record_type":
      return (
        <ExternalBulkRecordTypeModal
          ids={ids}
          onClose={onClose}
          onDone={onDone}
        />
      )
    case "health_interval":
      return (
        <ExternalBulkHealthIntervalModal
          ids={ids}
          onClose={onClose}
          onDone={onDone}
        />
      )
    case "health_mode":
      return (
        <ExternalBulkHealthModeModal
          ids={ids}
          onClose={onClose}
          onDone={onDone}
        />
      )
    case "doh":
      return <ExternalBulkDoHModal ids={ids} onClose={onClose} onDone={onDone} />
    case "cf":
      return (
        <ExternalBulkCloudflareModal
          ids={ids}
          onClose={onClose}
          onDone={onDone}
        />
      )
  }
}

function ExternalMonitorTab({
  settings,
  pending,
  run,
  onReload,
}: {
  settings: Query<Settings & ServerInfo>
  pending: boolean
  run: (fn: () => Promise<void>) => Promise<void>
  onReload: () => void
}) {
  const healthQuery = useQuery(
    (signal) => externalNodesApi.healthList(signal),
    ""
  )
  useAutoRefresh(healthQuery, false, 15_000)
  const [filter, setFilter] = useState<MonitorFilter>("all")
  const [settingsOpen, setSettingsOpen] = useState(false)
  const [runningID, setRunningID] = useState<string>()
  const [historyNode, setHistoryNode] = useState<ExternalHealthItem>()
  const [historyItems, setHistoryItems] = useState<ExternalDDNSHistoryItem[]>(
    []
  )
  const [historyLoading, setHistoryLoading] = useState(false)
  const [historyError, setHistoryError] = useState<string>()
  const historyRequest = useRef(0)

  const allItems = healthQuery.data ?? []
  const onlineCount = allItems.filter((item) => item.status === "online").length
  const filterItems: FilterPillItem<MonitorFilter>[] = [
    { value: "all", label: t("全部"), count: allItems.length },
    {
      value: "online",
      label: t("在线"),
      count: onlineCount,
      icon: CircleCheck,
    },
    {
      value: "alert",
      label: t("异常报警"),
      count: allItems.length - onlineCount,
      icon: TriangleAlert,
    },
  ]
  const visible =
    filter === "all"
      ? allItems
      : allItems.filter((item) =>
          filter === "online"
            ? item.status === "online"
            : item.status !== "online"
        )

  function refreshAll() {
    healthQuery.reload()
    onReload()
  }

  function runAction(
    item: ExternalHealthItem,
    kind: "ddns" | "health",
    action: () => Promise<unknown>,
    message: string
  ) {
    const key = `${kind}:${item.node_id}`
    setRunningID(key)
    void run(async () => {
      await action()
      Toast.success(message)
      healthQuery.reload()
      onReload()
    }).finally(() => setRunningID(undefined))
  }

  function openHistory(item: ExternalHealthItem) {
    const request = ++historyRequest.current
    setHistoryNode(item)
    setHistoryItems([])
    setHistoryError(undefined)
    setHistoryLoading(true)
    void externalNodesApi
      .history(item.node_id)
      .then(
        (rows) => {
          if (request === historyRequest.current) setHistoryItems(rows)
        },
        (reason: unknown) => {
          if (request === historyRequest.current)
            setHistoryError(ApiError.messageOf(reason))
        }
      )
      .finally(() => {
        if (request === historyRequest.current) setHistoryLoading(false)
      })
  }

  return (
    <>
      <div className="mb-4 grid gap-3">
        <div className="flex flex-wrap items-start justify-between gap-2">
          <div className="flex min-w-0 items-start gap-1">
            <p className="min-w-0 text-sm text-muted-foreground">
              {t(
                "按节点周期（默认 15 秒）使用 URL 测速 / ICMP / TCP 探测；双栈节点同时检查 IPv4 / IPv6，任一可用即在线；连续失败 2 次才触发同步 DoH，缺少代理核心等配置错误不会换 IP。"
              )}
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
              onClick={refreshAll}
            >
              <RefreshCw
                className={healthQuery.pending ? "animate-spin" : undefined}
              />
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
        {allItems.length > 0 && (
          <FilterPills
            label={t("状态筛选")}
            value={filter}
            onChange={setFilter}
            items={filterItems}
          />
        )}
      </div>

      <QueryView query={healthQuery} loading={<ListSkeleton />}>
        {() =>
          visible.length === 0 ? (
            <div className="rounded-lg border bg-card px-4 py-10 text-center text-sm text-muted-foreground">
              {allItems.length
                ? t("当前筛选条件下暂无节点")
                : t("暂无已启用 DDNS 的外部节点")}
            </div>
          ) : (
            <div className="overflow-x-auto overscroll-x-contain [-webkit-overflow-scrolling:touch] rounded-lg border bg-card">
              <table
                className="w-full min-w-max text-xs"
                data-testid="ddns-health-table"
              >
                <caption className="sr-only">{t("DDNS 健康监控")}</caption>
                <thead>
                  <tr className="border-b border-border/70 bg-muted text-[11px] text-muted-foreground">
                    <th className="whitespace-nowrap px-3 py-2 text-left font-medium">
                      {t("节点名称")}
                    </th>
                    <th className="whitespace-nowrap px-3 py-2 text-left font-medium">
                      {t("IP:端口")}
                    </th>
                    <th className="whitespace-nowrap px-3 py-2 text-left font-medium">
                      {t("状态")}
                    </th>
                    <th className="whitespace-nowrap px-3 py-2 text-left font-medium">
                      {t("延迟")}
                    </th>
                    <th className="whitespace-nowrap px-3 py-2 text-left font-medium">
                      {t("24小时在线率")}
                    </th>
                    <th className="w-[180px] max-w-[180px] whitespace-nowrap px-3 py-2 text-left font-medium">
                      {t("心跳")}
                    </th>
                    <th className="whitespace-nowrap px-3 py-2 text-left font-medium">
                      {t("最近检查")}
                    </th>
                    <th className="whitespace-nowrap px-3 py-2 text-left font-medium">
                      {t("最近同步 DoH")}
                    </th>
                    <th className="whitespace-nowrap px-3 py-2 text-right font-medium">
                      {t("操作")}
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {visible.map((item) => {
                    const status = healthItemStatus(item)
                    const healthRunning =
                      runningID === `health:${item.node_id}`
                    const syncRunning = runningID === `ddns:${item.node_id}`
                    return (
                      <tr
                        key={item.node_id}
                        className={`border-b border-border/40 align-middle last:border-0 ${
                          item.status === "online"
                            ? "hover:bg-muted/30"
                            : item.status === "retrying"
                              ? "bg-amber-500/5"
                              : "bg-destructive/5"
                        }`}
                      >
                        <td className="align-middle px-3 py-2">
                          <div className="flex items-center gap-1.5">
                            <NodeFlag name={item.name} />
                            <span
                              className="max-w-44 truncate font-medium"
                              title={item.name}
                            >
                              {item.name}
                            </span>
                          </div>
                          <div
                            className="mt-0.5 max-w-56 truncate text-[11px] text-muted-foreground"
                            title={item.ddns_domain}
                          >
                            {item.ddns_domain || "—"}
                          </div>
                          <div className="mt-0.5 flex flex-wrap items-center gap-1">
                            <Badge tone="neutral">
                              {probeTypeLabel(item.probe_type)}
                            </Badge>
                            <Badge tone="neutral">
                              {ipModeLabel(item.ip_mode)}
                            </Badge>
                          </div>
                          {item.consecutive_failures > 0 &&
                            item.status !== "online" && (
                              <div className="mt-1 text-[11px] whitespace-nowrap text-amber-600 dark:text-amber-400">
                                {t("已连续失败 {{count}} 次", {
                                  count: item.consecutive_failures,
                                })}
                                {item.next_retry_at
                                  ? ` · ${t("下次重试")} ${formatRetryAt(
                                      item.next_retry_at
                                    )}`
                                  : ""}
                              </div>
                            )}
                          {item.status === "error" && item.last_error && (
                            <div
                              className="mt-1 max-w-64 truncate text-[11px] text-destructive"
                              title={item.last_error}
                            >
                              {item.last_error}
                            </div>
                          )}
                        </td>
                        <td className="align-middle px-3 py-2 font-mono text-[11px] whitespace-nowrap">
                          {item.ip_port || "—"}
                        </td>
                        <td className="align-middle px-3 py-2 whitespace-nowrap">
                          <span title={item.last_error || undefined}>
                            <Badge tone={status.tone}>{status.label}</Badge>
                          </span>
                        </td>
                        <td className="align-middle px-3 py-2 tabular-nums whitespace-nowrap">
                          {item.latency_ms > 0
                            ? `${item.latency_ms} ms`
                            : "—"}
                        </td>
                        <td className="align-middle px-3 py-2 tabular-nums whitespace-nowrap">
                          {typeof item.uptime_24h === "number"
                            ? `${item.uptime_24h.toFixed(1)}%`
                            : "—"}
                        </td>
                        <td className="align-middle px-3 py-2">
                          {(item.heartbeats ?? []).length === 0 ? (
                            <span className="flex h-[18px] max-w-[180px] items-center">
                              <span className="h-full w-[4px] rounded-sm bg-muted-foreground/30" />
                            </span>
                          ) : (
                            <div className="flex h-[18px] max-w-[180px] items-center gap-[2px] overflow-hidden">
                              {(item.heartbeats ?? [])
                                .slice(-24)
                                .map((beat, index) => (
                                  <span
                                    key={`${item.node_id}-${beat.checked_at}-${index}`}
                                    className={heartbeatClass(beat)}
                                    title={heartbeatTitle(beat)}
                                  />
                                ))}
                            </div>
                          )}
                        </td>
                        <td
                          className="align-middle px-3 py-2 text-muted-foreground whitespace-nowrap"
                          title={item.last_checked_at ?? undefined}
                        >
                          {formatShortDateTime(item.last_checked_at)}
                        </td>
                        <td
                          className="align-middle px-3 py-2 text-muted-foreground whitespace-nowrap"
                          title={item.last_doh_sync_at ?? undefined}
                        >
                          {formatShortDateTime(item.last_doh_sync_at)}
                        </td>
                        <td className="align-middle px-3 py-2 whitespace-nowrap">
                          <div className="flex justify-end gap-1 whitespace-nowrap">
                            <Button
                              variant="outline"
                              size="sm"
                              className="h-7 px-2 whitespace-nowrap"
                              onClick={() => openHistory(item)}
                            >
                              <History aria-hidden="true" />
                              {t("变更历史")}
                            </Button>
                            <Button
                              variant="outline"
                              size="sm"
                              className="h-7 px-2 whitespace-nowrap"
                              disabled={
                                pending ||
                                !item.health_enabled ||
                                runningID !== undefined
                              }
                              onClick={() =>
                                runAction(
                                  item,
                                  "health",
                                  () => externalNodesApi.health(item.node_id),
                                  t("健康检查完成")
                                )
                              }
                            >
                              {healthRunning ? (
                                <LoaderCircle
                                  className="animate-spin"
                                  aria-hidden="true"
                                />
                              ) : (
                                <HeartPulse aria-hidden="true" />
                              )}
                              {t("立即检测")}
                            </Button>
                            <Button
                              variant="outline"
                              size="sm"
                              className="h-7 px-2 whitespace-nowrap"
                              disabled={
                                pending ||
                                !item.ddns_enabled ||
                                runningID !== undefined
                              }
                              onClick={() =>
                                runAction(
                                  item,
                                  "ddns",
                                  () => externalNodesApi.sync(item.node_id),
                                  t("DDNS 已同步")
                                )
                              }
                            >
                              {syncRunning ? (
                                <LoaderCircle
                                  className="animate-spin"
                                  aria-hidden="true"
                                />
                              ) : (
                                <RefreshCw aria-hidden="true" />
                              )}
                              {t("立即同步 DoH")}
                            </Button>
                          </div>
                        </td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
          )
        }
      </QueryView>

      {settingsOpen && settings.data && (
        <ExternalSettingsModal
          settings={settings.data.external}
          onClose={() => setSettingsOpen(false)}
          onSaved={settings.reload}
        />
      )}
      {historyNode && (
        <Modal
          title={t("IP 变更历史")}
          className="sm:max-w-3xl"
          onClose={() => {
            historyRequest.current++
            setHistoryNode(undefined)
          }}
        >
          <ModalBody>
            <div className="min-w-0">
              <div className="mb-2 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
                <span className="max-w-full truncate font-medium text-foreground">
                  {historyNode.name}
                </span>
                {historyNode.ddns_domain && (
                  <span className="max-w-full truncate">
                    {historyNode.ddns_domain}
                  </span>
                )}
              </div>
              {historyLoading ? (
                <p className="rounded-lg border bg-card px-4 py-10 text-center text-sm text-muted-foreground">
                  {t("加载中…")}
                </p>
              ) : historyError ? (
                <p
                  role="alert"
                  className="rounded-lg border border-destructive/30 bg-destructive/5 px-4 py-8 text-center text-sm text-destructive"
                >
                  {historyError}
                </p>
              ) : historyItems.length === 0 ? (
                <p className="rounded-lg border bg-card px-4 py-10 text-center text-sm text-muted-foreground">
                  {t("暂无 IP 变更记录")}
                </p>
              ) : (
                <div className="overflow-x-auto overscroll-x-contain [-webkit-overflow-scrolling:touch] rounded-lg border bg-card">
                  <table className="w-full min-w-max text-xs">
                    <thead>
                      <tr className="border-b border-border/70 bg-muted text-[11px] text-muted-foreground">
                        <th className="whitespace-nowrap px-3 py-2 text-left font-medium">
                          {t("变更时间")}
                        </th>
                        <th className="whitespace-nowrap px-3 py-2 text-left font-medium">
                          {t("记录类型")}
                        </th>
                        <th className="whitespace-nowrap px-3 py-2 text-left font-medium">
                          {t("旧 IP")}
                        </th>
                        <th className="whitespace-nowrap px-3 py-2 text-left font-medium">
                          {t("新 IP")}
                        </th>
                        <th className="whitespace-nowrap px-3 py-2 text-left font-medium">
                          {t("触发方式")}
                        </th>
                      </tr>
                    </thead>
                    <tbody>
                      {historyItems.map((row) => (
                        <tr
                          key={row.id}
                          className="border-b border-border/40 align-middle last:border-0 hover:bg-muted/30"
                        >
                          <td className="align-middle px-3 py-2 tabular-nums whitespace-nowrap">
                            {formatRetryAt(row.changed_at)}
                          </td>
                          <td className="align-middle px-3 py-2 whitespace-nowrap">
                            <Badge tone={row.record_type === "AAAA" ? "primary" : "neutral"}>
                              {row.record_type || "A"}
                            </Badge>
                          </td>
                          <td className="align-middle px-3 py-2 font-mono whitespace-nowrap">
                            {row.old_ip || "—"}
                          </td>
                          <td className="align-middle px-3 py-2 font-mono font-medium whitespace-nowrap">
                            {row.new_ip || "—"}
                          </td>
                          <td className="align-middle px-3 py-2 whitespace-nowrap">
                            <span className="text-xs">
                              {triggerLabel(row.trigger_source)}
                            </span>
                            {row.port > 0 && (
                              <span className="ml-1 font-mono text-[10px] text-muted-foreground">
                                :{row.port}
                              </span>
                            )}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          </ModalBody>
        </Modal>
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
        min={15}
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
      <p className="text-xs text-muted-foreground sm:col-span-2">
        {t("健康检查不会快于后台扫描周期，最小 15 秒。")}
      </p>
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

const nodeFlagRules: [RegExp, string][] = [
  [/\b(hong\s*kong|hongkong|hkg|hk)\b|香港/i, "🇭🇰"],
  [/\b(taiwan|taipei|tpe)\b|台湾|台灣/i, "🇹🇼"],
  [/\b(japan|tokyo|osaka|nrt)\b|日本/i, "🇯🇵"],
  [/\b(singapore|singapore|sin)\b|新加坡|狮城/i, "🇸🇬"],
  [/\b(korea|seoul|icn)\b|韩国|韓國/i, "🇰🇷"],
  [/\b(united states|usa|los angeles|new york|seattle|sanjose|sfo|us)\b|美国|美國/i, "🇺🇸"],
  [/\b(united kingdom|uk|london|lhr)\b|英国|英國/i, "🇬🇧"],
  [/\b(germany|frankfurt|fra)\b|德国|德國/i, "🇩🇪"],
  [/\b(netherlands|amsterdam|ams)\b|荷兰|荷蘭/i, "🇳🇱"],
  [/\b(france|paris|cdg)\b|法国|法國/i, "🇫🇷"],
  [/\b(canada|toronto|yyz)\b|加拿大/i, "🇨🇦"],
  [/\b(australia|sydney|syd)\b|澳大利亚|澳洲/i, "🇦🇺"],
  [/\b(india|mumbai|bom)\b|印度/i, "🇮🇳"],
  [/\b(russia|moscow|mow)\b|俄罗斯|俄羅斯/i, "🇷🇺"],
  [/\b(vietnam|hanoi|han)\b|越南/i, "🇻🇳"],
  [/\b(brazil|sao paulo|gru)\b|巴西/i, "🇧🇷"],
  [/\b(turkey|istanbul|ist)\b|土耳其/i, "🇹🇷"],
  [/\b(uae|dubai|dxb)\b|阿联酋/i, "🇦🇪"],
]

function NodeFlag({ name }: { name: string }) {
  const flag = nodeFlagRules.find(([pattern]) => pattern.test(name))?.[1]
  if (flag) {
    return (
      <span className="shrink-0 text-base leading-none" aria-hidden="true">
        {flag}
      </span>
    )
  }
  return (
    <span
      className="inline-flex size-5 shrink-0 items-center justify-center rounded bg-muted text-muted-foreground"
      aria-hidden="true"
    >
      <Flag className="size-3" />
    </span>
  )
}

function probeTypeLabel(type: string) {
  switch (type) {
    case "url":
      return "URL"
    case "tcp":
      return "TCP"
    case "icmp":
      return "ICMP"
    default:
      return type.toUpperCase()
  }
}

function ipModeLabel(type: string) {
  switch (type) {
    case "v4":
      return "IPv4"
    case "v6":
      return "IPv6"
    case "both":
      return "Dual"
    default:
      return type.toUpperCase()
  }
}

function healthItemStatus(item: ExternalHealthItem) {
  if (item.status === "online")
    return { tone: "good" as const, label: t("在线") }
  if (item.status === "retrying")
    return { tone: "warning" as const, label: t("重试中") }
  return { tone: "danger" as const, label: t("异常") }
}

function healthStateLabel(state: string, ok: boolean) {
  switch (state) {
    case "online":
      return t("在线")
    case "retrying":
      return t("重试中")
    case "alert":
      return t("异常")
    case "config_error":
      return t("配置异常")
    default:
      return ok ? t("在线") : t("异常")
  }
}

function formatRetryAt(iso: string): string {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return "—"
  const pad = (value: number) => String(value).padStart(2, "0")
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}

function formatShortDateTime(iso: string | null | undefined): string {
  if (!iso) return "—"
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return "—"
  const pad = (value: number) => String(value).padStart(2, "0")
  return `${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}

function heartbeatClass(beat: ExternalHeartbeat) {
  if (beat.ok) return "h-full w-[4px] shrink-0 rounded-sm bg-emerald-500"
  if (beat.status === "config_error")
    return "h-full w-[4px] shrink-0 rounded-sm bg-slate-400"
  return "h-full w-[4px] shrink-0 rounded-sm bg-rose-500"
}

function heartbeatTitle(beat: ExternalHeartbeat) {
  const latency = beat.latency_ms > 0 ? ` · ${beat.latency_ms} ms` : ""
  const error = beat.error ? ` · ${beat.error}` : ""
  return `${formatRetryAt(beat.checked_at)} · ${healthStateLabel(beat.status, beat.ok)}${latency}${error}`
}

function triggerLabel(source: string) {
  switch (source) {
    case "manual":
      return t("手动同步")
    case "auto_health":
      return t("掉线自动切换")
    case "schedule":
      return t("定时同步")
    default:
      return t("未知来源")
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

interface ExternalDDNSStatus {
  ipv4: string
  ipv6: string
  lastSyncAt: string | null
  lastCheckAt: string | null
  latency: number
  lastError: string
}

function externalStatusFromNode(node?: ExternalNode): ExternalDDNSStatus {
  return {
    ipv4: node?.ddns_last_ip ?? "",
    ipv6: node?.ddns_last_ipv6 ?? "",
    lastSyncAt: node?.ddns_last_sync_at ?? null,
    lastCheckAt: node?.health_last_check_at ?? null,
    latency: node?.health_last_latency_ms ?? 0,
    lastError: node?.ddns_last_error ?? "",
  }
}

function formatExternalStatusTime(value: string | null | undefined): string {
  if (!value) return "—"
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return "—"
  const pad = (value: number) => String(value).padStart(2, "0")
  return `${date.getFullYear()}/${pad(date.getMonth() + 1)}/${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`
}

function asStringField(value: unknown): string {
  return typeof value === "string" ? value : ""
}

const externalStreamProtocols = new Set(["vless", "vmess", "trojan"])
const externalTLSProtocols = new Set(["vless", "vmess", "trojan", "anytls", "socks"])
const externalTransportProtocols = new Set(["naive", "mieru"])
const externalUUIDProtocols = new Set(["vless", "vmess", "tuic"])
const externalUsernameProtocols = new Set(["naive", "mieru", "socks"])
const externalPasswordProtocols = new Set([
  "trojan",
  "shadowsocks",
  "hysteria",
  "hysteria1",
  "tuic",
  "anytls",
  "naive",
  "mieru",
  "ssr",
  "socks",
])
const externalSNIProtocols = new Set([
  "vless",
  "vmess",
  "trojan",
  "hysteria",
  "hysteria1",
  "tuic",
  "naive",
  "anytls",
  "mieru",
  "socks",
])

function externalUsesStream(protocol: string) {
  return externalStreamProtocols.has(protocol)
}
function externalUsesTLSField(protocol: string) {
  return externalTLSProtocols.has(protocol)
}
function externalUsesTransport(protocol: string) {
  return externalTransportProtocols.has(protocol)
}
function externalUsesUUID(protocol: string) {
  return externalUUIDProtocols.has(protocol)
}
function externalUsesUsername(protocol: string) {
  return externalUsernameProtocols.has(protocol)
}
function externalUsesPassword(protocol: string) {
  return externalPasswordProtocols.has(protocol)
}
function externalUsesSNI(protocol: string) {
  return externalSNIProtocols.has(protocol)
}
function externalUsesHostHeader(protocol: string, stream: string) {
  return externalUsesStream(protocol) && ["ws", "http", "h2"].includes(stream)
}
function externalUsesPath(protocol: string, stream: string) {
  return externalUsesStream(protocol) && ["ws", "http", "h2"].includes(stream)
}
function externalUsesGRPC(protocol: string, stream: string) {
  return externalUsesStream(protocol) && stream === "grpc"
}
function externalUsesReality(protocol: string, tls: string) {
  return externalUsesTLSField(protocol) && tls === "reality"
}
function externalUsesFlow(protocol: string) {
  return protocol === "vless"
}
function externalUsesCipher(protocol: string) {
  return protocol === "shadowsocks"
}

function PlanPickerField({
  plans,
  defaultValues,
}: {
  plans: Plan[]
  defaultValues: number[]
}) {
  const [selected, setSelected] = useState<Set<number>>(
    () => new Set(defaultValues)
  )
  function toggle(id: number, checked: boolean) {
    setSelected((current) => {
      const next = new Set(current)
      if (checked) next.add(id)
      else next.delete(id)
      return next
    })
  }
  function selectByGroup(event: MouseEvent<HTMLButtonElement>) {
    const form = event.currentTarget.form
    if (!form) return
    const groups = new Set(
      Array.from(
        form.querySelectorAll<HTMLInputElement>(
          'input[name="group_ids"]:checked'
        )
      ).map((input) => Number(input.value))
    )
    if (groups.size === 0) {
      Toast.error(t("请先选择权限组"))
      return
    }
    const matching = plans
      .filter((plan) => groups.has(plan.group_id))
      .map((plan) => plan.id)
    setSelected((current) => new Set([...current, ...matching]))
  }
  return (
    <fieldset className="min-w-0 sm:col-span-2">
      <legend className="sr-only">{t("订阅计划（可选）")}</legend>
      <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
        <span className="text-sm font-medium">{t("订阅计划（可选）")}</span>
        <div className="flex flex-wrap items-center gap-2 text-xs">
          <button
            type="button"
            className="text-primary hover:underline"
            onClick={() =>
              setSelected(new Set(plans.map((plan) => plan.id)))
            }
          >
            {t("全选")}
          </button>
          <button
            type="button"
            className="text-primary hover:underline"
            onClick={() => setSelected(new Set())}
          >
            {t("清空")}
          </button>
          <button
            type="button"
            className="text-primary hover:underline"
            onClick={selectByGroup}
          >
            {t("按权限组全选")}
          </button>
          {selected.size > 0 && (
            <span className="text-muted-foreground">
              {t("已选 {{count}}", { count: selected.size })}
            </span>
          )}
        </div>
      </div>
      <div className="grid max-h-56 overflow-y-auto overscroll-contain rounded-lg border border-input px-3">
        {plans.length === 0 && (
          <p className="py-3 text-sm text-muted-foreground">{t("暂无选项")}</p>
        )}
        {plans.map((plan) => (
          <CheckboxField
            key={plan.id}
            label={
              plan.group_name
                ? `${plan.name} · ${plan.group_name}`
                : plan.name
            }
            name="plan_ids"
            value={plan.id}
            checked={selected.has(plan.id)}
            onChange={(event) => toggle(plan.id, event.target.checked)}
          />
        ))}
      </div>
    </fieldset>
  )
}

function DDNSStatusItem({
  label,
  value,
  mono,
}: {
  label: string
  value: string
  mono?: boolean
}) {
  return (
    <div className="min-w-0 rounded-md border bg-background px-2.5 py-2">
      <div className="text-[11px] text-muted-foreground">{label}</div>
      <div
        className={`mt-0.5 text-sm${mono ? " font-mono break-all" : ""}`}
      >
        {value}
      </div>
    </div>
  )
}

function DDNSStatusSection({
  status,
  syncing,
  canSync,
  onSync,
}: {
  status: ExternalDDNSStatus
  syncing: boolean
  canSync: boolean
  onSync: () => void
}) {
  return (
    <Section title={t("DDNS 状态")}>
      <div className="grid gap-3 rounded-lg border bg-muted/20 p-3 sm:col-span-2">
        <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
          <DDNSStatusItem label={t("当前 IPv4")} value={status.ipv4 || "—"} mono />
          <DDNSStatusItem label={t("当前 IPv6")} value={status.ipv6 || "—"} mono />
          <DDNSStatusItem
            label={t("上次同步时间")}
            value={formatExternalStatusTime(status.lastSyncAt)}
          />
          <DDNSStatusItem
            label={t("最近检查")}
            value={formatExternalStatusTime(status.lastCheckAt)}
          />
          <DDNSStatusItem
            label={t("检测延迟")}
            value={status.latency > 0 ? `${status.latency} ms` : "—"}
          />
        </div>
        {status.lastError && (
          <p className="rounded border border-destructive/30 bg-destructive/5 px-2 py-1.5 text-xs break-words text-destructive">
            {status.lastError}
          </p>
        )}
        <div className="flex flex-wrap items-center gap-2">
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={syncing || !canSync}
            onClick={onSync}
          >
            {syncing ? (
              <LoaderCircle className="size-4 animate-spin" />
            ) : (
              <RefreshCw className="size-4" />
            )}
            {t("立即同步 DoH")}
          </Button>
          <p className="text-[11px] leading-relaxed text-muted-foreground">
            {t("以上操作使用已保存的配置；修改代理地址后请先保存。")}
          </p>
        </div>
      </div>
    </Section>
  )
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
  const [proxyText, setProxyText] = useState(() => node?.proxy_url ?? "")
  const [protocol, setProtocol] = useState(node?.protocol ?? "vless")
  const [config, setConfig] = useState<Record<string, unknown>>(
    () => ({ ...(node?.config ?? {}) })
  )
  const [client, setClient] = useState<Record<string, unknown>>(
    () => ({ ...(node?.client ?? {}) })
  )
  const [ddnsStatus, setDDNSStatus] = useState<ExternalDDNSStatus>(() =>
    externalStatusFromNode(node)
  )
  const [testingProxy, setTestingProxy] = useState(false)
  const [proxyTest, setProxyTest] = useState<ProxyTestResult>()
  const [syncingDoh, setSyncingDoh] = useState(false)
  const [confirmingDelete, setConfirmingDelete] = useState(false)

  const streamType = asStringField(config.stream_type) || "tcp"
  const tlsType = asStringField(config.tls_type) || "none"
  const transport = asStringField(config.transport) || "TCP"

  function setConfigField(key: string, value: unknown) {
    setConfig((current) => ({ ...current, [key]: value }))
  }
  function setClientField(key: string, value: unknown) {
    setClient((current) => ({ ...current, [key]: value }))
  }
  function changeProtocol(next: string) {
    setProtocol(next)
    setConfig((current) => {
      const nextConfig = { ...current }
      if (externalUsesStream(next)) {
        if (!asStringField(nextConfig.stream_type)) {
          nextConfig.stream_type = "tcp"
        }
      } else {
        delete nextConfig.stream_type
      }
      if (externalUsesTLSField(next)) {
        if (!asStringField(nextConfig.tls_type)) {
          nextConfig.tls_type = "none"
        }
      } else {
        delete nextConfig.tls_type
      }
      if (externalUsesTransport(next)) {
        if (!asStringField(nextConfig.transport)) {
          nextConfig.transport = "TCP"
        }
      } else {
        delete nextConfig.transport
      }
      return nextConfig
    })
  }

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

  async function syncDDNSNow() {
    if (!node || syncingDoh) return
    setSyncingDoh(true)
    let syncError: unknown
    try {
      await externalNodesApi.sync(node.id)
    } catch (error) {
      syncError = error
    }
    try {
      const updated = await externalNodesApi.get(node.id)
      setDDNSStatus(externalStatusFromNode(updated))
    } catch {
      // 节点可能已被删除；保留同步错误作为主要反馈
    }
    if (syncError) Toast.error(ApiError.messageOf(syncError))
    else Toast.success(t("DDNS 已同步"))
    setSyncingDoh(false)
  }

  return (
    <>
      <FormModal
      title={node ? t("编辑外部节点") : t("新建外部节点")}
      className="sm:max-w-2xl"
      onClose={onClose}
      onSubmit={async (values) => {
        const advancedConfig = parseObject(
          values.raw("config_json"),
          t("节点配置")
        )
        const advancedClient = parseObject(
          values.raw("client_json"),
          t("客户端配置")
        )
        const nextConfig: Record<string, unknown> = { ...advancedConfig }
        const nextClient: Record<string, unknown> = { ...advancedClient }
        if (externalUsesStream(protocol)) {
          nextConfig.stream_type = streamType
          if (externalUsesHostHeader(protocol, streamType)) {
            nextClient.host = asStringField(client.host)
          }
          if (externalUsesPath(protocol, streamType)) {
            nextConfig.path = asStringField(config.path)
          }
          if (externalUsesGRPC(protocol, streamType)) {
            nextConfig.service_name = asStringField(config.service_name)
          }
          if (externalUsesFlow(protocol)) {
            nextConfig.flow = asStringField(config.flow)
          }
        } else if (externalUsesTransport(protocol)) {
          nextConfig.transport = transport
        }
        if (externalUsesTLSField(protocol)) {
          nextConfig.tls_type = tlsType
        }
        if (externalUsesCipher(protocol)) {
          nextConfig.cipher = asStringField(config.cipher)
        }
        if (externalUsesUUID(protocol)) {
          nextClient.fixed_uuid = asStringField(client.fixed_uuid)
        }
        if (externalUsesPassword(protocol)) {
          nextClient.fixed_password = asStringField(client.fixed_password)
        }
        if (externalUsesUsername(protocol)) {
          nextClient.fixed_username = asStringField(client.fixed_username)
        }
        if (externalUsesSNI(protocol)) {
          nextClient.sni = asStringField(client.sni)
        }
        if (externalUsesReality(protocol, tlsType)) {
          nextClient.reality_public_key = asStringField(
            client.reality_public_key
          )
          nextClient.reality_short_id = asStringField(client.reality_short_id)
        } else if (externalUsesTLSField(protocol)) {
          nextClient.reality_public_key = ""
          nextClient.reality_short_id = ""
        }

        const nodeGroup = values.text("node_group_id")
        const input: ExternalNodeInput = {
          name: values.text("name"),
          group_ids: values.list("group_ids").map(Number),
          plan_ids: values.list("plan_ids").map(Number),
          show: values.checked("show"),
          node_group_id: nodeGroup === "" ? null : Number(nodeGroup),
          sort: values.number("sort"),
          allow_private: values.checked("allow_private"),
          protocol,
          host: values.text("host"),
          port: values.number("port"),
          config: nextConfig,
          client: nextClient,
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
        label={t("节点名称")}
        name="name"
        defaultValue={node?.name}
        maxLength={255}
        required
      />
      <SelectField
        label={t("协议")}
        name="protocol"
        value={protocol}
        onChange={(event) => changeProtocol(event.target.value)}
        required
      >
        {Object.entries(protocolNames).map(([value, label]) => (
          <option key={value} value={value}>
            {label}
          </option>
        ))}
      </SelectField>
      <InputField
        label={t("地址")}
        name="host"
        defaultValue={node?.host}
        autoCapitalize="none"
        required
      />
      <NumberField
        label={t("端口")}
        name="port"
        min={1}
        max={65535}
        defaultValue={node?.port ?? 443}
        required
      />

      <Section title={t("Cloudflare DDNS")}>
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
          <TextareaField
            label={t("代理地址 (SOCKS5 / HTTP / 节点链接)")}
            name="proxy_url"
            rows={4}
            className="font-mono text-xs"
            value={proxyText}
            onChange={(event) => {
              setProxyText(event.target.value)
              setProxyTest(undefined)
            }}
            placeholder={"socks5://user:pass@host:1080\nhttps://sub.example.com/sub?token=..."}
            autoCapitalize="none"
            spellCheck={false}
          />
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-xs text-muted-foreground">
              {t("{{count}} 个代理条目", {
                count: proxyPoolEntryCount(proxyText),
              })}
            </span>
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
          <p className="text-xs break-words text-muted-foreground">
            {t("每行一个节点链接或一个订阅链接。")}
          </p>
          <p className="text-xs break-words text-muted-foreground">
            {t(
              "支持 socks5://、socks5h://、http://、https://、vless://、vmess://、ss://、trojan://、hysteria2://、hy2://、tuic://、anytls://、naive+https://、mierus:// 等节点链接，以及返回 Clash YAML / base64 节点列表的订阅链接。节点链接需要服务器安装 mihomo 或 sing-box。"
            )}
          </p>
          <p className="text-xs break-words text-muted-foreground">
            {t(
              "每次更新 DDNS 会自动轮换到下一个可用代理，并在节点失败时自动故障转移。"
            )}
          </p>
          {proxyTest && (
            <div
              role="status"
              className="grid min-w-0 gap-2 rounded-lg border p-2"
            >
              <div className="flex flex-wrap items-center gap-2">
                <Badge tone={proxyTest.ok ? "good" : "danger"}>
                  {(proxyTest.total ?? 0) > 0
                    ? t("可用 {{healthy}} / {{total}}", {
                        healthy: proxyTest.healthy ?? 0,
                        total: proxyTest.total ?? 0,
                      })
                    : proxyTest.ok
                      ? t("成功")
                      : t("失败")}
                </Badge>
                {(proxyTest.ok || proxyTest.latency_ms > 0) && (
                  <span className="text-xs text-muted-foreground">
                    · {proxyTest.latency_ms} ms
                  </span>
                )}
              </div>
              {(proxyTest.total ?? 0) > 0 && (
                <p className="text-xs break-words text-muted-foreground">
                  {t("DNS 失败 {{count}}", {
                    count: proxyTest.dns_failed ?? 0,
                  })}
                  {" · "}
                  {t("超时 {{count}}", { count: proxyTest.timed_out ?? 0 })}
                </p>
              )}
              {proxyTest.active_label && (
                <p className="font-mono text-xs break-all text-muted-foreground">
                  {proxyTest.active_label}
                </p>
              )}
              {proxyTest.ok && proxyTest.ip && (
                <p className="text-xs break-all text-muted-foreground">
                  IP: {proxyTest.ip}
                </p>
              )}
              {!proxyTest.ok && proxyTest.error && (
                <p className="text-xs wrap-anywhere text-destructive">
                  {proxyTest.error}
                </p>
              )}
              {(proxyTest.details?.length ?? 0) > 0 && (
                <details className="min-w-0 text-xs">
                  <summary className="cursor-pointer text-muted-foreground">
                    {t("查看 {{count}} 个节点详情", {
                      count: proxyTest.details?.length ?? 0,
                    })}
                  </summary>
                  <ul className="mt-2 grid gap-1">
                    {proxyTest.details?.map((detail, index) => (
                      <li
                        key={`${detail.label}-${index}`}
                        className="grid min-w-0 gap-1 rounded border bg-muted/40 p-2"
                      >
                        <div className="flex flex-wrap items-center gap-2">
                          <Badge tone={detail.ok ? "good" : "danger"}>
                            {detail.ok ? t("成功") : t("失败")}
                          </Badge>
                          {(detail.ok || detail.latency_ms > 0) && (
                            <span className="text-muted-foreground">
                              {detail.latency_ms} ms
                            </span>
                          )}
                        </div>
                        <span className="font-mono break-all">
                          {detail.label}
                        </span>
                        <span className="break-all text-muted-foreground">
                          {t("来源：{{source}}", {
                            source:
                              detail.source === "direct"
                                ? t("直连")
                                : detail.source,
                          })}
                        </span>
                        {detail.error && (
                          <span className="wrap-anywhere text-destructive">
                            {detail.error}
                          </span>
                        )}
                      </li>
                    ))}
                  </ul>
                </details>
              )}
            </div>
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
        {node?.cf_api_token_set && (
          <>
            <CheckboxField
              fieldClassName="sm:col-span-2"
              label={t("清除已保存的 Cloudflare API Token")}
              name="cf_api_token_clear"
            />
            <p className="text-xs text-muted-foreground sm:col-span-2">
              {t(
                "仅在勾选时删除已保存的 Token；不勾选且留空会保留原 Token。"
              )}
            </p>
          </>
        )}
        <InputField
          label={t("Cloudflare Zone ID (可选)")}
          name="cf_zone_id"
          defaultValue={node?.cf_zone_id}
          placeholder={t("自动")}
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
          defaultValue={node?.health_interval ?? 15}
        />
        <p className="text-xs text-muted-foreground sm:col-span-2">
          {t("健康检查不会快于后台扫描周期，最小 15 秒。")}
        </p>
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
          placeholder="http://cp.cloudflare.com/generate_204"
        />
        <p className="text-xs text-muted-foreground sm:col-span-2">
          {t(
            "URL 测速会启动 sing-box / mihomo，经节点自身转发 HTTP 请求；缺少代理核心时只报配置异常，不会更换 IP。"
          )}
        </p>
        <NumberField
          label={t("超时（毫秒）")}
          name="health_timeout_ms"
          min={500}
          max={30000}
          defaultValue={node?.health_timeout_ms ?? 3000}
        />
      </Section>

      {node && (
        <DDNSStatusSection
          status={ddnsStatus}
          syncing={syncingDoh}
          canSync={node.ddns_enabled}
          onSync={() => void syncDDNSNow()}
        />
      )}

      <Section title={t("协议配置")}>
        {externalUsesUUID(protocol) && (
          <InputField
            label={t("UUID")}
            value={asStringField(client.fixed_uuid)}
            onChange={(event) => setClientField("fixed_uuid", event.target.value)}
            autoCapitalize="none"
            spellCheck={false}
            required
          />
        )}
        {externalUsesUsername(protocol) && (
          <InputField
            label={t("用户名")}
            value={asStringField(client.fixed_username)}
            onChange={(event) =>
              setClientField("fixed_username", event.target.value)
            }
            autoCapitalize="none"
            spellCheck={false}
            required
          />
        )}
        {externalUsesPassword(protocol) && (
          <InputField
            label={t("密码")}
            value={asStringField(client.fixed_password)}
            onChange={(event) =>
              setClientField("fixed_password", event.target.value)
            }
            autoCapitalize="none"
            spellCheck={false}
            required={protocol !== "tuic"}
          />
        )}
        {externalUsesStream(protocol) && (
          <SelectField
            label={t("传输方式")}
            value={streamType}
            onChange={(event) => setConfigField("stream_type", event.target.value)}
          >
            <option value="tcp">TCP</option>
            <option value="ws">WS</option>
            <option value="grpc">gRPC</option>
            <option value="http">HTTPUpgrade (http)</option>
            <option value="h2">HTTP/2 (h2)</option>
            <option value="xhttp">XHTTP</option>
          </SelectField>
        )}
        {externalUsesTransport(protocol) && (
          <SelectField
            label={t("传输方式")}
            value={transport}
            onChange={(event) => setConfigField("transport", event.target.value)}
          >
            <option value="TCP">TCP</option>
            <option value="UDP">UDP</option>
          </SelectField>
        )}
        {externalUsesTLSField(protocol) && (
          <SelectField
            label={t("TLS")}
            value={tlsType}
            onChange={(event) => setConfigField("tls_type", event.target.value)}
          >
            <option value="none">{t("无")}</option>
            <option value="tls">TLS</option>
            <option value="reality">Reality</option>
          </SelectField>
        )}
        {externalUsesSNI(protocol) && (
          <InputField
            label={t("SNI / server_name")}
            value={asStringField(client.sni)}
            onChange={(event) => setClientField("sni", event.target.value)}
            autoCapitalize="none"
            spellCheck={false}
          />
        )}
        {externalUsesHostHeader(protocol, streamType) && (
          <InputField
            label={t("Host 头")}
            value={asStringField(client.host)}
            onChange={(event) => setClientField("host", event.target.value)}
            autoCapitalize="none"
            spellCheck={false}
          />
        )}
        {externalUsesPath(protocol, streamType) && (
          <InputField
            label={t("Path")}
            value={asStringField(config.path)}
            onChange={(event) => setConfigField("path", event.target.value)}
            placeholder="/"
            autoCapitalize="none"
            spellCheck={false}
          />
        )}
        {externalUsesGRPC(protocol, streamType) && (
          <InputField
            label={t("gRPC serviceName")}
            value={asStringField(config.service_name)}
            onChange={(event) =>
              setConfigField("service_name", event.target.value)
            }
            autoCapitalize="none"
            spellCheck={false}
          />
        )}
        {externalUsesReality(protocol, tlsType) && (
          <>
            <InputField
              label={t("Reality 公钥")}
              value={asStringField(client.reality_public_key)}
              onChange={(event) =>
                setClientField("reality_public_key", event.target.value)
              }
              autoCapitalize="none"
              spellCheck={false}
            />
            <InputField
              label={t("Reality short_id")}
              value={asStringField(client.reality_short_id)}
              onChange={(event) =>
                setClientField("reality_short_id", event.target.value)
              }
              autoCapitalize="none"
              spellCheck={false}
            />
          </>
        )}
        {externalUsesFlow(protocol) && (
          <InputField
            label={t("Flow")}
            value={asStringField(config.flow)}
            onChange={(event) => setConfigField("flow", event.target.value)}
            placeholder="xtls-rprx-vision"
            autoCapitalize="none"
            spellCheck={false}
          />
        )}
        {externalUsesCipher(protocol) && (
          <InputField
            label={t("加密方式")}
            value={asStringField(config.cipher)}
            onChange={(event) => setConfigField("cipher", event.target.value)}
            autoCapitalize="none"
            spellCheck={false}
          />
        )}
      </Section>

      <Section title={t("分组与显示")}>
        <SelectField
          label={t("管理分组")}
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
          label={t("显示")}
          name="show"
          defaultChecked={node?.show ?? true}
        />
        <PlanPickerField plans={plans} defaultValues={node?.plan_ids ?? []} />
        <MultiSelectField
          fieldClassName="sm:col-span-2"
          label={t("权限组")}
          name="group_ids"
          options={groups.map(({ id, name }) => ({ value: id, label: name }))}
          defaultValues={node?.group_ids ?? []}
        />
        <p className="text-sm text-muted-foreground sm:col-span-2">
          {t("至少选择一个权限组或套餐，否则该节点不会下发到任何用户。")}
        </p>
      </Section>

      <details className="grid gap-4 border-t pt-6 sm:col-span-2">
        <summary className="cursor-pointer text-sm font-medium">
          {t("高级设置")}
        </summary>
        <div className="mt-4 grid gap-4 sm:grid-cols-2">
          <NumberField
            label={t("排序")}
            name="sort"
            defaultValue={node?.sort ?? 0}
          />
          <SwitchField
            label={t("允许内网地址（仅限可信节点/测试）")}
            name="allow_private"
            defaultChecked={node?.allow_private ?? false}
          />
          <InputField
            fieldClassName="sm:col-span-2"
            label={t("备用 DDNS 更新地址（非 Cloudflare，可选）")}
            name="ddns_update_url"
            defaultValue={node?.ddns_update_url}
            placeholder="https://dyn.example.com/update?ip={ip}&domain={domain}"
          />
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
          <p className="text-xs text-muted-foreground sm:col-span-2">
            {t("高级 JSON 仅用于额外字段；上方字段优先")}
          </p>
        </div>
      </details>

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
  const [ddnsEnabled, setDdnsEnabled] = useState(false)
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
            allow_private: values.checked("allow_private"),
            proxy_dns_url: values.text("proxy_dns_url"),
            proxy_url: values.text("proxy_url"),
            doh_conf_url: values.text("doh_conf_url"),
            ddns_enabled: values.checked("ddns_enabled"),
            cf_api_token: values.raw("cf_api_token"),
            cf_zone_id: values.text("cf_zone_id"),
            ddns_domain_suffix: values.text("ddns_domain_suffix"),
            ddns_record_type: (values.text("ddns_record_type") ||
              "v4") as ExternalImportInput["ddns_record_type"],
            ddns_interval: values.number("ddns_interval"),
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
      <InputField
        fieldClassName="sm:col-span-2"
        label={t("Proxy DNS (DoH)")}
        name="proxy_dns_url"
        autoCapitalize="none"
        spellCheck={false}
        placeholder={t(
          "留空则使用默认 DNS（例如：https://1.2.3.4:443/dns-query）"
        )}
      />
      <div className="rounded-lg border bg-muted/20 p-3 sm:col-span-2">
        <div className="flex items-start justify-between gap-3">
          <div className="min-w-0">
            <div className="text-sm font-medium">
              {t("启用 Cloudflare DDNS")}
            </div>
            <p className="mt-1 text-xs leading-relaxed text-muted-foreground">
              {t(
                "后台任务会通过代理地址自动获取 DoH 并按周期同步 A 记录（仅 DNS）。客户端拉取订阅时仅使用 DDNS 域名作为 server/host，不会发起外部请求。"
              )}
            </p>
          </div>
          <SwitchField
            label=""
            name="ddns_enabled"
            aria-label={t("启用 Cloudflare DDNS")}
            checked={ddnsEnabled}
            onChange={(event) => setDdnsEnabled(event.target.checked)}
          />
        </div>
        {ddnsEnabled && (
          <div className="mt-4 grid gap-3 sm:grid-cols-2">
            <SecretField
              fieldClassName="sm:col-span-2"
              label={t("Cloudflare API Token")}
              name="cf_api_token"
              placeholder="cf_..."
              required
            />
            <InputField
              label={t("Cloudflare Zone ID (可选)")}
              name="cf_zone_id"
              placeholder={t("自动")}
              autoCapitalize="none"
            />
            <SelectField
              label={t("DDNS 记录类型")}
              name="ddns_record_type"
              defaultValue="v4"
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
              defaultValue={360}
            />
            <div className="grid gap-1 sm:col-span-2">
              <InputField
                label={t("DDNS 主域名 / 后缀")}
                name="ddns_domain_suffix"
                placeholder="example.com"
                autoCapitalize="none"
                required
              />
              <p className="text-xs text-muted-foreground">
                {t(
                  "填写后按“源域名第一段.后缀”为每个节点生成 DDNS 域名，重名时自动追加序号。"
                )}
              </p>
            </div>
            <InputField
              fieldClassName="sm:col-span-2"
              label={t("自动获取 DoH 的 .conf 链接 (可选)")}
              name="doh_conf_url"
              placeholder="https://example.com/dns.conf"
              autoCapitalize="none"
              spellCheck={false}
            />
            <TextareaField
              fieldClassName="sm:col-span-2"
              label={t("代理地址 (SOCKS5 / HTTP / 节点链接)")}
              name="proxy_url"
              rows={3}
              className="font-mono text-xs"
              placeholder={"socks5://user:pass@host:1080\nhttps://sub.example.com/sub?token=..."}
              autoCapitalize="none"
              spellCheck={false}
            />
          </div>
        )}
      </div>
      <SwitchField label={t("对用户显示")} name="show" defaultChecked />
      <SwitchField
        label={t("启用健康检查")}
        name="health_enabled"
        defaultChecked
      />
      <SwitchField
        label={t("允许内网地址（仅限可信节点/测试）")}
        name="allow_private"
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
