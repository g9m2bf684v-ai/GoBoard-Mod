import { FormError } from "@goboard/shared/components/fields"
import { useAction } from "@goboard/shared/hooks/use-action"
import { FormValues } from "@goboard/shared/lib/form-values"
import { t } from "@goboard/shared/lib/i18n"
import { Password } from "@goboard/shared/lib/password"
import { ArrowRight, UserPlus } from "lucide-react"
import { useEffect, useId, type FormEvent } from "react"
import { Link, Navigate, useSearchParams } from "react-router"

import { signInApi } from "../../api/sign-in"
import { CaptchaField, useCaptcha } from "../../components/captcha"
import { useSiteConfig } from "../../site-config"
import { EzAuthShell } from "./auth-shell"
import { EzAuthField, EzPasswordField } from "./auth-fields"
import { EzEmailCodeField, EzEmailField } from "./auth-form-fields"

export function EzRegisterPage() {
  const config = useSiteConfig()
  const inviteCode = useSearchParams()[0].get("code") ?? ""
  const captcha = useCaptcha(config?.captcha)
  const { pending, error, setError, run } = useAction()
  const termsId = useId()

  useEffect(() => {
    // 只用于统计，不影响注册
    if (inviteCode) signInApi.visitInvite(inviteCode).catch(() => undefined)
  }, [inviteCode])

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const values = new FormValues(event.currentTarget)
    const password = values.raw("password")
    const problem = Password.problem(password, values.raw("confirmation"))
    if (problem) {
      setError(problem)
      return
    }
    void run(async () =>
      signInApi.register({
        email: values.text("email"),
        password,
        email_code: values.text("email_code"),
        invite_code: values.text("invite_code"),
        captcha_token: await captcha.token(),
      })
    )
  }

  if (config && !config.registration_enabled) {
    return <Navigate to="/login" replace />
  }

  return (
    <EzAuthShell
      title={t("注册")}
      description={t("创建 {{name}} 账号，开始管理你的订阅。", {
        name: config?.name ?? "GoBoard",
      })}
    >
      <form className="ez-auth-form" onSubmit={handleSubmit}>
        <EzEmailField suffixes={config?.email_suffixes} />
        {config?.email_verification_enabled && (
          <EzEmailCodeField purpose="register" captcha={captcha} />
        )}
        <EzPasswordField
          label={t("密码")}
          name="password"
          autoComplete="new-password"
          placeholder={t("请输入密码")}
          required
        />
        <EzPasswordField
          label={t("确认密码")}
          name="confirmation"
          autoComplete="new-password"
          placeholder={t("请再次输入密码")}
          required
        />
        <EzAuthField
          label={
            config?.invite_required ? t("邀请码") : t("邀请码（选填）")
          }
          icon={UserPlus}
          name="invite_code"
          defaultValue={inviteCode}
          readOnly={inviteCode !== ""}
          required={config?.invite_required}
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          maxLength={64}
          placeholder={t("请输入邀请码")}
        />
        {config?.tos_url && (
          <label className="ez-check ez-terms" htmlFor={termsId}>
            <input id={termsId} type="checkbox" required />
            <span className="ez-check-box" aria-hidden />
            <span>
              {t("我已阅读并同意服务条款")}{" "}
              <a
                href={config.tos_url}
                target="_blank"
                rel="noreferrer"
                className="ez-auth-link"
                onClick={(event) => event.stopPropagation()}
              >
                {t("查看服务条款")}
              </a>
            </span>
          </label>
        )}
        <CaptchaField captcha={captcha} />
        <FormError>{error}</FormError>
        <button type="submit" className="ez-cta" disabled={pending}>
          {pending ? (
            t("注册中…")
          ) : (
            <>
              {t("注册")}
              <ArrowRight aria-hidden className="size-4" />
            </>
          )}
        </button>
      </form>
      <div className="ez-auth-switch">
        <p>
          {t("已有账号？")}{" "}
          <Link to="/login" className="ez-auth-link">
            {t("返回登录")}
          </Link>
        </p>
      </div>
    </EzAuthShell>
  )
}
