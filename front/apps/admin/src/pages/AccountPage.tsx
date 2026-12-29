import { Button } from "@goboard/shared/components/button"
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@goboard/shared/components/card"
import { PageHeader } from "@goboard/shared/components/page"
import { PasswordForm } from "@goboard/shared/components/password-form"
import { Preferences } from "@goboard/shared/components/preferences"
import { SessionList } from "@goboard/shared/components/session-list"
import { UnbindTelegramField } from "@goboard/shared/components/unbind-telegram-field"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { LogOut } from "lucide-react"
import { useState } from "react"
import { useNavigate } from "react-router"

import { accountApi } from "../api/account"
import { auth } from "../api/client"

export function AccountPage() {
  const profile = useQuery((signal) => accountApi.profile(signal), "", {
    retry: true,
  })
  // 修改密码会退出其他设备，需要重新读取列表
  const [passwordVersion, setPasswordVersion] = useState(0)
  const navigate = useNavigate()

  return (
    <>
      <PageHeader title={t("账号安全")} />
      <div className="grid max-w-5xl items-start gap-4 md:grid-cols-2">
        <div className="grid gap-4">
          <Card>
            <CardHeader>
              <CardTitle>
                <h2>{t("外观与语言")}</h2>
              </CardTitle>
            </CardHeader>
            <CardContent className="flex flex-wrap items-center gap-2">
              <Preferences />
              <Button
                variant="outline"
                className="ms-auto"
                onClick={() => void navigate("/logout")}
              >
                <LogOut />
                {t("退出")}
              </Button>
            </CardContent>
          </Card>
          <PasswordForm
            auth={auth}
            onSaved={() => {
              setPasswordVersion(passwordVersion + 1)
              profile.reload()
            }}
          >
            <UnbindTelegramField
              account={profile}
              name="unbind_telegram"
              defaultChecked
            />
          </PasswordForm>
        </div>
        <SessionList key={passwordVersion} auth={auth} />
      </div>
    </>
  )
}
