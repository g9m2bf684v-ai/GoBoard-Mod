import { PageHeader } from "@goboard/shared/components/page"
import { PasswordForm } from "@goboard/shared/components/password-form"
import { SessionList } from "@goboard/shared/components/session-list"
import { t } from "@goboard/shared/lib/i18n"

import { auth } from "../api/client"

export function AccountPage() {
  return (
    <>
      <PageHeader title={t("账号")} />
      <div className="grid items-start gap-4 md:grid-cols-2">
        <PasswordForm auth={auth} onSaved={() => undefined} />
        <SessionList auth={auth} />
      </div>
    </>
  )
}
