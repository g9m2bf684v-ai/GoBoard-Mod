import { LoginForm } from "@goboard/shared/components/login-form"
import { t } from "@goboard/shared/lib/i18n"

import { auth } from "../api/client"

export function LoginPage() {
  return <LoginForm title={t("登录员工后台")} description={t("仅限被管理员设为员工的账号使用。")} auth={auth} />
}
