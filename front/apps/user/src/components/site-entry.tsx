import { EntryPage } from "@goboard/shared/components/login-form"
import type { ReactNode } from "react"
import { Link } from "react-router"

import { useSiteConfig } from "../site-config"
import { useEzTheme } from "../theme"
import { EzAuthShell } from "../theme/ez/auth-shell"
import { CustomHtml } from "./custom-html"

// 带站点图标和背景的未登录页面
export function SiteEntry({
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
  const ez = useEzTheme()
  const subtitle = description ?? config?.description
  if (ez) {
    return (
      <EzAuthShell title={title} description={subtitle} footer={footer}>
        {children}
      </EzAuthShell>
    )
  }
  return (
    <EntryPage
      title={title}
      description={subtitle}
      logo={config?.logo_url}
      background={config?.appearance.background_url}
    >
      {children}
      <CustomHtml />
    </EntryPage>
  )
}

export function EntryLinks({ links }: { links: [string, string][] }) {
  return (
    <nav className="mt-2 flex flex-wrap justify-center gap-x-6">
      {links.map(([to, label]) => (
        <Link
          key={to}
          to={to}
          className="flex h-11 items-center text-sm underline underline-offset-4"
        >
          {label}
        </Link>
      ))}
    </nav>
  )
}
