import { FormError } from "@goboard/shared/components/fields"
import { useAction } from "@goboard/shared/hooks/use-action"
import { FormValues } from "@goboard/shared/lib/form-values"
import { t } from "@goboard/shared/lib/i18n"
import { MailCheck } from "lucide-react"
import { useState, type FormEvent } from "react"
import { Link, Navigate } from "react-router"

import { signInApi } from "../../api/sign-in"
import { CaptchaField, useCaptcha } from "../../components/captcha"
import { useSiteConfig } from "../../site-config"
import { EzAuthShell } from "./auth-shell"
import { EzEmailField } from "./auth-form-fields"

export function EzMailLoginPage() {
  const config = useSiteConfig()
  const captcha = useCaptcha(config?.captcha)
  const { pending, error, run } = useAction()
  const [sentTo, setSentTo] = useState<string>()

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const email = new FormValues(event.currentTarget).text("email")
    void run(async () => {
      await signInApi.sendLoginLink(email, await captcha.token())
      setSentTo(email)
    })
  }

  if (config && !config.login_by_mail_link) {
    return <Navigate to="/login" replace />
  }

  return (
    <EzAuthShell
      title={t("邮件登录")}
      description={t("输入邮箱，我们会发送一封只能使用一次的登录邮件。")}
    >
      {sentTo ? (
        <div className="ez-auth-sent" role="status">
          <span className="ez-auth-sent-icon">
            <MailCheck aria-hidden />
          </span>
          <p className="wrap-anywhere">
            {t("如果 {{email}} 已注册，你会收到一封登录邮件。", {
              email: sentTo,
            })}
          </p>
        </div>
      ) : (
        <form className="ez-auth-form" onSubmit={handleSubmit}>
          <EzEmailField />
          <CaptchaField captcha={captcha} />
          <FormError>{error}</FormError>
          <button type="submit" className="ez-cta" disabled={pending}>
            {pending ? t("发送中…") : t("发送登录邮件")}
          </button>
        </form>
      )}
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
