import { Button } from "@goboard/shared/components/button"
import { Card, CardContent, CardHeader, CardTitle } from "@goboard/shared/components/card"
import { CopyButton } from "@goboard/shared/components/copy-button"
import { PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { StatCard } from "@goboard/shared/components/stat-card"
import { Toast } from "@goboard/shared/components/toast"
import { useAction } from "@goboard/shared/hooks/use-action"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { ApiError } from "@goboard/shared/lib/api-client"
import { t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { Coins, Link2, MessageSquare, ShoppingCart, Users, Wallet } from "lucide-react"
import { Link } from "react-router"

import { staffApi } from "../api/staff"
import { inviteLink } from "../invite-link"

export function DashboardPage() {
  const dashboard = useQuery((signal) => staffApi.dashboard(signal), "")
  const { pending, run } = useAction()

  async function generateInvite(reload: () => void) {
    try {
      await staffApi.generateInvite()
      Toast.success(t("已生成新的邀请码"))
      reload()
    } catch (error) {
      Toast.error(ApiError.messageOf(error))
    }
  }

  return (
    <>
      <PageHeader title={t("仪表盘")} />
      <QueryView query={dashboard}>
        {(data) => {
          const link = inviteLink(data.site_url, data.invite_code)
          return (
            <div className="grid gap-5">
              <ul className="grid grid-cols-2 gap-3 md:gap-4 xl:grid-cols-4">
                <StatCard
                  icon={Users}
                  label={t("我的客户数")}
                  value={data.total_clients}
                  hint={`${t("今日新增")} ${data.new_today} · ${t("本月新增")} ${data.new_this_month}`}
                />
                <StatCard
                  icon={Link2}
                  label={t("有效订阅")}
                  value={data.active_clients}
                  hint={`${t("邀请用户")} ${data.invitee_count}`}
                />
                <StatCard
                  icon={Coins}
                  label={t("本月业绩")}
                  value={Money.format(data.month_revenue)}
                  hint={`${t("累计业绩")} ${Money.format(data.total_revenue)}`}
                />
                <StatCard
                  icon={Wallet}
                  label={t("可提现佣金")}
                  value={Money.format(data.commission_balance)}
                  hint={`${t("待结算")} ${Money.format(data.commission_pending)}`}
                />
              </ul>

              <div className="grid gap-4 lg:grid-cols-[minmax(0,1.5fr)_minmax(0,1fr)]">
                <Card>
                  <CardHeader>
                    <CardTitle>{t("专属邀请链接")}</CardTitle>
                  </CardHeader>
                  <CardContent className="grid gap-3">
                    {link ? (
                      <div className="flex min-w-0 flex-wrap items-center gap-2 rounded-lg border bg-muted/30 px-3 py-2">
                        <Link2 className="size-4 shrink-0 text-muted-foreground" />
                        <code className="min-w-0 flex-1 break-all text-xs">
                          {link}
                        </code>
                        <CopyButton text={link} label={t("复制链接")} />
                      </div>
                    ) : (
                      <p className="text-sm text-muted-foreground">
                        {t("还没有可用的邀请码，请先生成一个。")}
                      </p>
                    )}
                    <div className="flex flex-wrap gap-2">
                      <Button
                        disabled={pending || data.code_limit === 0}
                        onClick={() => void run(() => generateInvite(dashboard.reload))}
                      >
                        <Link2 />
                        {t("生成新的邀请链接")}
                      </Button>
                      <Button variant="outline" render={<Link to="/clients" />}>
                        <Users />
                        {t("查看我的客户")}
                      </Button>
                    </div>
                    <p className="text-xs text-muted-foreground">
                      {t("邀请码数量上限：{{limit}}。", {
                        limit: data.code_limit,
                      })}
                    </p>
                  </CardContent>
                </Card>

                <Card>
                  <CardHeader>
                    <CardTitle>{t("快捷操作")}</CardTitle>
                  </CardHeader>
                  <CardContent className="grid gap-2">
                    <Button
                      variant="outline"
                      className="justify-start"
                      render={<Link to="/orders" />}
                    >
                      <ShoppingCart />
                      {t("查看最新订单")}
                      {data.pending_orders > 0 && (
                        <span className="ms-auto rounded-full bg-muted px-2 text-xs text-muted-foreground">
                          {data.pending_orders}
                        </span>
                      )}
                    </Button>
                    <Button
                      variant="outline"
                      className="justify-start"
                      render={<Link to="/tickets?status=waiting" />}
                    >
                      <MessageSquare />
                      {t("处理待回复工单")}
                      {data.waiting_tickets > 0 && (
                        <span className="ms-auto rounded-full bg-primary px-2 text-xs text-primary-foreground">
                          {data.waiting_tickets}
                        </span>
                      )}
                    </Button>
                  </CardContent>
                </Card>
              </div>
            </div>
          )
        }}
      </QueryView>
    </>
  )
}
