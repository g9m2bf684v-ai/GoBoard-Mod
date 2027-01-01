import { FormError } from "@goboard/shared/components/fields"
import { useAction } from "@goboard/shared/hooks/use-action"
import { FormValues } from "@goboard/shared/lib/form-values"
import { t } from "@goboard/shared/lib/i18n"
import { ArrowRight, Mail } from "lucide-react"
import { useId, useState, type FormEvent } from "react"
import { Link } from "react-router"

import { auth } from "../../api/client"
import { useSiteConfig } from "../../site-config"
import { EzAuthShell } from "./auth-shell"
import { EzAuthField, EzPasswordField } from "./auth-fields"
import { EzThirdPartyLogin } from "./third-party"

// 仅用于下次登录时预填邮箱，不改变 GoBoard 的登录令牌和会话有效期。
const REMEMBERED_EMAIL = "goboard.login.email"

export function EzLoginPage() {
  const config = useSiteConfig()
  const { pending, error, run } = useAction()
  const rememberId = useId()
  const [remember, setRemember] = useState(true)
  const [savedEmail] = useState(
    () => localStorage.getItem(REMEMBERED_EMAIL) ?? ""
  )

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const values = new FormValues(event.currentTarget)
    const email = values.text("email")
    if (remember) localStorage.setItem(REMEMBERED_EMAIL, email)
    else localStorage.removeItem(REMEMBERED_EMAIL)
    void run(() =>
      auth.login({
        email,
        password: values.raw("password"),
      })
    )
  }

  const subtitle =
    config?.description ||
    t("欢迎回来，登录 {{name}} 继续管理订阅。", {
      name: config?.name ?? "GoBoard",
    })

  return (
    <EzAuthShell title={t("登录")} description={subtitle}>
      <form className="ez-auth-form" onSubmit={handleSubmit}>
        <EzAuthField
          label={t("邮箱")}
          icon={Mail}
          name="email"
          type="email"
          inputMode="email"
          autoComplete="username"
          defaultValue={savedEmail}
          placeholder={t("请输入邮箱")}
          required
        />
        <EzPasswordField
          label={t("密码")}
          name="password"
          autoComplete="current-password"
          placeholder={t("请输入密码")}
          required
        />
        <div className="ez-auth-options">
          <label
            htmlFor={rememberId}
            className="ez-check"
            title={t("在浏览器中记住邮箱，方便下次登录")}
          >
            <input
              id={rememberId}
              type="checkbox"
              checked={remember}
              onChange={(event) => setRemember(event.target.checked)}
            />
            <span className="ez-check-box" aria-hidden />
            <span>{t("记住我")}</span>
          </label>
          {config?.password_reset_enabled && (
            <Link to="/forgot-password" className="ez-auth-link">
              {t("忘记密码？")}
            </Link>
          )}
        </div>
        <FormError>{error}</FormError>
        <button type="submit" className="ez-cta" disabled={pending}>
          {pending ? (
            t("登录中…")
          ) : (
            <>
              {t("登录")}
              <ArrowRight aria-hidden className="size-4" />
            </>
          )}
        </button>
      </form>
      <EzThirdPartyLogin providers={config?.login_providers} />
      {(config?.registration_enabled || config?.login_by_mail_link) && (
        <div className="ez-auth-switch">
          {config.registration_enabled && (
            <p>
              {t("还没有账号？")}{" "}
              <Link to="/register" className="ez-auth-link">
                {t("创建账号")}
              </Link>
            </p>
          )}
          {config.login_by_mail_link && (
            <Link to="/mail-login" className="ez-auth-link subtle">
              {t("使用邮件登录")}
            </Link>
          )}
        </div>
      )}
    </EzAuthShell>
  )
}
