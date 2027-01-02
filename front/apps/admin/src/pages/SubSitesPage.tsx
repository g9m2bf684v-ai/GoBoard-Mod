import { ActionMenu } from "@goboard/shared/components/action-menu"
import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { ConfirmDialog, FormModal } from "@goboard/shared/components/dialog"
import {
  CheckboxField,
  InputField,
  MultiSelectField,
  SwitchField,
} from "@goboard/shared/components/fields"
import { PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { Badge } from "@goboard/shared/components/status-badge"
import { Toast } from "@goboard/shared/components/toast"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { ApiError } from "@goboard/shared/lib/api-client"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import { plansApi } from "../api/plans"
import {
  emptySubSitePermissions,
  subSitesApi,
  type SubSite,
  type SubSitePermissions,
} from "../api/sub-sites"

const permissionLabels: Record<
  Exclude<keyof SubSitePermissions, "allowed_plan_ids">,
  string
> = {
  custom_plan: t("修改价格"),
  custom_order: t("审核 / 分配订单"),
  custom_describe_plan: t("修改套餐信息"),
  custom_email_password: t("修改邮箱 / 密码"),
  custom_traffic: t("修改流量"),
  custom_expired: t("修改到期时间"),
  custom_plan_id: t("修改订阅套餐"),
  custom_status: t("封禁 / 解封账号"),
  custom_speed_device: t("修改限速 / 设备数"),
  custom_delete_user: t("删除用户"),
  custom_subscribe_url: t("使用独立订阅链接（预留）"),
  custom_ticket: t("工单管理菜单"),
  custom_notice: t("公告管理菜单"),
}

type SubSiteDialog =
  | { kind: "create" }
  | { kind: "edit" | "delete"; site: SubSite }

export function SubSitesPage() {
  const query = useQuery(async (signal) => {
    const [sites, plans] = await Promise.all([
      subSitesApi.list(signal),
      plansApi.list(signal),
    ])
    return { sites, plans }
  })
  const [dialog, setDialog] = useState<SubSiteDialog>()
  const close = () => setDialog(undefined)

  async function toggle(site: SubSite) {
    try {
      await subSitesApi.setEnabled(site.id, !site.enabled)
      query.reload()
    } catch (error) {
      Toast.error(ApiError.messageOf(error))
    }
  }

  return (
    <>
      <PageHeader
        title={t("子网站管理")}
        description={t(
          "为员工绑定独立域名与后台路径。子站只使用员工现有的 inviter_id 客户范围，不增加任何跨员工访问权限。"
        )}
      >
        <Button onClick={() => setDialog({ kind: "create" })}>
          {t("添加子站")}
        </Button>
      </PageHeader>
      <QueryView query={query}>
        {({ sites, plans }) => (
          <DataList
            label={t("子网站管理")}
            rows={sites}
            rowKey={(site) => site.id}
            empty={t("暂无子网站")}
            columns={[
              {
                header: t("员工邮箱"),
                cell: (site) => site.staff_email,
              },
              {
                header: t("子站域名"),
                long: true,
                cell: (site) => (
                  <a
                    href={`https://${site.domain}/${site.staff_path}/`}
                    target="_blank"
                    rel="noreferrer"
                    className="text-primary hover:underline"
                  >
                    {site.domain}
                  </a>
                ),
              },
              {
                header: t("员工后台路径"),
                cell: (site) => (
                  <a
                    href={`https://${site.domain}/${site.staff_path}/`}
                    target="_blank"
                    rel="noreferrer"
                    className="text-primary hover:underline"
                  >
                    /{site.staff_path}
                  </a>
                ),
              },
              {
                header: t("佣金比例"),
                cell: (site) => `${site.commission_percent}%`,
              },
              {
                header: t("用户数", { context: "item" }),
                cell: (site) => site.total_users,
              },
              {
                header: t("状态"),
                cell: (site) => (
                  <Badge tone={site.enabled ? "good" : "neutral"}>
                    {site.enabled ? t("启用") : t("停用")}
                  </Badge>
                ),
              },
              {
                header: t("可售套餐"),
                long: true,
                cell: (site) =>
                  site.permissions.allowed_plan_ids.length === 0
                    ? t("未限制")
                    : plans
                        .filter(({ id }) =>
                          site.permissions.allowed_plan_ids.includes(id)
                        )
                        .map(({ name }) => name)
                        .join("、"),
              },
            ]}
            actions={(site) => (
              <ActionMenu
                label={t("更多操作 {{name}}", { name: site.domain })}
                actions={[
                  {
                    label: site.enabled ? t("停用") : t("启用"),
                    onSelect: () => void toggle(site),
                  },
                  {
                    label: t("编辑"),
                    onSelect: () => setDialog({ kind: "edit", site }),
                  },
                  {
                    label: t("删除"),
                    destructive: true,
                    onSelect: () => setDialog({ kind: "delete", site }),
                  },
                ]}
              />
            )}
          />
        )}
      </QueryView>
      {dialog?.kind === "create" || dialog?.kind === "edit" ? (
        <SubSiteModal
          site={dialog.kind === "edit" ? dialog.site : undefined}
          plans={query.data?.plans ?? []}
          onClose={close}
          onDone={() => {
            close()
            query.reload()
          }}
        />
      ) : null}
      {dialog?.kind === "delete" ? (
        <ConfirmDialog
          title={t("删除子站“{{domain}}”？", {
            domain: dialog.site.domain,
          })}
          description={t(
            "员工账号与客户数据不会删除，只撤销这个子站的域名与后台路径。"
          )}
          confirmLabel={t("删除")}
          onClose={close}
          onConfirm={async () => {
            await subSitesApi.delete(dialog.site.id)
            close()
            query.reload()
          }}
        />
      ) : null}
    </>
  )
}

function SubSiteModal({
  site,
  plans,
  onDone,
  onClose,
}: {
  site?: SubSite
  plans: { id: number; name: string }[]
  onDone: () => void
  onClose: () => void
}) {
  const permissions = site?.permissions ?? emptySubSitePermissions
  return (
    <FormModal
      title={site ? t("编辑子站") : t("添加子站")}
      className="sm:max-w-2xl"
      onClose={onClose}
      onSubmit={async (values) => {
        const input = {
          staff_email: values.text("staff_email"),
          domain: values.text("domain"),
          staff_path: values.text("staff_path"),
          enabled: values.checked("enabled"),
          commission_percent: values.number("commission_percent"),
          permissions: {
            ...Object.fromEntries(
              Object.keys(permissionLabels).map((key) => [
                key,
                values.checked(key),
              ])
            ),
            allowed_plan_ids: values.list("allowed_plan_ids").map(Number),
          } as SubSitePermissions,
        }
        if (site) await subSitesApi.update(site.id, input)
        else await subSitesApi.create(input)
        onDone()
      }}
    >
      <InputField
        label={t("员工邮箱")}
        name="staff_email"
        type="email"
        defaultValue={site?.staff_email}
        placeholder="staff@example.com"
        required
      />
      <InputField
        label={t("子站域名")}
        name="domain"
        defaultValue={site?.domain}
        placeholder="sub.example.com"
        autoCapitalize="none"
        required
      />
      <InputField
        label={t("员工后台路径")}
        name="staff_path"
        defaultValue={site?.staff_path}
        placeholder="staff01"
        autoCapitalize="none"
        maxLength={32}
        required
      />
      <InputField
        label={t("佣金比例（%）")}
        name="commission_percent"
        type="number"
        min={0}
        max={100}
        defaultValue={site?.commission_percent ?? 0}
        required
      />
      <SwitchField
        label={t("启用子站")}
        name="enabled"
        defaultChecked={site?.enabled ?? true}
      />
      <section
        aria-label={t("员工权限")}
        className="grid gap-2 sm:col-span-2"
      >
        <h3 className="mb-1 w-full min-w-fit text-sm font-medium whitespace-nowrap">
          {t("员工权限")}
        </h3>
        <div className="grid gap-1 sm:grid-cols-2">
          {Object.entries(permissionLabels).map(([key, label]) => (
            <CheckboxField
              key={key}
              label={label}
              name={key}
              defaultChecked={
                permissions[key as keyof SubSitePermissions] === true
              }
            />
          ))}
        </div>
        <p className="text-xs text-muted-foreground">
          {t(
            "这些权限保存在子站配置中，供后续员工功能使用；当前员工端仍只展示 inviter_id 范围内的客户与设备。"
          )}
        </p>
      </section>
      <MultiSelectField
        fieldClassName="sm:col-span-2"
        label={t("可售套餐")}
        name="allowed_plan_ids"
        options={plans.map(({ id, name }) => ({ value: id, label: name }))}
        defaultValues={permissions.allowed_plan_ids}
      />
    </FormModal>
  )
}
