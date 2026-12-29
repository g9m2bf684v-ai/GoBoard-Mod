import { Button } from "@goboard/shared/components/button"
import { Card, CardContent, CardHeader, CardTitle } from "@goboard/shared/components/card"
import { FormError, InputField, SwitchField } from "@goboard/shared/components/fields"
import { PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { Select } from "@goboard/shared/components/select"
import { TagsField } from "@goboard/shared/components/tags-field"
import { Toast } from "@goboard/shared/components/toast"
import { useAction } from "@goboard/shared/hooks/use-action"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { ApiError } from "@goboard/shared/lib/api-client"
import { t } from "@goboard/shared/lib/i18n"
import { Plus, Trash2 } from "lucide-react"
import { useState } from "react"

import { externalNodesApi } from "../api/external-nodes"
import { guardApi } from "../api/guard"
import { groupsApi, type Group } from "../api/groups"
import { plansApi, type Plan } from "../api/plans"
import { serversApi } from "../api/servers"
import {
  settingsApi,
  type DomainRewriteRule,
  type ExternalClashRule,
  type GuardSettings,
  type NodeRef,
  type NodeWhitelistRule,
} from "../api/settings"

export function GuardPage() {
  const query = useQuery((signal) => settingsApi.get(signal), "")
  return (
    <>
      <PageHeader
        title={t("订阅规则")}
        description={t(
          "合并外部 Clash 订阅节点，并对合并后的全部内部/外部节点执行 UA 白名单规则。"
        )}
      />
      <QueryView query={query}>
        {(settings) => <GuardEditor settings={settings.guard} />}
      </QueryView>
    </>
  )
}

function cloneRules(settings: GuardSettings) {
  return {
    external: settings.external_clash_rules.map((r) => ({
      ...r,
      target_plans: [...r.target_plans],
      target_users: [...r.target_users],
      target_groups: [...r.target_groups],
      ua_whitelist: [...r.ua_whitelist],
      ua_rule_ids: [...r.ua_rule_ids],
    })),
    node: settings.node_whitelist_rules.map((r) => ({
      ...r,
      nodes: r.nodes.map((n) => ({ ...n })),
    })),
    domain: settings.domain_rewrite_rules.map((r) => ({ ...r })),
  }
}

function newRule(): ExternalClashRule {
  return {
    id: 0,
    enabled: true,
    name: "",
    url: "",
    prefix: "",
    filter_regex: "",
    cache_minutes: 30,
    target_type: "all",
    target_plans: [],
    target_users: [],
    target_groups: [],
    fetch_ua: "",
    ua_whitelist: [],
    ua_rule_ids: [],
    proxy_dns_server: "",
  }
}

function newNodeRule(): NodeWhitelistRule {
  return { id: 0, name: "", ua: "", all_nodes: true, nodes: [], remark: "" }
}

function newDomainRule(): DomainRewriteRule {
  return { ua: "", domain: "", ip: "" }
}

type GuardNodeOption = { key: string; type: string; id: number; label: string }

function GuardEditor({ settings }: { settings: GuardSettings }) {
  const [enabled, setEnabled] = useState(settings.external_clash_enabled)
  const initial = cloneRules(settings)
  const [external, setExternal] = useState<ExternalClashRule[]>(initial.external)
  const [nodeRules, setNodeRules] = useState<NodeWhitelistRule[]>(initial.node)
  const [domainRules, setDomainRules] = useState<DomainRewriteRule[]>(initial.domain)
  const { pending, error, run } = useAction()
  const servers = useQuery((signal) => serversApi.list(signal), "")
  const externalNodes = useQuery((signal) => externalNodesApi.list(signal), "")
  const plans = useQuery((signal) => plansApi.list(signal), "")
  const groups = useQuery((signal) => groupsApi.list(signal), "")

  function updateExternal(index: number, patch: Partial<ExternalClashRule>) {
    setExternal((rules) =>
      rules.map((rule, i) => (i === index ? { ...rule, ...patch } : rule))
    )
  }
  function updateNodeRule(index: number, patch: Partial<NodeWhitelistRule>) {
    setNodeRules((rules) =>
      rules.map((rule, i) => (i === index ? { ...rule, ...patch } : rule))
    )
  }
  function updateDomainRule(index: number, patch: Partial<DomainRewriteRule>) {
    setDomainRules((rules) =>
      rules.map((rule, i) => (i === index ? { ...rule, ...patch } : rule))
    )
  }
  const nodeOptions: GuardNodeOption[] = [
    ...(servers.data ?? []).map((server) => ({
      key: `${server.protocol}:${server.id}`,
      type: server.protocol,
      id: server.id,
      label: `${server.name} · ${server.protocol} #${server.id}`,
    })),
    ...(externalNodes.data ?? []).map((node) => ({
      key: `external:${node.id}`,
      type: "external",
      id: node.id,
      label: `${node.name} · external #${node.id}`,
    })),
  ]

  return (
    <>
      <Card className="mb-4">
        <CardContent className="flex flex-wrap items-center justify-between gap-3">
          <SwitchField
            label={t("启用外部 Clash 节点合并")}
            checked={enabled}
            onChange={(event) => setEnabled(event.target.checked)}
          />
          <div className="flex gap-2">
            <Button
              variant="outline"
              onClick={() =>
                void guardApi
                  .refreshExternalClash()
                  .then(() => Toast.success(t("已清空外部节点缓存")))
                  .catch((error) => Toast.error(ApiError.messageOf(error)))
              }
            >
              {t("刷新缓存")}
            </Button>
            <Button
              disabled={pending}
              onClick={() =>
                void run(async () => {
                  const saved = await settingsApi.save("guard", {
                    external_clash_enabled: enabled,
                    external_clash_rules: external,
                    node_whitelist_rules: nodeRules,
                    domain_rewrite_rules: domainRules,
                  })
                  setEnabled(saved.external_clash_enabled)
                  const next = cloneRules(saved)
                  setExternal(next.external)
                  setNodeRules(next.node)
                  setDomainRules(next.domain)
                  Toast.success(t("已保存订阅防护设置"))
                })
              }
            >
              {t("保存")}
            </Button>
          </div>
        </CardContent>
        <FormError>{error && ApiError.messageOf(error)}</FormError>
      </Card>

      <h2 className="mb-2 text-base font-semibold">{t("外部 Clash 订阅节点合并")}</h2>
      <p className="mb-4 text-sm text-muted-foreground">
        {t(
          "从外部 Clash 订阅拉取节点并合并到匹配用户的订阅。缓存保存完整节点，按用户 UA 的白名单过滤只在返回时进行。"
        )}
      </p>
      <div className="grid gap-4">
        {external.map((rule, index) => (
          <ExternalRuleCard
            key={`external-${index}`}
            rule={rule}
            plans={plans.data ?? []}
            groups={groups.data ?? []}
            onChange={(patch) => updateExternal(index, patch)}
            onRemove={() => setExternal((rules) => rules.filter((_, i) => i !== index))}
          />
        ))}
        <div>
          <Button variant="outline" onClick={() => setExternal((rules) => [...rules, newRule()])}>
            <Plus className="size-4" />
            {t("添加外部 Clash 来源")}
          </Button>
        </div>
      </div>

      <h2 className="mt-8 mb-2 text-base font-semibold">{t("订阅域名重写")}</h2>
      <p className="mb-4 text-sm text-muted-foreground">
        {t(
          "当订阅请求的 UA 包含关键词时，把内部节点的连接域名替换为目标地址；原域名会保留在 SNI 与 WebSocket Host，避免 TLS 校验失败。"
        )}
      </p>
      <div className="grid gap-4">
        {domainRules.map((rule, index) => (
          <DomainRewriteCard
            key={`domain-${index}`}
            rule={rule}
            onChange={(patch) => updateDomainRule(index, patch)}
            onRemove={() =>
              setDomainRules((rules) => rules.filter((_, i) => i !== index))
            }
          />
        ))}
        <div>
          <Button
            variant="outline"
            onClick={() => setDomainRules((rules) => [...rules, newDomainRule()])}
          >
            <Plus className="size-4" />
            {t("添加域名重写规则")}
          </Button>
        </div>
      </div>

      <h2 className="mt-8 mb-2 text-base font-semibold">{t("订阅节点 UA 白名单")}</h2>
      <p className="mb-4 text-sm text-muted-foreground">
        {t(
          "规则在外部节点合并后统一执行。启用“全部节点”会约束所有内部节点与外部节点；关闭时只约束下方勾选的节点。保存时会自动移除已删除节点。"
        )}
      </p>
      <div className="grid gap-4">
        {nodeRules.map((rule, index) => (
          <NodeRuleCard
            key={`node-${index}`}
            rule={rule}
            nodes={nodeOptions}
            onChange={(patch) => updateNodeRule(index, patch)}
            onRemove={() => setNodeRules((rules) => rules.filter((_, i) => i !== index))}
          />
        ))}
        <div>
          <Button variant="outline" onClick={() => setNodeRules((rules) => [...rules, newNodeRule()])}>
            <Plus className="size-4" />
            {t("添加节点 UA 规则")}
          </Button>
        </div>
      </div>
    </>
  )
}

function ExternalRuleCard({
  rule,
  plans,
  groups,
  onChange,
  onRemove,
}: {
  rule: ExternalClashRule
  plans: Plan[]
  groups: Group[]
  onChange: (patch: Partial<ExternalClashRule>) => void
  onRemove: () => void
}) {
  const [testing, setTesting] = useState(false)

  return (
    <Card>
      <CardHeader className="flex-row flex-wrap items-center justify-between gap-2">
        <CardTitle>
          <h3>{rule.name || t("未命名来源")}</h3>
        </CardTitle>
        <div className="flex items-center gap-2">
          <SwitchField
            label=""
            checked={rule.enabled}
            onChange={(event) => onChange({ enabled: event.target.checked })}
          />
          <Button
            variant="outline"
            size="sm"
            disabled={testing || !rule.url}
            onClick={() => {
              setTesting(true)
              void guardApi
                .testExternalClash(rule)
                .then((result) =>
                  Toast.success(
                    t("拉取成功：{{count}} 个节点", { count: result.count })
                  )
                )
                .catch((error) => Toast.error(ApiError.messageOf(error)))
                .finally(() => setTesting(false))
            }}
          >
            {t("测试拉取")}
          </Button>
          <Button variant="ghost" size="icon" aria-label={t("删除")} onClick={onRemove}>
            <Trash2 className="size-4" />
          </Button>
        </div>
      </CardHeader>
      <CardContent className="grid gap-4 sm:grid-cols-2">
        <InputField
          label={t("名称")}
          value={rule.name}
          onChange={(event) => onChange({ name: event.target.value })}
          placeholder="provider-A"
        />
        <InputField
          label={t("订阅地址")}
          value={rule.url}
          onChange={(event) => onChange({ url: event.target.value })}
          placeholder="https://example.com/subscribe"
        />
        <InputField
          label={t("节点名前缀")}
          value={rule.prefix}
          onChange={(event) => onChange({ prefix: event.target.value })}
        />
        <InputField
          label={t("过滤正则")}
          value={rule.filter_regex}
          onChange={(event) => onChange({ filter_regex: event.target.value })}
          placeholder={t("名称匹配的节点会被排除")}
        />
        <InputField
          label={t("缓存分钟数")}
          type="number"
          min={0}
          max={1440}
          value={rule.cache_minutes}
          onChange={(event) => onChange({ cache_minutes: Number(event.target.value) || 0 })}
        />
        <InputField
          label={t("拉取 User-Agent")}
          value={rule.fetch_ua}
          onChange={(event) => onChange({ fetch_ua: event.target.value })}
          placeholder="留空使用 Clash 默认 UA"
        />
        <InputField
          fieldClassName="sm:col-span-2"
          label={t("Proxy DNS Server (DoH)")}
          value={rule.proxy_dns_server}
          onChange={(event) => onChange({ proxy_dns_server: event.target.value })}
          placeholder="https://dns.google/resolve"
          type="url"
        />
        <p className="text-xs text-muted-foreground sm:col-span-2">
          {t(
            "可选。启用后会用该 DoH 解析外部节点域名并缓存结果；订阅请求只读缓存，不在下载路径等待解析。"
          )}
        </p>
        <div className="grid gap-1">
          <span className="text-sm font-medium">{t("生效范围")}</span>
          <Select
            name="target_type"
            value={rule.target_type}
            onChange={(event) =>
              onChange({ target_type: event.target.value as ExternalClashRule["target_type"] })
            }
          >
            <option value="all">{t("全部用户")}</option>
            <option value="plan">{t("指定套餐")}</option>
            <option value="group">{t("指定分组")}</option>
            <option value="user">{t("指定用户")}</option>
          </Select>
        </div>
        {rule.target_type === "plan" && (
          <TagsField
            label={t("套餐 ID")}
            name={`plans-${rule.id}`}
            defaultValues={rule.target_plans.map(String)}
            placeholder={plans.slice(0, 3).map((p) => `${p.id} ${p.name}`).join(", ")}
            onChange={(tags) => onChange({ target_plans: tags.map(Number).filter(Boolean) })}
          />
        )}
        {rule.target_type === "group" && (
          <TagsField
            label={t("分组 ID")}
            name={`groups-${rule.id}`}
            defaultValues={rule.target_groups.map(String)}
            placeholder={groups.slice(0, 3).map((g) => `${g.id} ${g.name}`).join(", ")}
            onChange={(tags) => onChange({ target_groups: tags.map(Number).filter(Boolean) })}
          />
        )}
        {rule.target_type === "user" && (
          <TagsField
            label={t("用户公开 ID 或邮箱")}
            name={`users-${rule.id}`}
            defaultValues={rule.target_users}
            onChange={(tags) => onChange({ target_users: tags })}
          />
        )}
        <TagsField
          label={t("额外 UA 关键词（与引用的 UA 规则合并）")}
          name={`ua-${rule.id}`}
          defaultValues={rule.ua_whitelist}
          placeholder={t("留空则只使用引用的 UA 规则")}
          onChange={(tags) => onChange({ ua_whitelist: tags })}
        />
        <TagsField
          label={t("引用节点 UA 规则 ID")}
          name={`ua-rule-${rule.id}`}
          defaultValues={rule.ua_rule_ids.map(String)}
          placeholder={t("使用白名单规则中的 UA 关键词")}
          onChange={(tags) =>
            onChange({ ua_rule_ids: tags.map(Number).filter(Boolean) })
          }
        />
      </CardContent>
    </Card>
  )
}

function DomainRewriteCard({
  rule,
  onChange,
  onRemove,
}: {
  rule: DomainRewriteRule
  onChange: (patch: Partial<DomainRewriteRule>) => void
  onRemove: () => void
}) {
  return (
    <Card>
      <CardHeader className="flex-row items-center justify-between gap-2">
        <CardTitle>
          <h3>{rule.domain || t("未命名规则")}</h3>
        </CardTitle>
        <Button variant="ghost" size="icon" aria-label={t("删除")} onClick={onRemove}>
          <Trash2 className="size-4" />
        </Button>
      </CardHeader>
      <CardContent className="grid gap-4 sm:grid-cols-3">
        <InputField
          label={t("UA 关键词")}
          value={rule.ua}
          onChange={(event) => onChange({ ua: event.target.value })}
          placeholder="ClashMeta"
        />
        <InputField
          label={t("原域名")}
          value={rule.domain}
          onChange={(event) => onChange({ domain: event.target.value })}
          placeholder="node.example.com"
        />
        <InputField
          label={t("目标 IP / 域名")}
          value={rule.ip}
          onChange={(event) => onChange({ ip: event.target.value })}
          placeholder="203.0.113.10"
        />
      </CardContent>
    </Card>
  )
}

function NodeRuleCard({
  rule,
  nodes,
  onChange,
  onRemove,
}: {
  rule: NodeWhitelistRule
  nodes: GuardNodeOption[]
  onChange: (patch: Partial<NodeWhitelistRule>) => void
  onRemove: () => void
}) {
  const selected = new Set(rule.nodes.map((n) => `${n.type}:${n.id}`))
  return (
    <Card>
      <CardHeader className="flex-row flex-wrap items-center justify-between gap-2">
        <CardTitle>
          <h3>{rule.name || t("未命名规则")}</h3>
        </CardTitle>
        <Button variant="ghost" size="icon" aria-label={t("删除")} onClick={onRemove}>
          <Trash2 className="size-4" />
        </Button>
      </CardHeader>
      <CardContent className="grid gap-4 sm:grid-cols-2">
        <InputField
          label={t("规则名称")}
          value={rule.name}
          onChange={(event) => onChange({ name: event.target.value })}
        />
        <InputField
          label={t("UA 关键词")}
          value={rule.ua}
          onChange={(event) => onChange({ ua: event.target.value })}
          placeholder="ClashMeta"
        />
        <SwitchField
          fieldClassName="sm:col-span-2"
          label={t("全部节点（内部节点 + 外部节点）")}
          checked={rule.all_nodes}
          onChange={(event) => onChange({ all_nodes: event.target.checked })}
        />
        {!rule.all_nodes && (
          <div className="grid gap-2 sm:col-span-2">
            <span className="text-sm font-medium">{t("指定节点（内部 + 外部）")}</span>
            <select
              multiple
              size={Math.min(Math.max(nodes.length, 2), 12)}
              className="w-full rounded-lg border bg-background p-2 text-sm"
              value={nodes
                .map((node) => node.key)
                .filter((key) => selected.has(key))}
              onChange={(event) => {
                const refs: NodeRef[] = Array.from(event.target.selectedOptions)
                  .map((option) => {
                    const [protocol, id] = option.value.split(":")
                    return { type: protocol, id: Number(id) }
                  })
                  .filter((node) => node.type && node.id)
                onChange({ nodes: refs })
              }}
            >
              {nodes.map((node) => (
                <option key={node.key} value={node.key}>
                  {node.label}
                </option>
              ))}
            </select>
            <p className="text-xs text-muted-foreground">
              {t("按住 Ctrl / Command 多选；保存时会自动移除已删除的节点。")}
            </p>
          </div>
        )}
        <InputField
          fieldClassName="sm:col-span-2"
          label={t("备注")}
          value={rule.remark}
          onChange={(event) => onChange({ remark: event.target.value })}
        />
      </CardContent>
    </Card>
  )
}
