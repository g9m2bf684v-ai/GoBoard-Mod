import { Toast } from "@goboard/shared/components/toast"
import { t } from "@goboard/shared/lib/i18n"
import { ArrowUpRight, LoaderCircle } from "lucide-react"
import { useState } from "react"

import { tokens } from "../../api/client"
import { useSiteConfig } from "../../site-config"

const DEFAULT_ICON = "/images/nextin-icon.jpg"
const DEFAULT_TITLE = "Nextin One-Click Login"
const DEFAULT_DESCRIPTION =
  "Sign in to Nextin from the web without re-entering your password."
const DEFAULT_TEMPLATE =
  "nextin://install-config?siteIdentifier={siteIdentifier}&authData={authData}"

// 使用当前会话令牌生成 Nextin 深链。占位符值统一编码，避免令牌中的特殊字符破坏地址。
export function buildNextinDeepLink(
  template: string,
  values: { siteIdentifier: string; authData: string; apiDomain: string }
): string {
  const target = template || DEFAULT_TEMPLATE
  const replacements: Record<string, string> = {
    siteIdentifier: encodeURIComponent(values.siteIdentifier),
    authData: encodeURIComponent(values.authData),
    token: encodeURIComponent(values.authData),
    apiDomain: encodeURIComponent(values.apiDomain),
    subscriptionContent: "",
  }
  return target.replace(/\{(siteIdentifier|authData|token|apiDomain|subscriptionContent)\}/g, (_, key: string) => replacements[key] ?? "")
}

// EZ-GoBoard 首页顶部的 Nextin 一键登录卡片。开关、文案与图标都来自主题配置。
export function EzNextinCard() {
  const config = useSiteConfig()
  const appearance = config?.appearance
  const [failedIcon, setFailedIcon] = useState(false)
  const [opening, setOpening] = useState(false)

  if (
    !appearance?.nextin_login_enabled ||
    !appearance.nextin_site_identifier
  ) {
    return null
  }

  const nextin = appearance
  const title = nextin.nextin_login_title || DEFAULT_TITLE
  const description = nextin.nextin_login_description || DEFAULT_DESCRIPTION
  const icon =
    !failedIcon && nextin.nextin_login_icon_url
      ? nextin.nextin_login_icon_url
      : DEFAULT_ICON

  function openNextin() {
    const token = tokens.get()
    if (!token) {
      Toast.error(t("未找到登录令牌，请重新登录"))
      return
    }
    const link = buildNextinDeepLink(
      nextin.nextin_login_deep_link || DEFAULT_TEMPLATE,
      {
        siteIdentifier: nextin.nextin_site_identifier,
        authData: token,
        apiDomain: window.location.origin,
      }
    )
    setOpening(true)
    window.location.href = link
    setTimeout(() => setOpening(false), 2500)
  }

  return (
    <section className="ez-nextin" aria-labelledby="nextin-title">
      <span aria-hidden className="ez-nextin-accent" />
      <div className="ez-nextin-head">
        <span className="ez-nextin-icon">
          <img
            src={icon}
            alt=""
            onError={() => setFailedIcon(true)}
            className="size-full rounded-[1.05rem] object-cover"
          />
        </span>
        <div className="ez-nextin-copy">
          <span className="ez-nextin-kicker">{t("极速入口")}</span>
          <h2 id="nextin-title" className="ez-nextin-title">
            {title}
          </h2>
          <p className="ez-nextin-desc">{description}</p>
        </div>
      </div>
      <button
        type="button"
        className="ez-nextin-button"
        onClick={openNextin}
        disabled={opening}
      >
        {opening ? (
          <LoaderCircle aria-hidden className="size-5 animate-spin" />
        ) : (
          <ArrowUpRight aria-hidden className="size-5" />
        )}
        <span>{title}</span>
      </button>
    </section>
  )
}
