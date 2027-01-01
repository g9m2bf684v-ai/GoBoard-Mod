import { ActionMenu } from "@goboard/shared/components/action-menu"
import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { ConfirmDialog, FormModal } from "@goboard/shared/components/dialog"
import {
  InputField,
  MultiSelectField,
  SelectField,
  TextareaField,
} from "@goboard/shared/components/fields"
import { PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { Badge, Tags } from "@goboard/shared/components/status-badge"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { msg, t } from "@goboard/shared/lib/i18n"
import { useId, useState } from "react"

import {
  auditRulesApi,
  type AuditAction,
  type AuditRule,
} from "../api/audit-rules"
import { serversApi } from "../api/servers"

const auditActions: Record<
  AuditAction,
  { tone: "good" | "warning" | "danger" | "neutral"; label: string }
> = {
  log: { tone: "neutral", label: msg("仅记录") },
  block: { tone: "warning", label: msg("拦截") },
  ban: { tone: "danger", label: msg("封禁") },
}

type AuditDialog =
  | { kind: "create" }
  | { kind: "edit" | "delete"; rule: AuditRule }

export function AuditRulesPage() {
  const query = useQuery(async (signal) => {
    const [rules, servers] = await Promise.all([
      auditRulesApi.list(signal),
      serversApi.list(signal),
    ])
    // 子节点没有自己的 soga，不能单独设置规则
    return {
      rules,
      servers: servers.filter(({ parent_id }) => parent_id === null),
    }
  })
  const [dialog, setDialog] = useState<AuditDialog>()
  const close = () => setDialog(undefined)
  const done = () => {
    close()
    query.reload()
  }

  return (
    <>
      <PageHeader
        title={t("审计规则")}
        description={t(
          "命中规则的访问会按动作记录、拦截或封禁，并记入审计日志。规则会下发给 soga 和 v2node 节点。"
        )}
      >
        <Button onClick={() => setDialog({ kind: "create" })}>
          {t("新建规则")}
        </Button>
      </PageHeader>
      <QueryView query={query}>
        {({ rules, servers }) => (
          <DataList
            label={t("审计规则")}
            rows={rules}
            rowKey={(rule) => rule.id}
            empty={t("暂无审计规则")}
            columns={[
              { header: t("名称"), cell: (rule) => <bdi>{rule.name}</bdi> },
              {
                header: t("动作"),
                cell: ({ action }) => {
                  const { tone, label } = auditActions[action]
                  return <Badge tone={tone}>{t(label)}</Badge>
                },
              },
              {
                header: t("匹配规则"),
                long: true,
                cell: ({ matches }) => (
                  <span className="grid gap-0.5 font-mono text-xs">
                    {matches.map((match) => (
                      <span key={match} className="wrap-anywhere">
                        {match}
                      </span>
                    ))}
                  </span>
                ),
              },
              {
                header: t("节点"),
                long: true,
                cell: (rule) =>
                  rule.all_servers ? (
                    t("全部节点")
                  ) : rule.server_ids.length === 0 ? (
                    t("无节点")
                  ) : (
                    <Tags
                      tags={servers
                        .filter(({ id }) => rule.server_ids.includes(id))
                        .map(({ name }) => name)}
                    />
                  ),
              },
            ]}
            actions={(rule) => (
              <ActionMenu
                label={t("更多操作 {{name}}", { name: rule.name })}
                actions={[
                  {
                    label: t("编辑"),
                    onSelect: () => setDialog({ kind: "edit", rule }),
                  },
                  {
                    label: t("删除"),
                    destructive: true,
                    onSelect: () => setDialog({ kind: "delete", rule }),
                  },
                ]}
              />
            )}
          />
        )}
      </QueryView>
      {dialog?.kind === "create" || dialog?.kind === "edit" ? (
        <AuditRuleModal
          rule={dialog.kind === "edit" ? dialog.rule : undefined}
          servers={query.data?.servers ?? []}
          onClose={close}
          onDone={done}
        />
      ) : null}
      {dialog?.kind === "delete" ? (
        <ConfirmDialog
          title={t("删除规则“{{name}}”？", { name: dialog.rule.name })}
          description={t("它的审计日志会一并删除，删除后无法恢复。")}
          confirmLabel={t("删除")}
          onClose={close}
          onConfirm={async () => {
            await auditRulesApi.delete(dialog.rule.id)
            done()
          }}
        />
      ) : null}
    </>
  )
}

function AuditRuleModal({
  rule,
  servers,
  onDone,
  onClose,
}: {
  rule?: AuditRule
  servers: { id: number; name: string }[]
  onDone: () => void
  onClose: () => void
}) {
  const id = useId()
  const [allServers, setAllServers] = useState(rule?.all_servers ?? true)
  return (
    <FormModal
      title={rule ? t("编辑审计规则") : t("新建审计规则")}
      onClose={onClose}
      onSubmit={async (values) => {
        const input = {
          name: values.text("name"),
          action: values.text("action") as AuditAction,
          matches: values.lines("match_rules"),
          all_servers: allServers,
          server_ids: values.list("server_ids").map(Number),
        }
        if (rule) await auditRulesApi.update(rule.id, input)
        else await auditRulesApi.create(input)
        onDone()
      }}
    >
      <InputField
        fieldClassName="sm:col-span-2"
        label={t("名称")}
        name="name"
        defaultValue={rule?.name}
        maxLength={64}
        required
      />
      <SelectField
        fieldClassName="sm:col-span-2"
        label={t("动作")}
        name="action"
        defaultValue={rule?.action ?? "block"}
      >
        <option value="log">{t("仅记录")}</option>
        <option value="block">{t("拦截")}</option>
        <option value="ban">{t("封禁")}</option>
      </SelectField>
      <TextareaField
        fieldClassName="sm:col-span-2"
        label={t("匹配规则（每行一条）")}
        name="match_rules"
        className="font-mono"
        rows={6}
        autoCapitalize="none"
        placeholder={"domain:example.com\ngeosite:netflix"}
        defaultValue={rule?.matches.join("\n")}
        aria-describedby={`${id}-matches`}
        required
      />
      <p
        id={`${id}-matches`}
        className="-mt-1 text-sm wrap-anywhere text-muted-foreground sm:col-span-2"
      >
        {t(
          "不写前缀时匹配包含该文字的域名，可用前缀：domain: full: regexp: geosite: ip: geoip: port:"
        )}
      </p>
      <SelectField
        fieldClassName="sm:col-span-2"
        label={t("作用范围")}
        value={allServers ? "all" : "selected"}
        onChange={(event) => setAllServers(event.target.value === "all")}
      >
        <option value="all">{t("全部节点")}</option>
        <option value="selected">{t("指定节点")}</option>
      </SelectField>
      {!allServers && (
        <MultiSelectField
          fieldClassName="sm:col-span-2"
          label={t("节点")}
          name="server_ids"
          options={servers.map(({ id, name }) => ({ value: id, label: name }))}
          defaultValues={rule?.server_ids}
        />
      )}
    </FormModal>
  )
}
