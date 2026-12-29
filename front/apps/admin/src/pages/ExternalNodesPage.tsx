import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { ConfirmDialog, FormModal } from "@goboard/shared/components/dialog"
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
import { Toast } from "@goboard/shared/components/toast"
import { useAction } from "@goboard/shared/hooks/use-action"
import { useAutoRefresh, useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { protocolNames } from "@goboard/shared/lib/protocol"
import { useState } from "react"

import {
  externalNodesApi,
  type ExternalNode,
  type ExternalNodeInput,
} from "../api/external-nodes"
import { groupsApi } from "../api/groups"
import { plansApi } from "../api/plans"
import { settingsApi } from "../api/settings"
import { NumberField, Section, SettingsForm } from "./settings/SettingsForm"

const refreshInterval = 30_000

type ExternalDialog =
  | { kind: "create" }
  | { kind: "edit" | "delete"; node: ExternalNode }

export function ExternalNodesPage() {
  const query = useQuery(async (signal) => {
    const [nodes, groups, plans] = await Promise.all([
      externalNodesApi.list(signal),
      groupsApi.list(signal),
      plansApi.list(signal),
    ])
    return { nodes, groups, plans }
  })
  useAutoRefresh(query, false, refreshInterval)
  const settings = useQuery((signal) => settingsApi.get(signal), "")
  const [dialog, setDialog] = useState<ExternalDialog>()
  const { pending, run } = useAction()

  const close = () => setDialog(undefined)
  const done = () => {
    close()
    query.reload()
  }
  const data = query.data

  return (
    <>
      <PageHeader
        title={t("外部节点")}
        description={t(
          "v2_server_external：外部订阅节点、DDNS 同步与轻量健康检查。外部节点出错不会影响内部节点。"
        )}
      >
        <Button onClick={() => setDialog({ kind: "create" })}>
          {t("新建外部节点")}
        </Button>
      </PageHeader>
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
      <QueryView query={query}>
        {({ nodes, groups, plans }) => (
          <DataList
            label={t("外部节点")}
            rows={nodes}
            rowKey={(node) => node.id}
            empty={t("暂无外部节点")}
            columns={[
              {
                header: t("状态"),
                cell: (node) => (
                  <span className="flex flex-wrap gap-1">
                    <Badge tone={node.show ? "good" : "neutral"}>
                      {node.show ? t("已启用") : t("已隐藏")}
                    </Badge>
                    {node.health_enabled && (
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
                    )}
                  </span>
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
                header: t("DDNS"),
                long: true,
                cell: (node) =>
                  node.ddns_enabled ? (
                    <span className="grid gap-0.5 text-xs">
                      <bdi>{node.ddns_domain}</bdi>
                      <span className="text-muted-foreground">
                        {node.ddns_last_ip || node.ddns_last_ipv6 || "—"}
                      </span>
                    </span>
                  ) : (
                    "—"
                  ),
              },
              {
                header: t("健康检查"),
                long: true,
                cell: (node) =>
                  node.health_enabled ? (
                    <span className="grid gap-0.5 text-xs">
                      <span>
                        {node.health_last_latency_ms
                          ? `${node.health_last_latency_ms} ms`
                          : "—"}
                      </span>
                      {node.health_last_check_at && (
                        <DateTimeText iso={node.health_last_check_at} />
                      )}
                    </span>
                  ) : (
                    "—"
                  ),
              },
              {
                header: t("用户范围"),
                long: true,
                cell: (node) => {
                  const gs = groups
                    .filter(({ id }) => node.group_ids.includes(id))
                    .map(({ name }) => name)
                  const ps = plans
                    .filter(({ id }) => node.plan_ids.includes(id))
                    .map(({ name }) => name)
                  const labels = [...gs, ...ps]
                  return labels.length > 0 ? labels.join("、") : t("未分配（不会下发）")
                },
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
                      query.reload()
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
                      query.reload()
                    })
                  }
                >
                  {t("健康检查")}
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={pending}
                  onClick={() =>
                    void run(async () => {
                      await externalNodesApi.setShow(node.id, !node.show)
                      query.reload()
                    })
                  }
                >
                  {node.show ? t("隐藏") : t("显示")}
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => setDialog({ kind: "edit", node })}
                >
                  {t("编辑")}
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => setDialog({ kind: "delete", node })}
                >
                  {t("删除")}
                </Button>
              </span>
            )}
          />
        )}
      </QueryView>
      {(dialog?.kind === "create" || dialog?.kind === "edit") && (
        <ExternalNodeModal
          node={dialog.kind === "edit" ? dialog.node : undefined}
          groups={data?.groups ?? []}
          plans={data?.plans ?? []}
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
  onClose,
  onDone,
}: {
  node?: ExternalNode
  groups: { id: number; name: string }[]
  plans: { id: number; name: string }[]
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
        const input: ExternalNodeInput = {
          name: values.text("name"),
          group_ids: values.list("group_ids").map(Number),
          plan_ids: values.list("plan_ids").map(Number),
          show: values.checked("show"),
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
