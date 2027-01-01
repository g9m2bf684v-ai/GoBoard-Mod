import { FormError } from "@goboard/shared/components/fields"
import { Toast } from "@goboard/shared/components/toast"
import { useAction } from "@goboard/shared/hooks/use-action"
import { FormValues } from "@goboard/shared/lib/form-values"
import { t } from "@goboard/shared/lib/i18n"
import { Password } from "@goboard/shared/lib/password"
import { ArrowRight } from "lucide-react"
import type { FormEvent } from "react"
import { Link, Navigate, useNavigate } from "react-router"

import { signInApi } from "../../api/sign-in"
import { CaptchaField, useCaptcha } from "../../components/captcha"
import { useSiteConfig } from "../../site-config"
import { EzAuthShell } from "./auth-shell"
import { EzPasswordField } from "./auth-fields"
import { EzEmailCodeField, EzEmailField } from "./auth-form-fields"

export function EzForgotPasswordPage() {
  const config = useSiteConfig()
  const captcha = useCaptcha(config?.captcha)
  const navigate = useNavigate()
  const { pending, error, setError, run } = useAction()

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const values = new FormValues(event.currentTarget)
    const password = values.raw("password")
    const problem = Password.problem(password, values.raw("confirmation"))
    if (problem) {
      setError(problem)
      return
    }
    void run(async () => {
      await signInApi.resetPassword(
        values.text("email"),
        values.text("email_code"),
        password
      )
      Toast.success(t("密码已重置，请重新登录"))
      void navigate("/login", { replace: true })
    })
  }

  if (config && !config.password_reset_enabled) {
    return <Navigate to="/login" replace />
  }

  return (
    <EzAuthShell
      title={t("重置密码")}
      description={t("输入注册邮箱，我们会发送验证码。")}
    >
      <form className="ez-auth-form" onSubmit={handleSubmit}>
        <EzEmailField />
        <CaptchaField captcha={captcha} />
        <EzEmailCodeField purpose="reset_password" captcha={captcha} />
        <EzPasswordField
          label={t("新密码")}
          name="password"
          autoComplete="new-password"
          placeholder={t("请输入新密码")}
          required
        />
        <EzPasswordField
          label={t("确认密码")}
          name="confirmation"
          autoComplete="new-password"
          placeholder={t("请再次输入密码")}
          required
        />
        <FormError>{error}</FormError>
        <button type="submit" className="ez-cta" disabled={pending}>
          {pending ? (
            t("提交中…")
          ) : (
            <>
              {t("重置密码")}
              <ArrowRight aria-hidden className="size-4" />
            </>
          )}
        </button>
      </form>
      <div className="ez-auth-switch">
        <p>
          {t("想起密码了？")}{" "}
          <Link to="/login" className="ez-auth-link">
            {t("返回登录")}
          </Link>
        </p>
      </div>
    </EzAuthShell>
  )
}
