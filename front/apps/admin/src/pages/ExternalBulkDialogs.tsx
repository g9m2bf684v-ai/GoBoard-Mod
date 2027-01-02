import { FormModal } from "@goboard/shared/components/dialog"
import {
  CheckboxField,
  InputField,
  MultiSelectField,
  SecretField,
  SelectField,
  TextareaField,
} from "@goboard/shared/components/fields"
import { Toast } from "@goboard/shared/components/toast"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import { externalNodesApi } from "../api/external-nodes"
import { proxyPoolEntryCount } from "../proxy-pool"
import type { Group } from "../api/groups"
import type { ExternalNodeGroup } from "../api/external-nodes"
import { NumberField } from "./settings/SettingsForm"

export function ExternalBulkProxyModal({
  ids,
  defaultValue,
  onClose,
  onDone,
}: {
  ids: number[]
  defaultValue?: string
  onClose: () => void
  onDone: () => void
}) {
  const [proxyText, setProxyText] = useState(() => defaultValue ?? "")
  return (
    <FormModal
      title={t("批量修改代理地址")}
      submitLabel={t("保存")}
      className="sm:max-w-2xl"
      onClose={onClose}
      onSubmit={async (values) => {
        await externalNodesApi.batchSetProxy(ids, values.text("proxy_url"))
        Toast.success(t("已保存"))
        onDone()
      }}
    >
      <TextareaField
        fieldClassName="sm:col-span-2"
        label={t("代理地址 (SOCKS5 / HTTP / 节点链接)")}
        name="proxy_url"
        rows={4}
        className="font-mono text-xs"
        value={proxyText}
        onChange={(event) => setProxyText(event.target.value)}
        placeholder={"socks5://user:pass@host:1080\nhttps://sub.example.com/sub?token=..."}
        autoCapitalize="none"
        spellCheck={false}
      />
      <p className="text-xs text-muted-foreground sm:col-span-2">
        {t("{{count}} 个代理条目", {
          count: proxyPoolEntryCount(proxyText),
        })}
      </p>
      <p className="text-sm text-muted-foreground sm:col-span-2">
        {t("留空表示清除代理地址。")}
      </p>
      <p className="text-xs text-muted-foreground sm:col-span-2">
        {t("每行一个节点链接或一个订阅链接。")}
      </p>
      <p className="text-xs text-muted-foreground sm:col-span-2">
        {t(
          "支持 socks5://、socks5h://、http://、https://、vless://、vmess://、ss://、trojan://、hysteria2://、hy2://、tuic://、anytls://、naive+https://、mierus:// 等节点链接，以及返回 Clash YAML / base64 节点列表的订阅链接。节点链接需要服务器安装 mihomo 或 sing-box。"
        )}
      </p>
      <p className="text-xs text-muted-foreground sm:col-span-2">
        {t(
          "每次更新 DDNS 会自动轮换到下一个可用代理，并在节点失败时自动故障转移。"
        )}
      </p>
    </FormModal>
  )
}

export function ExternalBulkGroupModal({
  ids,
  nodeGroups,
  onClose,
  onDone,
}: {
  ids: number[]
  nodeGroups: ExternalNodeGroup[]
  onClose: () => void
  onDone: () => void
}) {
  return (
    <FormModal
      title={t("批量修改分组")}
      submitLabel={t("保存")}
      className="sm:max-w-lg"
      onClose={onClose}
      onSubmit={async (values) => {
        const raw = values.text("node_group_id")
        await externalNodesApi.batchSetNodeGroup(
          ids,
          raw === "" ? null : Number(raw)
        )
        Toast.success(t("已保存"))
        onDone()
      }}
    >
      <SelectField
        fieldClassName="sm:col-span-2"
        label={t("节点分组")}
        name="node_group_id"
        defaultValue=""
      >
        <option value="">{t("未分组")}</option>
        {nodeGroups.map((group) => (
          <option key={group.id} value={group.id}>
            {group.name}
          </option>
        ))}
      </SelectField>
      <p className="text-sm text-muted-foreground sm:col-span-2">
        {t("将覆盖所选节点的节点分组。")}
      </p>
    </FormModal>
  )
}

export function ExternalBulkGroupsModal({
  ids,
  groups,
  onClose,
  onDone,
}: {
  ids: number[]
  groups: Group[]
  onClose: () => void
  onDone: () => void
}) {
  return (
    <FormModal
      title={t("批量修改权限组")}
      submitLabel={t("保存")}
      className="sm:max-w-lg"
      onClose={onClose}
      onSubmit={async (values) => {
        await externalNodesApi.batchSetGroups(
          ids,
          values.list("group_ids").map(Number)
        )
        Toast.success(t("已保存"))
        onDone()
      }}
    >
      <MultiSelectField
        fieldClassName="sm:col-span-2"
        label={t("权限组")}
        name="group_ids"
        options={groups.map(({ id, name }) => ({ value: id, label: name }))}
      />
      <p className="text-sm text-muted-foreground sm:col-span-2">
        {t("将覆盖所选节点现有的权限组；不选择则清空。")}
      </p>
    </FormModal>
  )
}

export function ExternalBulkDDNSEnabledModal({
  ids,
  onClose,
  onDone,
}: {
  ids: number[]
  onClose: () => void
  onDone: () => void
}) {
  return (
    <FormModal
      title={t("启用 / 禁用 Cloudflare DDNS")}
      submitLabel={t("应用")}
      className="sm:max-w-lg"
      onClose={onClose}
      onSubmit={async (values) => {
        await externalNodesApi.batchSetDDNSEnabled(
          ids,
          values.text("ddns_enabled") === "1"
        )
        Toast.success(t("已保存"))
        onDone()
      }}
    >
      <SelectField
        fieldClassName="sm:col-span-2"
        label={t("Cloudflare DDNS")}
        name="ddns_enabled"
        defaultValue="1"
      >
        <option value="1">{t("启用")}</option>
        <option value="0">{t("禁用")}</option>
      </SelectField>
      <p className="text-sm text-muted-foreground sm:col-span-2">
        {t("启用前请确认节点已填写 DDNS 域名、来源域名，以及 Cloudflare Token 或更新地址。")}
      </p>
    </FormModal>
  )
}

export function ExternalBulkDDNSIntervalModal({
  ids,
  onClose,
  onDone,
}: {
  ids: number[]
  onClose: () => void
  onDone: () => void
}) {
  return (
    <FormModal
      title={t("修改同步周期（分钟）")}
      submitLabel={t("应用")}
      className="sm:max-w-lg"
      onClose={onClose}
      onSubmit={async (values) => {
        await externalNodesApi.batchSetDDNSInterval(
          ids,
          values.number("ddns_interval")
        )
        Toast.success(t("已保存"))
        onDone()
      }}
    >
      <NumberField
        fieldClassName="sm:col-span-2"
        label={t("同步周期（分钟）")}
        name="ddns_interval"
        min={1}
        max={525600}
        defaultValue={360}
      />
      <p className="text-sm text-muted-foreground sm:col-span-2">
        {t("默认 360 分钟（6 小时）一次；修改后按新的周期同步。")}
      </p>
    </FormModal>
  )
}

export function ExternalBulkRecordTypeModal({
  ids,
  onClose,
  onDone,
}: {
  ids: number[]
  onClose: () => void
  onDone: () => void
}) {
  return (
    <FormModal
      title={t("批量修改 IPv4/IPv6 记录类型")}
      submitLabel={t("应用")}
      className="sm:max-w-lg"
      onClose={onClose}
      onSubmit={async (values) => {
        await externalNodesApi.batchSetRecordType(
          ids,
          values.text("ddns_record_type") as "v4" | "v6" | "both"
        )
        Toast.success(t("已保存"))
        onDone()
      }}
    >
      <SelectField
        fieldClassName="sm:col-span-2"
        label={t("DDNS 记录类型")}
        name="ddns_record_type"
        defaultValue="v4"
      >
        <option value="v4">IPv4</option>
        <option value="v6">IPv6</option>
        <option value="both">Dual</option>
      </SelectField>
      <p className="text-sm text-muted-foreground sm:col-span-2">
        {t("仅 IPv4 更新 A；仅 IPv6 更新 AAAA；双栈同时更新 A + AAAA。")}
      </p>
    </FormModal>
  )
}

export function ExternalBulkHealthIntervalModal({
  ids,
  onClose,
  onDone,
}: {
  ids: number[]
  onClose: () => void
  onDone: () => void
}) {
  return (
    <FormModal
      title={t("修改健康检查周期（秒）")}
      submitLabel={t("应用")}
      className="sm:max-w-lg"
      onClose={onClose}
      onSubmit={async (values) => {
        await externalNodesApi.batchSetHealthInterval(
          ids,
          values.number("health_interval")
        )
        Toast.success(t("已保存"))
        onDone()
      }}
    >
      <NumberField
        fieldClassName="sm:col-span-2"
        label={t("健康检查周期（秒）")}
        name="health_interval"
        min={15}
        max={3600}
        defaultValue={15}
      />
      <p className="text-sm text-muted-foreground sm:col-span-2">
        {t("15–3600 秒；与后台健康检查 worker 的周期保持一致。")}
      </p>
    </FormModal>
  )
}

export function ExternalBulkHealthModeModal({
  ids,
  onClose,
  onDone,
}: {
  ids: number[]
  onClose: () => void
  onDone: () => void
}) {
  return (
    <FormModal
      title={t("修改检测方式 URL / ICMP / TCP")}
      submitLabel={t("应用")}
      className="sm:max-w-lg"
      onClose={onClose}
      onSubmit={async (values) => {
        await externalNodesApi.batchSetHealthMode(
          ids,
          values.text("health_mode") as "url" | "tcp" | "icmp"
        )
        Toast.success(t("已保存"))
        onDone()
      }}
    >
      <SelectField
        fieldClassName="sm:col-span-2"
        label={t("检测方式")}
        name="health_mode"
        defaultValue="url"
      >
        <option value="url">URL</option>
        <option value="icmp">ICMP</option>
        <option value="tcp">TCP</option>
      </SelectField>
      <p className="text-sm text-muted-foreground sm:col-span-2">
        {t("将已选节点的检测方式统一更新；连续失败 2 次才会触发同步 DoH。")}
      </p>
    </FormModal>
  )
}

export function ExternalBulkDoHModal({
  ids,
  onClose,
  onDone,
}: {
  ids: number[]
  onClose: () => void
  onDone: () => void
}) {
  return (
    <FormModal
      title={t("修改 DoH / Update URL")}
      submitLabel={t("应用")}
      className="sm:max-w-xl"
      onClose={onClose}
      onSubmit={async (values) => {
        await externalNodesApi.batchSetDoH(ids, {
          proxy_dns_url: values.text("proxy_dns_url"),
          doh_conf_url: values.text("doh_conf_url"),
          ddns_update_url: values.text("ddns_update_url"),
        })
        Toast.success(t("已保存"))
        onDone()
      }}
    >
      <InputField
        fieldClassName="sm:col-span-2"
        label={t("Proxy DNS (DoH)")}
        name="proxy_dns_url"
        maxLength={512}
        autoCapitalize="none"
        spellCheck={false}
      />
      <InputField
        fieldClassName="sm:col-span-2"
        label={t("自动获取 DoH 的 .conf 链接（可选）")}
        name="doh_conf_url"
        maxLength={512}
        autoCapitalize="none"
        spellCheck={false}
      />
      <InputField
        fieldClassName="sm:col-span-2"
        label={t("备用 DDNS 更新地址（非 Cloudflare，可选）")}
        name="ddns_update_url"
        maxLength={512}
        autoCapitalize="none"
        spellCheck={false}
      />
      <p className="text-sm text-muted-foreground sm:col-span-2">
        {t("留空会清空对应字段。URL 必须使用 HTTPS 且不能指向内网或本机地址。")}
      </p>
    </FormModal>
  )
}

export function ExternalBulkCloudflareModal({
  ids,
  onClose,
  onDone,
}: {
  ids: number[]
  onClose: () => void
  onDone: () => void
}) {
  return (
    <FormModal
      title={t("修改 Cloudflare API Token / Zone ID")}
      submitLabel={t("应用")}
      className="sm:max-w-xl"
      onClose={onClose}
      onSubmit={async (values) => {
        await externalNodesApi.batchSetCloudflare(ids, {
          cf_api_token: values.text("cf_api_token"),
          cf_zone_id: values.text("cf_zone_id"),
          cf_api_token_clear: values.checked("cf_api_token_clear"),
        })
        Toast.success(t("已保存"))
        onDone()
      }}
    >
      <SecretField
        fieldClassName="sm:col-span-2"
        label={t("Cloudflare API Token")}
        name="cf_api_token"
        maxLength={255}
        placeholder="cf_..."
      />
      <InputField
        fieldClassName="sm:col-span-2"
        label={t("Cloudflare Zone ID（可选）")}
        name="cf_zone_id"
        maxLength={64}
        autoCapitalize="none"
        spellCheck={false}
        placeholder={t("留空保留原值")}
      />
      <CheckboxField
        fieldClassName="sm:col-span-2"
        label={t("清空 Cloudflare API Token")}
        name="cf_api_token_clear"
      />
      <p className="text-sm text-muted-foreground sm:col-span-2">
        {t("Token 留空且不勾选会保留每个节点原来的值；Zone ID 留空也会保留原值。")}
      </p>
    </FormModal>
  )
}
