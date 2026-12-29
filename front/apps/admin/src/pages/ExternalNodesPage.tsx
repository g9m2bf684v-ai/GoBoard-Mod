import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { ConfirmDialog, FormModal, Modal, ModalBody } from "@goboard/shared/components/dialog"
import {
  CheckboxField,
  InputField,
  MultiSelectField,
  SecretField,
  SelectField,
  SwitchField,
  TextareaField,
} from "@goboard/shared/components/fields"
import { DateTimeText, PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { Badge } from "@goboard/shared/components/status-badge"
import { Tabs } from "@goboard/shared/components/tabs"
import { Toast } from "@goboard/shared/components/toast"
import { useAction } from "@goboard/shared/hooks/use-action"
import { useAutoRefresh, useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { protocolNames } from "@goboard/shared/lib/protocol"
import { Trash2 } from "lucide-react"
import { useState } from "react"

import {
  externalNodeGroupsApi,
  externalNodesApi,
  externalNodesImportApi,
  type ExternalImportResult,
  type ExternalNode,
  type ExternalNodeGroup,
  type ExternalNodeInput,
} from "../api/external-nodes"
import { groupsApi, type Group } from "../api/groups"
import { plansApi, type Plan } from "../api/plans"
import { settingsApi } from "../api/settings"
import { NumberField, Section, SettingsForm } from "./settings/SettingsForm"

const refreshInterval = 30_000
const ungrouped = "ungrouped"

type ExternalDialog =
  | { kind: "create" }
  | { kind: "edit" | "delete"; node: ExternalNode }

type ExternalData = {
  nodes: ExternalNode[]
  groups: Group[]
  plans: Plan[]
  nodeGroups: ExternalNodeGroup[]
}

export function ExternalNodesPage() {
  const query = useQuery(async (signal) => {
    const [nodes, groups, plans, nodeGroups] = await Promise.all([
      externalNodesApi.list(signal),
      groupsApi.list(signal),
      plansApi.list(signal),
      externalNodeGroupsApi.list(signal),
    ])
    return { nodes, groups, plans, nodeGroups }
  })
  useAutoRefresh(query, false, refreshInterval)
  const settings = useQuery((signal) => settingsApi.get(signal), "")
  const [dialog, setDialog] = useState<ExternalDialog>()
  const [importOpen, setImportOpen] = useState(false)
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
        description={t(
          "v2_server_external：外部订阅节点、分组、DDNS 同步与轻量健康检查。外部节点出错不会影响内部节点。"
        )}
      >
        <Button variant="outline" onClick={() => setGroupsOpen(true)}>
          {t("分组管理")}
        </Button>
        <Button variant="outline" onClick={() => setImportOpen(true)}>
          {t("批量导入")}
        </Button>
        <Button onClick={() => setDialog({ kind: "create" })}>
          {t("新建外部节点")}
        </Button>
      </PageHeader>
      {error && (
        <p role="alert" className="mb-4 text-sm text-destructive">
          {error}
        </p>
      )}
      <QueryView query={query}>
        {(loaded) => (
          <Tabs
            label={t("外部节点视图")}
            tabs={[
              {
                value: "nodes",
                label: t("外部节点"),
                content: () => (
                  <ExternalNodesTab
                    data={loaded}
                    pending={pending}
                    run={run}
                    onReload={reload}
                    onEdit={(node) => setDialog({ kind: "edit", node })}
                    onDelete={(node) => setDialog({ kind: "delete", node })}
                  />
                ),
              },
              {
                value: "monitor",
                label: "DDNS & Health Monitor",
                content: () => (
                  <ExternalMonitorTab
                    data={loaded}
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
          node={dialog.kind === "edit" ? dialog.node : undefined}
          groups={data?.groups ?? []}
          plans={data?.plans ?? []}
          nodeGroups={data?.nodeGroups ?? []}
          onClose={close}
          onDone={done}
        />
      )}
      {dialog?.kind === "delete" && (
        <ConfirmDialog
          title={t("删除外部节点“{{name}}”？", { name: dialog.node.name })}
          description={t("删除后无法恢复，订阅中也会立即移除该节点。")}
          confirmLabel={t("删除")}
          onClose={close}
          onConfirm={async () => {
            await externalNodesApi.delete(dialog.node.id)
            done()
          }}
        />
      )}
      {importOpen && (
        <ExternalImportModal
          groups={data?.groups ?? []}
          plans={data?.plans ?? []}
          nodeGroups={data?.nodeGroups ?? []}
          onClose={() => {
            setImportOpen(false)
            query.reload()
          }}
          onDone={() => {
            setImportOpen(false)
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
  onEdit,
  onDelete,
}: {
  data: ExternalData
  pending: boolean
  run: (fn: () => Promise<void>) => Promise<unknown> | void
  onReload: () => void
  onEdit: (node: ExternalNode) => void
  onDelete: (node: ExternalNode) => void
}) {
  const [search, setSearch] = useState("")
  const [groupFilter, setGroupFilter] = useState("")
  const needle = search.trim().toLowerCase()
  const nodes = data.nodes.filter((node) => {
    if (groupFilter === ungrouped && node.node_group_id != null) return false
    if (groupFilter && groupFilter !== ungrouped && node.node_group_id !== Number(groupFilter)) return false
    return (
      needle === "" ||
      node.name.toLowerCase().includes(needle) ||
      `${node.host}:${node.port}`.toLowerCase().includes(needle)
    )
  })
  const groupName = (id: number | null) =>
    data.nodeGroups.find((group) => group.id === id)?.name ?? t("未分组")

  return (
    <>
      <div className="mb-4 grid gap-3 sm:grid-cols-2">
        <InputField
          label={t("搜索名称或 host:port")}
          value={search}
          onChange={(event) => setSearch(event.target.value)}
          placeholder="node.example.com:443"
        />
        <SelectField
          label={t("节点分组")}
          value={groupFilter}
          onChange={(event) => setGroupFilter(event.target.value)}
        >
          <option value="">{t("全部分组")}</option>
          <option value={ungrouped}>{t("未分组")}</option>
          {data.nodeGroups.map((group) => (
            <option key={group.id} value={group.id}>
              {group.name}
            </option>
          ))}
        </SelectField>
      </div>
      <DataList
        label={t("外部节点")}
        rows={nodes}
        rowKey={(node) => node.id}
        empty={t("暂无匹配的外部节点")}
        columns={[
          {
            header: t("状态"),
            cell: (node) => (
              <Badge tone={node.show ? "good" : "neutral"}>
                {node.show ? t("已启用") : t("已隐藏")}
              </Badge>
            ),
          },
          {
            header: t("名称"),
            long: true,
            cell: (node) => (
              <span className="grid gap-0.5">
                <bdi className="font-medium">{node.name}</bdi>
                <span className="text-xs text-muted-foreground">
                  {node.protocol} · {node.host}:{node.port}
                </span>
              </span>
            ),
          },
          {
            header: t("分组"),
            cell: (node) => groupName(node.node_group_id),
          },
          {
            header: t("用户范围"),
            long: true,
            cell: (node) => {
              const gs = data.groups
                .filter(({ id }) => node.group_ids.includes(id))
                .map(({ name }) => name)
              const ps = data.plans
                .filter(({ id }) => node.plan_ids.includes(id))
                .map(({ name }) => name)
              const labels = [...gs, ...ps]
              return labels.length > 0 ? labels.join("、") : t("未分配（不会下发）")
            },
          },
        ]}
        actions={(node) => (
          <span className="flex flex-wrap justify-end gap-1">
            <Button
              variant="ghost"
              size="sm"
              disabled={pending}
              onClick={() =>
                void run(async () => {
                  await externalNodesApi.setShow(node.id, !node.show)
                  onReload()
                })
              }
            >
              {node.show ? t("隐藏") : t("显示")}
            </Button>
            <Button variant="ghost" size="sm" onClick={() => onEdit(node)}>
              {t("编辑")}
            </Button>
            <Button variant="ghost" size="sm" onClick={() => onDelete(node)}>
              {t("删除")}
            </Button>
          </span>
        )}
      />
    </>
  )
}

function ExternalMonitorTab({
  data,
  settings,
  pending,
  run,
  onReload,
}: {
  data: ExternalData
  settings: ReturnType<typeof useQuery<import("../api/settings").Settings & import("../api/settings").ServerInfo>>
  pending: boolean
  run: (fn: () => Promise<void>) => Promise<unknown> | void
  onReload: () => void
}) {
  return (
    <>
      <div className="mb-6 max-w-3xl">
        <QueryView query={settings}>
          {(loaded) => (
            <SettingsForm
              group="external"
              settings={loaded.external}
              onSaved={() => settings.reload()}
            >
              {(fields) => (
                <Section title={t("后台任务")}>
                  <SwitchField
                    label={t("启用外部节点后台任务")}
                    {...fields.checked("enabled")}
                  />
                  <NumberField
                    label={t("扫描周期（秒）")}
                    min={60}
                    max={86400}
                    {...fields.value("scan_interval_seconds")}
                  />
                  <NumberField
                    label={t("默认健康检查周期（秒）")}
                    min={15}
                    max={3600}
                    {...fields.value("health_interval_seconds")}
                  />
                  <NumberField
                    label={t("操作超时（毫秒）")}
                    min={500}
                    max={30000}
                    {...fields.value("timeout_millis")}
                  />
                  <NumberField
                    label={t("并发数")}
                    min={1}
                    max={16}
                    {...fields.value("max_concurrency")}
                  />
                  <p className="text-sm text-muted-foreground sm:col-span-2">
                    {t(
                      "仅对启用 DDNS 或健康检查的节点执行；单节点异常只记录在该节点上，不阻塞订阅和内部节点。"
                    )}
                  </p>
                </Section>
              )}
            </SettingsForm>
          )}
        </QueryView>
      </div>
      <DataList
        label={t("DDNS & Health Monitor")}
        rows={data.nodes}
        rowKey={(node) => node.id}
        empty={t("暂无外部节点")}
        columns={[
          {
            header: t("名称"),
            long: true,
            cell: (node) => (
              <span className="grid gap-0.5">
                <bdi className="font-medium">{node.name}</bdi>
                <span className="text-xs text-muted-foreground">
                  {node.host}:{node.port}
                </span>
              </span>
            ),
          },
          {
            header: t("健康检查"),
            long: true,
            cell: (node) => (
              <span className="flex flex-wrap items-center gap-1 text-xs">
                {node.health_enabled ? (
                  <>
                    <Badge
                      tone={
                        node.health_alert
                          ? "danger"
                          : node.health_state === "online"
                            ? "good"
                            : "warning"
                      }
                    >
                      {node.health_state || t("未检查")}
                    </Badge>
                    {node.health_last_latency_ms > 0 && (
                      <span>{node.health_last_latency_ms} ms</span>
                    )}
                    {node.health_last_check_at && (
                      <DateTimeText iso={node.health_last_check_at} />
                    )}
                  </>
                ) : (
                  "—"
                )}
              </span>
            ),
          },
          {
            header: t("DDNS"),
            long: true,
            cell: (node) =>
              node.ddns_enabled ? (
                <span className="grid gap-0.5 text-xs">
                  <bdi>{node.ddns_domain}</bdi>
                  <span>
                    {node.ddns_last_ip || node.ddns_last_ipv6 || "—"}
                  </span>
                  {node.ddns_last_sync_at && (
                    <DateTimeText iso={node.ddns_last_sync_at} />
                  )}
                </span>
              ) : (
                "—"
              ),
          },
          {
            header: t("最近错误"),
            long: true,
            cell: (node) => (
              <span className="wrap-anywhere text-xs text-destructive">
                {node.ddns_last_error || node.health_last_error || "—"}
              </span>
            ),
          },
        ]}
        actions={(node) => (
          <span className="flex flex-wrap justify-end gap-1">
            <Button
              variant="ghost"
              size="sm"
              disabled={pending || !node.ddns_enabled}
              onClick={() =>
                void run(async () => {
                  await externalNodesApi.sync(node.id)
                  Toast.success(t("DDNS 已同步"))
                  onReload()
                })
              }
            >
              {t("同步 DDNS")}
            </Button>
            <Button
              variant="ghost"
              size="sm"
              disabled={pending || !node.health_enabled}
              onClick={() =>
                void run(async () => {
                  await externalNodesApi.health(node.id)
                  Toast.success(t("健康检查完成"))
                  onReload()
                })
              }
            >
              {t("健康检查")}
            </Button>
          </span>
        )}
      />
    </>
  )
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
  return (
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
      <SwitchField label={t("对用户显示")} name="show" defaultChecked={node?.show ?? true} />
      <NumberField
        label={t("排序")}
        name="sort"
        defaultValue={node?.sort ?? 0}
      />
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
        label={t("节点配置（node.Config JSON）")}
        name="config_json"
        className="font-mono"
        rows={8}
        defaultValue={JSON.stringify(node?.config ?? {}, null, 2)}
        placeholder='{"stream_type":"ws","tls_type":"tls","path":"/ws"}'
      />
      <TextareaField
        fieldClassName="sm:col-span-2"
        label={t("客户端配置（node.Client JSON）")}
        name="client_json"
        className="font-mono"
        rows={6}
        defaultValue={JSON.stringify(node?.client ?? {}, null, 2)}
        placeholder='{"sni":"example.com","fixed_uuid":"...","fixed_password":"...","reality_public_key":"..."}'
      />
      <p className="text-sm text-muted-foreground sm:col-span-2">
        {t(
          "外部节点使用固定凭据：VMess/VLess/TUIC 用 fixed_uuid，Trojan/Shadowsocks/Hysteria/AnyTLS/SSR 用 fixed_password，Naive/Mieru/Socks 用 fixed_username + fixed_password，Reality 用 reality_public_key + reality_short_id。"
        )}
      </p>

      <Section title={t("DDNS")}>
        <SwitchField
          label={t("启用 DDNS")}
          name="ddns_enabled"
          defaultChecked={node?.ddns_enabled ?? false}
        />
        <InputField
          label={t("DDNS 域名")}
          name="ddns_domain"
          defaultValue={node?.ddns_domain}
          placeholder="node.example.com"
          autoCapitalize="none"
        />
        <InputField
          label={t("来源域名（解析当前公网 IP）")}
          name="ddns_source_domain"
          defaultValue={node?.ddns_source_domain}
          placeholder="myip.example.com"
          autoCapitalize="none"
        />
        <InputField
          label={t("DDNS 更新地址（支持 {ip}/{domain}/{type}）")}
          name="ddns_update_url"
          defaultValue={node?.ddns_update_url}
          placeholder="https://dyn.example.com/update?ip={ip}&domain={domain}"
        />
        <SecretField
          label={t("Cloudflare API Token")}
          name="cf_api_token"
          defaultValue={node?.cf_api_token}
          placeholder={t("可留空")}
          autoComplete="off"
        />
        <CheckboxField
          label={t("清除 Cloudflare Token")}
          name="cf_api_token_clear"
        />
        <InputField
          label={t("Cloudflare Zone ID")}
          name="cf_zone_id"
          defaultValue={node?.cf_zone_id}
        />
        <SelectField
          label={t("记录类型")}
          name="ddns_record_type"
          defaultValue={node?.ddns_record_type ?? "v4"}
        >
          <option value="v4">IPv4 (A)</option>
          <option value="v6">IPv6 (AAAA)</option>
          <option value="both">IPv4 + IPv6</option>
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
        <SelectField
          label={t("检查方式")}
          name="health_mode"
          defaultValue={node?.health_mode ?? "tcp"}
        >
          <option value="tcp">TCP</option>
          <option value="http">HTTP</option>
        </SelectField>
        <InputField
          label={t("HTTP 检查地址")}
          name="health_url"
          defaultValue={node?.health_url}
          placeholder="https://example.com/health"
        />
        <NumberField
          label={t("检查周期（秒）")}
          name="health_interval"
          min={15}
          max={3600}
          defaultValue={node?.health_interval ?? 60}
        />
        <NumberField
          label={t("超时（毫秒）")}
          name="health_timeout_ms"
          min={500}
          max={30000}
          defaultValue={node?.health_timeout_ms ?? 3000}
        />
      </Section>
    </FormModal>
  )
}

function ExternalImportModal({
  groups,
  plans,
  nodeGroups,
  onClose,
  onDone,
}: {
  groups: Group[]
  plans: Plan[]
  nodeGroups: ExternalNodeGroup[]
  onClose: () => void
  onDone: () => void
}) {
  const [result, setResult] = useState<ExternalImportResult>()
  return (
    <FormModal
      title={t("批量导入外部节点")}
      submitLabel={t("导入")}
      className="sm:max-w-2xl"
      onClose={onClose}
      onSubmit={async (values) => {
        const response = await externalNodesImportApi.import({
          source: values.text("source") as "clash" | "links",
          content: values.raw("content"),
          group_ids: values.list("group_ids").map(Number),
          plan_ids: values.list("plan_ids").map(Number),
          node_group_id: values.text("node_group_id")
            ? Number(values.text("node_group_id"))
            : null,
          show: values.checked("show"),
          health_enabled: values.checked("health_enabled"),
        })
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
      <SelectField label={t("导入格式")} name="source" defaultValue="clash">
        <option value="clash">{t("Clash YAML（Batch Import Clash）")}</option>
        <option value="links">{t("节点链接（每行一个）")}</option>
      </SelectField>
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
        label={t("导入内容")}
        name="content"
        className="font-mono"
        rows={12}
        required
        placeholder={"proxies:\n  - name: ...\n    type: ...\n\n或:\nvless://...\nvmess://..."}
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
      <SwitchField
        label={t("对用户显示")}
        name="show"
        defaultChecked
      />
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
          {result.errors.length > 0 && (
            <ul className="list-disc break-words text-destructive ps-5">
              {result.errors.slice(0, 10).map((error, index) => (
                <li key={index}>{error}</li>
              ))}
              {result.errors.length > 10 && (
                <li>
                  {t("……以及另外 {{count}} 条错误", {
                    count: result.errors.length - 10,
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
            setItems((current) => current.filter((item) => item.id !== deleting.id))
            setDeleting(undefined)
            Toast.success(t("已删除分组"))
            onChanged()
          }}
        />
      )}
    </Modal>
  )
}
