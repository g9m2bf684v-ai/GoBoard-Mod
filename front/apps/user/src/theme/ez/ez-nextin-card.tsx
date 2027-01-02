import { Toast } from "@goboard/shared/components/toast"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { LoaderCircle } from "lucide-react"
import { useEffect, useRef, useState } from "react"
import { useNavigate } from "react-router"

import { tokens } from "../../api/client"
import { isAppleDevice } from "../../device"
import { useSiteConfig } from "../../site-config"
import { nextinCopy } from "./nextin-copy"

const DEFAULT_ICON = "/images/nextin-icon.jpg"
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
  const navigate = useNavigate()
  const config = useSiteConfig()
  const appearance = config?.appearance
  const [failedIcon, setFailedIcon] = useState(false)
  const [opening, setOpening] = useState(false)
  const fallback = useRef<number | undefined>(undefined)

  useEffect(() => () => window.clearTimeout(fallback.current), [])

  if (
    !isAppleDevice() ||
    !appearance?.nextin_login_enabled ||
    !appearance.nextin_site_identifier
  ) {
    return null
  }

  const nextin = appearance
  const copy = nextinCopy(nextin, I18n.language)
  const title = copy.title || t("Nextin 一键登录")
  const description = copy.description || t("无需密码直接登录 Nextin")
  const button = copy.button || t("一键登录")
  const icon =
    !failedIcon && nextin.nextin_login_icon_url
      ? nextin.nextin_login_icon_url
      : DEFAULT_ICON

  function openNextin() {
    const token = tokens.get()
    const downloadPageEnabled = config?.download_page_enabled
    if (!token) {
      if (downloadPageEnabled) navigate("/download")
      else Toast.error(t("未找到登录令牌，请重新登录"))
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
    window.clearTimeout(fallback.current)
    fallback.current = window.setTimeout(() => {
      setOpening(false)
      if (document.visibilityState === "visible" && downloadPageEnabled) {
        navigate("/download")
      }
    }, 2500)
  }

  return (
    <section className="ez-nextin" aria-labelledby="nextin-title">
      <span aria-hidden className="ez-nextin-accent" />
      <span className="ez-nextin-icon">
        <img
          src={icon}
          alt=""
          onError={() => setFailedIcon(true)}
          className="size-full object-cover"
        />
      </span>
      <div className="ez-nextin-copy">
        <h2 id="nextin-title" className="ez-nextin-title" title={title}>
          {title}
        </h2>
        <p className="ez-nextin-desc" title={description}>
          {description}
        </p>
      </div>
      <button
        type="button"
        className="ez-nextin-button"
        onClick={openNextin}
        disabled={opening}
      >
        {opening && (
          <LoaderCircle aria-hidden className="size-4 animate-spin" />
        )}
        <span>{button}</span>
      </button>
    </section>
  )
}
