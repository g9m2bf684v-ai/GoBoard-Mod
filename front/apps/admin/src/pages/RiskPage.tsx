import { ActionMenu } from "@goboard/shared/components/action-menu"
import { Button } from "@goboard/shared/components/button"
import { Card, CardContent, CardHeader, CardTitle } from "@goboard/shared/components/card"
import { DataList } from "@goboard/shared/components/data-list"
import { ConfirmDialog } from "@goboard/shared/components/dialog"
import { FormError, InputField, SelectField, SwitchField } from "@goboard/shared/components/fields"
import { PageHeader } from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { SearchForm } from "@goboard/shared/components/search-form"
import { Select } from "@goboard/shared/components/select"
import { Badge } from "@goboard/shared/components/status-badge"
import { Tabs } from "@goboard/shared/components/tabs"
import { TagsField } from "@goboard/shared/components/tags-field"
import { Toast } from "@goboard/shared/components/toast"
import { useAction } from "@goboard/shared/hooks/use-action"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { ApiError } from "@goboard/shared/lib/api-client"
import { FormValues } from "@goboard/shared/lib/form-values"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import { riskApi, type BlacklistItem } from "../api/risk"
import { settingsApi, type Settings } from "../api/settings"
import { useListParams } from "../use-list-params"
import { NumberField, Section, SettingsForm } from "./settings/SettingsForm"

export function RiskPage() {
  const settings = useQuery((signal) => settingsApi.get(signal), "")
  return (
    <>
      <PageHeader title={t("风控中心")} />
      <QueryView query={settings}>
        {(s) => (
          <Tabs
            label={t("风控中心")}
            tabs={[
              {
                value: "rules",
                label: t("规则设置"),
                content: () => <RiskSettingsForm settings={s.risk} />,
              },
              {
                value: "blacklist",
                label: t("IP 黑名单"),
                content: () => <Blacklist />,
              },
              {
                value: "activity",
                label: t("活动记录"),
                content: () => <Activity />,
              },
            ]}
          />
        )}
      </QueryView>
    </>
  )
}

function RiskSettingsForm({ settings }: { settings: Settings["risk"] }) {
  return (
    <SettingsForm group="risk" settings={settings} onSaved={() => undefined}>
      {(fields) => (
        <>
          <Section title={t("拦截")}>
            <SwitchField label={t("启用黑名单")} {...fields.checked("enabled")} />
            <SelectField
              label={t("拦截状态码")}
              {...fields.select("block_status_code")}
            >
              <option value={403}>403 Forbidden</option>
              <option value={444}>444 Close connection</option>
            </SelectField>
          </Section>
          <Section title={t("订阅自动封禁")}>
            <SwitchField
              label={t("启用异常 UA 自动封禁")}
              {...fields.checked("auto_ban_enabled")}
            />
            <NumberField
              label={t("不同用户阈值")}
              {...fields.value("auto_ban_threshold")}
              min={2}
              max={100}
            />
            <NumberField
              label={t("窗口秒数")}
              {...fields.value("auto_ban_window_seconds")}
              min={10}
              max={2592000}
            />
            <NumberField
              label={t("封禁时长（秒，0 为永久）")}
              {...fields.value("auto_ban_seconds")}
              min={0}
              max={2592000}
            />
          </Section>
          <Section title={t("登录扫描")}>
            <SwitchField
              label={t("启用登录扫描")}
              {...fields.checked("login_scan_enabled")}
            />
            <NumberField
              label={t("不同账号阈值")}
              {...fields.value("login_scan_threshold")}
              min={2}
              max={100}
            />
            <NumberField
              label={t("登录扫描窗口秒数")}
              {...fields.value("login_scan_window_seconds")}
              min={10}
              max={2592000}
            />
          </Section>
          <Section title={t("UA 与白名单")}>
            <TagsField
              fieldClassName="sm:col-span-2"
              label={t("常用 User-Agent 关键词")}
              {...fields.list("common_user_agents")}
            />
            <TagsField
              fieldClassName="sm:col-span-2"
              label={t("IP 白名单（IP 或 CIDR）")}
              {...fields.list("ip_allowlist")}
            />
          </Section>
          <Section title={t("活动记录")}>
            <SwitchField
              label={t("记录登录与订阅活动")}
              {...fields.checked("activity_enabled")}
            />
            <NumberField
              label={t("保留天数")}
              {...fields.value("activity_retention_days")}
              min={1}
              max={365}
            />
          </Section>
        </>
      )}
    </SettingsForm>
  )
}

function Blacklist() {
  const { page, setPage } = useListParams()
  const query = useQuery(
    (signal) => riskApi.blacklist(page, signal),
    page.toString()
  )
  const { pending, error, run } = useAction()
  const [removing, setRemoving] = useState<BlacklistItem>()

  return (
    <>
      <Card className="mb-4">
        <CardHeader>
          <CardTitle>
            <h2>{t("添加 IP / CIDR")}</h2>
          </CardTitle>
        </CardHeader>
        <CardContent>
          <form
            className="grid gap-3 sm:grid-cols-[minmax(0,1fr)_minmax(0,2fr)_auto] sm:items-end"
            onSubmit={(event) => {
              event.preventDefault()
              const form = event.currentTarget
              const values = new FormValues(form)
              void run(async () => {
                await riskApi.addBlacklist(values.text("ip"), values.text("reason"))
                form.reset()
                query.reload()
              })
            }}
          >
            <InputField label={t("IP 或 CIDR")} name="ip" placeholder="203.0.113.5" required />
            <InputField label={t("原因")} name="reason" placeholder={t("管理员手动封禁")} />
            <Button type="submit" disabled={pending}>
              {t("添加")}
            </Button>
          </form>
          <FormError>{error && ApiError.messageOf(error)}</FormError>
        </CardContent>
      </Card>
      <QueryView query={query}>
        {(data) => (
          <>
            <DataList
              label={t("IP 黑名单")}
              rows={data.items}
              rowKey={(row) => row.id}
              empty={t("黑名单为空")}
              columns={[
                {
                  header: t("IP"),
                  cell: (row) => (
                    <div className="min-w-0">
                      <p className="font-mono wrap-anywhere">{row.ip}</p>
                      <p className="text-xs text-muted-foreground">{row.ip_region || t("未知")}</p>
                    </div>
                  ),
                  long: true,
                },
                {
                  header: t("来源"),
                  cell: (row) => <Badge tone={row.source === "manual" ? "neutral" : "warning"}>{row.source}</Badge>,
                },
                {
                  header: t("命中次数"),
                  cell: (row) => row.hit_count,
                },
                {
                  header: t("原因"),
                  cell: (row) => row.reason,
                  long: true,
                },
                {
                  header: t("到期"),
                  cell: (row) => row.expires_at ?? t("永久"),
                },
              ]}
              actions={(row) => (
                <ActionMenu
                  label={t("更多操作 {{name}}", { name: row.ip })}
                  actions={[
                    { label: t("解封"), onSelect: () => setRemoving(row) },
                  ]}
                />
              )}
            />
            <Pagination
              page={page}
              total={data.total}
              onChange={(update) => setPage(update)}
            />
          </>
        )}
      </QueryView>
      {removing && (
        <ConfirmDialog
          title={t("解封该 IP？")}
          description={t("会同时清空该 IP/CIDR 的 RAM 计数，之后不再拦截。")}
          confirmLabel={t("解封")}
          onClose={() => setRemoving(undefined)}
          onConfirm={async () => {
            try {
              await riskApi.removeBlacklist(removing.id)
              Toast.success(t("已解封"))
              setRemoving(undefined)
              query.reload()
            } catch (error) {
              Toast.error(ApiError.messageOf(error))
            }
          }}
        />
      )}
    </>
  )
}

function Activity() {
  const { page, setPage, params, setFilter, setFilters } = useListParams()
  const [ip, setIp] = useState(params.get("ip") ?? "")
  const event = params.get("event") ?? ""
  const query = useQuery(
    (signal) =>
      riskApi.activities(
        page,
        { event, ip, user_id: params.get("user_id") ?? "" },
        signal
      ),
    `${page.toString()}|${event}|${ip}|${params.get("user_id") ?? ""}`
  )
  return (
    <>
      <div className="mb-4 flex flex-wrap items-end gap-2">
        <SearchForm
          className="min-w-64 flex-1"
          label={t("IP 地址")}
          value={ip}
          onSearch={(value) => {
            setIp(value)
            setFilter("ip", value)
          }}
        />
        <Select
          aria-label={t("事件")}
          value={event}
          onChange={(event) => setFilter("event", event.target.value)}
        >
          <option value="">{t("全部事件")}</option>
          <option value="login">{t("登录")}</option>
          <option value="subscription">{t("订阅")}</option>
        </Select>
        <Button
          variant="outline"
          onClick={() => {
            setIp("")
            setFilters({ ip: "", event: "", user_id: "" })
          }}
        >
          {t("清除筛选")}
        </Button>
      </div>
      <QueryView query={query}>
        {(data) => (
          <>
            <DataList
              label={t("活动记录")}
              rows={data.items}
              rowKey={(row) => row.id}
              empty={t("暂无活动记录")}
              columns={[
                {
                  header: t("事件"),
                  cell: (row) => <Badge tone="neutral">{row.event_type}</Badge>,
                },
                {
                  header: t("用户 ID"),
                  cell: (row) => row.user_id ?? "-",
                },
                {
                  header: t("IP / 归属地"),
                  cell: (row) => (
                    <div className="min-w-0">
                      <p className="font-mono wrap-anywhere">{row.ip_address}</p>
                      <p className="text-xs text-muted-foreground">{row.ip_region || t("未知")}</p>
                    </div>
                  ),
                  long: true,
                },
                {
                  header: t("Raw UA"),
                  cell: (row) => (
                    <span className="block max-w-96 break-all text-xs">{row.raw_ua}</span>
                  ),
                  long: true,
                },
                {
                  header: t("次数"),
                  cell: (row) => row.times,
                },
                {
                  header: t("最近发生"),
                  cell: (row) => row.last_at,
                },
              ]}
            />
            <Pagination
              page={page}
              total={data.total}
              onChange={(update) => setPage(update)}
            />
          </>
        )}
      </QueryView>
    </>
  )
}
