import { Button } from "@goboard/shared/components/button"
import { Card, CardContent, CardHeader, CardTitle } from "@goboard/shared/components/card"
import { CopyButton } from "@goboard/shared/components/copy-button"
import { DateTimeText, PageHeader } from "@goboard/shared/components/page"
import { PasswordForm } from "@goboard/shared/components/password-form"
import { Preferences } from "@goboard/shared/components/preferences"
import { QueryView } from "@goboard/shared/components/query-view"
import { SessionList } from "@goboard/shared/components/session-list"
import { Badge } from "@goboard/shared/components/status-badge"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { LogOut } from "lucide-react"
import { useNavigate } from "react-router"

import { auth } from "../api/client"
import { staffApi } from "../api/staff"
import { inviteLink } from "../invite-link"

export function AccountPage() {
  const navigate = useNavigate()
  const profile = useQuery((signal) => auth.profile(signal), "")
  const invites = useQuery((signal) => staffApi.invites(signal), "")
  const code = invites.data?.codes?.find((item) => !item.used)?.code
  const link = inviteLink(invites.data?.site_url, code)

  return (
    <>
      <PageHeader title={t("账号")} />
      <div className="grid items-start gap-4 md:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>{t("账号信息")}</CardTitle>
          </CardHeader>
          <CardContent className="grid gap-3 text-sm">
            <QueryView query={profile}>
              {(data) => (
                <>
                  <div className="flex flex-wrap items-center gap-2">
                    <Badge tone="primary">{t("员工")}</Badge>
                    <bdi className="min-w-0 break-all">{data.email}</bdi>
                  </div>
                  <p className="text-muted-foreground">
                    {t("加入时间")} <DateTimeText iso={data.created_at} />
                  </p>
                </>
              )}
            </QueryView>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>{t("邀请与佣金")}</CardTitle>
          </CardHeader>
          <CardContent className="grid gap-3 text-sm">
            <QueryView query={invites}>
              {(data) => (
                <>
                  <p>
                    {t("佣金比例")} <span className="font-medium">{data.commission_rate}%</span>
                  </p>
                  <p className="text-muted-foreground">
                    {t("邀请用户")} {data.invitee_count} · {t("累计佣金")}{" "}
                    {Money.format(data.earned)}
                  </p>
                  {link && <CopyButton text={link} label={t("复制邀请链接")} />}
                </>
              )}
            </QueryView>
          </CardContent>
        </Card>

        <PasswordForm auth={auth} onSaved={() => undefined} />
        <SessionList auth={auth} />

        <Card>
          <CardHeader>
            <CardTitle>{t("界面")}</CardTitle>
          </CardHeader>
          <CardContent className="flex flex-wrap items-start gap-2">
            <Preferences />
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>{t("登录")}</CardTitle>
          </CardHeader>
          <CardContent>
            <Button
              variant="outline"
              onClick={() => {
                auth.logout()
                navigate("/login")
              }}
            >
              <LogOut />
              {t("退出登录")}
            </Button>
          </CardContent>
        </Card>
      </div>
    </>
  )
}
