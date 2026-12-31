import { Button } from "@goboard/shared/components/button"
import { Card, CardContent, CardHeader, CardTitle } from "@goboard/shared/components/card"
import { CopyButton } from "@goboard/shared/components/copy-button"
import { EmptyState } from "@goboard/shared/components/empty-state"
import { PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { Badge } from "@goboard/shared/components/status-badge"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { msg, t } from "@goboard/shared/lib/i18n"
import { Globe2, RefreshCw } from "lucide-react"
import { Link } from "react-router"

import { staffApi, type StaffSubSite, type SubSitePermissions } from "../api/staff"
import { inviteLink } from "../invite-link"

const permissionLabels: Array<[keyof Omit<SubSitePermissions, "allowed_plan_ids">, string]> = [
  ["custom_plan", msg("自定义套餐")],
  ["custom_order", msg("自定义订单")],
  ["custom_describe_plan", msg("自定义套餐描述")],
  ["custom_email_password", msg("自定义邮箱密码")],
  ["custom_traffic", msg("自定义流量")],
  ["custom_expired", msg("自定义到期时间")],
  ["custom_plan_id", msg("自定义套餐 ID")],
  ["custom_status", msg("自定义状态")],
  ["custom_speed_device", msg("自定义速度与设备")],
  ["custom_delete_user", "删除用户"],
  ["custom_subscribe_url", msg("自定义订阅地址")],
  ["custom_ticket", msg("自定义工单")],
  ["custom_notice", msg("自定义公告")],
]

function staffURL(site: StaffSubSite) {
  if (site.staff_path) {
    if (site.domain) return `https://${site.domain}/${site.staff_path}/`
    return `${window.location.origin}/${site.staff_path}/`
  }
  return site.domain ? `https://${site.domain}/` : ""
}

export function SubSitesPage() {
  const sites = useQuery((signal) => staffApi.subSites(signal), "")
  const invites = useQuery((signal) => staffApi.invites(signal), "")
  const code = invites.data?.codes?.find((item) => !item.used)?.code
  const link = inviteLink(invites.data?.site_url, code)

  return (
    <>
      <PageHeader title={t("子站点 / 域名")}>
        <Button variant="outline" onClick={sites.reload}>
          <RefreshCw />
          {t("刷新")}
        </Button>
      </PageHeader>
      <p className="mb-4 text-sm text-muted-foreground">
        {t("员工子站只服务于员工后台；邀请链接使用主站用户入口。")}
      </p>
      <QueryView query={sites}>
        {(items) =>
          items.length === 0 ? (
            <EmptyState
              action={<Button render={<Link to="/" />}>{t("返回仪表盘")}</Button>}
            >
              {t("暂无子站点，请联系管理员开通。")}
            </EmptyState>
          ) : (
            <div className="grid gap-4">
              {items.map((site) => {
                const enabledPermissions = permissionLabels
                  .filter(([key]) => site.permissions[key])
                  .map(([, label]) => t(label))
                const url = staffURL(site)
                return (
                  <Card key={site.id}>
                    <CardHeader>
                      <CardTitle className="flex min-w-0 items-center gap-2">
                        <Globe2 className="size-4 shrink-0" />
                        <span className="min-w-0 truncate">
                          {site.domain || site.staff_path || t("未设置域名")}
                        </span>
                        {site.enabled ? (
                          <Badge tone="good">{t("已启用")}</Badge>
                        ) : (
                          <Badge tone="neutral">{t("已停用")}</Badge>
                        )}
                      </CardTitle>
                    </CardHeader>
                    <CardContent className="grid gap-3 text-sm">
                      <div className="grid grid-cols-2 gap-3">
                        <div>
                          <p className="text-xs text-muted-foreground">{t("员工入口")}</p>
                          <p className="mt-0.5 break-all">
                            {url || t("未配置")}
                          </p>
                        </div>
                        <div>
                          <p className="text-xs text-muted-foreground">{t("客户数")}</p>
                          <p className="mt-0.5">{site.total_users}</p>
                        </div>
                        <div>
                          <p className="text-xs text-muted-foreground">{t("佣金比例")}</p>
                          <p className="mt-0.5">{site.commission_percent}%</p>
                        </div>
                        <div>
                          <p className="text-xs text-muted-foreground">{t("子站路径")}</p>
                          <p className="mt-0.5">{site.staff_path || "—"}</p>
                        </div>
                      </div>
                      {url && <CopyButton text={url} label={t("复制员工入口")} />}
                      <div className="flex flex-wrap gap-2 border-t pt-3">
                        {link ? (
                          <CopyButton text={link} label={t("复制邀请链接")} />
                        ) : (
                          <Button variant="outline" render={<Link to="/" />}>
                            {t("生成邀请链接")}
                          </Button>
                        )}
                      </div>
                      <div>
                        <p className="text-xs text-muted-foreground">{t("站点权限")}</p>
                        {site.permissions.allowed_plan_ids.length > 0 && (
                          <p className="mt-1 text-xs text-muted-foreground">
                            {t("限定套餐 ID")}:{" "}
                            {site.permissions.allowed_plan_ids.join(", ")}
                          </p>
                        )}
                        <div className="mt-1 flex flex-wrap gap-1.5">
                          {enabledPermissions.length > 0 ? (
                            enabledPermissions.map((label) => (
                              <Badge key={label} tone="neutral">
                                {label}
                              </Badge>
                            ))
                          ) : (
                            <span className="text-xs text-muted-foreground">{t("无额外权限")}</span>
                          )}
                        </div>
                      </div>
                    </CardContent>
                  </Card>
                )
              })}
            </div>
          )
        }
      </QueryView>
    </>
  )
}
