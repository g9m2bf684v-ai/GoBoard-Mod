import { t } from "@goboard/shared/lib/i18n"
import type { CSSProperties, ReactNode } from "react"

import { CustomHtml } from "../../components/custom-html"
import { useSiteConfig } from "../../site-config"
import { EzLanguageMenu, EzThemeToggle } from "./controls"
import { SeasonEffectLayer } from "./season-effect"

// 未登录页面的 EZ 外框：右上角语言与深浅色切换，中间为品牌卡片，底部保留自定义 HTML。
export function EzAuthShell({
  title,
  description,
  footer,
  children,
}: {
  title: ReactNode
  description?: string
  footer?: ReactNode
  children: ReactNode
}) {
  const config = useSiteConfig()
  const logo = config?.logo_url
  const name = config?.name ?? "GoBoard"
  const initial = Array.from(name)[0] ?? "G"
  const background = config?.appearance.background_url
  const style = background
    ? ({ "--ez-auth-image": `url("${background}")` } as CSSProperties)
    : undefined

  return (
    <main className="ez-auth" style={style}>
      <div aria-hidden className="ez-auth-orb ez-auth-orb-one" />
      <div aria-hidden className="ez-auth-orb ez-auth-orb-two" />
      <SeasonEffectLayer />
      <div className="ez-auth-toolbar">
        <EzThemeToggle />
        <EzLanguageMenu />
      </div>
      <section className="ez-auth-card">
        <header className="ez-auth-header">
          <span className="ez-auth-logo-mark">
            {logo ? (
              <img src={logo} alt={name} className="size-full object-contain" />
            ) : (
              <span aria-hidden>{initial}</span>
            )}
          </span>
          <h1>{title}</h1>
          {description && <p>{description}</p>}
        </header>
        {children}
      </section>
      {footer === undefined ? (
        <footer className="ez-auth-footer">
          <span>{config?.name}</span>
          <span aria-hidden>·</span>
          <span>{t("安全登录")}</span>
        </footer>
      ) : (
        footer
      )}
      <div className="ez-auth-custom">
        <CustomHtml />
      </div>
    </main>
  )
}
