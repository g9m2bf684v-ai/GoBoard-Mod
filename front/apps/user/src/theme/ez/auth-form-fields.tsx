import { FormError, SelectField } from "@goboard/shared/components/fields"
import { Toast } from "@goboard/shared/components/toast"
import { useAction } from "@goboard/shared/hooks/use-action"
import { useCountdown } from "../../use-countdown"
import { FormValues } from "@goboard/shared/lib/form-values"
import { t } from "@goboard/shared/lib/i18n"
import { KeyRound, Mail } from "lucide-react"
import { useState } from "react"

import { signInApi, type CodePurpose } from "../../api/sign-in"
import type { Captcha } from "../../components/captcha"
import { EzAuthField } from "./auth-fields"

const RESEND_SECONDS = 60

// 邮箱输入：站点限制邮箱后缀时拆成名称与后缀两部分，提交字段仍为 email。
export function EzEmailField({ suffixes = [] }: { suffixes?: string[] }) {
  if (suffixes.length > 0) return <SuffixedEmail suffixes={suffixes} />
  return (
    <EzAuthField
      label={t("邮箱")}
      icon={Mail}
      name="email"
      type="email"
      inputMode="email"
      autoComplete="username"
      placeholder={t("请输入邮箱")}
      data-email
      required
    />
  )
}

function SuffixedEmail({ suffixes }: { suffixes: string[] }) {
  const [local, setLocal] = useState("")
  const [suffix, setSuffix] = useState(suffixes[0]!)

  // 自动填充或粘贴完整邮箱时拆开；未知后缀保留原文，由浏览器校验。
  function handleChange(value: string) {
    const [name, domain] = value.trim().split("@")
    const known = suffixes.find((item) => item === domain?.toLowerCase())
    if (known) setSuffix(known)
    setLocal(known ? name! : value)
  }

  return (
    <div className="ez-suffix-grid">
      <EzAuthField
        label={t("邮箱")}
        icon={Mail}
        value={local}
        onChange={({ target }) => handleChange(target.value)}
        pattern="\s*[^@\s]+\s*"
        title={t("请填写 @ 之前的部分，并选择后缀")}
        autoComplete="username"
        autoCapitalize="none"
        spellCheck={false}
        data-email
        required
      />
      <SelectField
        label={t("邮箱后缀")}
        className="h-11"
        value={suffix}
        onChange={({ target }) => setSuffix(target.value)}
      >
        {suffixes.map((item) => (
          <option key={item} value={item}>
            @{item}
          </option>
        ))}
      </SelectField>
      <input type="hidden" name="email" value={`${local.trim()}@${suffix}`} />
    </div>
  )
}

// 邮件验证码输入与发送按钮，校验与重发间隔与原表单一致。
export function EzEmailCodeField({
  purpose,
  captcha,
}: {
  purpose: CodePurpose
  captcha: Captcha
}) {
  const { pending, error, run } = useAction()
  const [resendAt, setResendAt] = useState(0)
  const seconds = useCountdown(resendAt)

  function send(form: HTMLFormElement) {
    const email = form.querySelector<HTMLInputElement>("[data-email]")!
    if (!email.reportValidity()) return
    void run(async () => {
      const address = new FormValues(form).text("email")
      await signInApi.sendCode(purpose, address, await captcha.token())
      setResendAt(Date.now() + RESEND_SECONDS * 1000)
      Toast.success(
        purpose === "register"
          ? t("验证码已发送，请查收邮件")
          : t("如果该邮箱已注册，你会收到验证码")
      )
    })
  }

  return (
    <div className="ez-code-field">
      <div className="ez-code-row">
        <EzAuthField
          label={t("邮箱验证码")}
          icon={KeyRound}
          name="email_code"
          inputMode="numeric"
          autoComplete="one-time-code"
          pattern="\s*[0-9]{8}\s*"
          title={t("请填写邮件中的 8 位数字")}
          placeholder={t("请输入邮箱验证码")}
          required
        />
        <button
          type="button"
          className="ez-code-button"
          disabled={pending || seconds > 0}
          onClick={({ currentTarget }) => send(currentTarget.form!)}
        >
          {pending
            ? t("发送中…")
            : seconds > 0
              ? t("{{count}} 秒后重发", { count: seconds })
              : t("获取验证码")}
        </button>
      </div>
      <FormError>{error}</FormError>
    </div>
  )
}
