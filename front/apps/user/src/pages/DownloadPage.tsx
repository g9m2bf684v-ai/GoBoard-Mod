import { buttonVariants } from "@goboard/shared/components/button"
import { Loading } from "@goboard/shared/components/query-view"
import { t } from "@goboard/shared/lib/i18n"
import { ArrowRight, ShieldCheck } from "lucide-react"
import { useSyncExternalStore } from "react"
import { Link, Navigate } from "react-router"

import { tokens } from "../api/client"
import {
  DownloadList,
  usableClientDownloads,
} from "../components/download-center"
import { SiteEntry } from "../components/site-entry"
import { useSiteConfig } from "../site-config"

export function DownloadPage() {
  const site = useSiteConfig()
  const signedIn = useSyncExternalStore(tokens.subscribe, tokens.get)

  if (!site) return <Loading />
  if (!site.download_page_enabled) return <Navigate to="/" replace />

  const siteName = site.name || "GoBoard"
  const customTitle = site.download_title?.trim()
  const marker = "\u0000GOBOARD_SITE_NAME\u0000"
  const parts = t("下载 {{name}}", { name: marker }).split(marker)
  const title =
    customTitle ||
    (parts.length === 2 ? (
      <>
        {parts[0]}
        <span className="text-orange-500">{siteName}</span>
        {parts[1]}
      </>
    ) : (
      t("下载 {{name}}", { name: siteName })
    ))
  const subtitle =
    site.download_subtitle?.trim() ||
    t("选择您的设备，下载官方应用。")
  const clients = usableClientDownloads(site.clients ?? [])

  return (
    <SiteEntry title={title} description={subtitle} footer={null}>
      <div className="grid gap-5">
        {clients.length > 0 ? (
          <DownloadList downloads={clients} />
        ) : (
          <p className="rounded-xl border border-dashed border-border p-4 text-center text-sm text-muted-foreground">
            {t("暂无官方客户端下载")}
          </p>
        )}

        <AuthLinks site={site} signedIn={signedIn !== null} />

        <footer className="flex items-center justify-center gap-1.5 text-xs text-muted-foreground">
          <ShieldCheck aria-hidden className="size-3.5 text-orange-500" />
          <span>
            {t("官方下载")} · {siteName}
          </span>
        </footer>
      </div>
    </SiteEntry>
  )
}

function AuthLinks({
  site,
  signedIn,
}: {
  site: NonNullable<ReturnType<typeof useSiteConfig>>
  signedIn: boolean
}) {
  if (signedIn) {
    return (
      <section className="border-t border-border pt-4">
        <Link to="/" className={buttonVariants({ className: "w-full" })}>
          {t("会员中心")}
          <ArrowRight aria-hidden className="rtl:-scale-x-100" />
        </Link>
      </section>
    )
  }
  if (!site.download_login_enabled && !site.download_register_enabled) {
    return null
  }
  return (
    <section className="grid gap-3 border-t border-border pt-4">
      {site.download_login_enabled && (
        <Link to="/login" className={buttonVariants({ className: "w-full" })}>
          {t("登录")}
          <ArrowRight aria-hidden className="rtl:-scale-x-100" />
        </Link>
      )}
      {site.download_login_enabled && site.download_register_enabled && (
        <div className="flex items-center gap-3 text-xs text-muted-foreground">
          <span className="h-px flex-1 bg-border" />
          <span>{t("还没有账号？")}</span>
          <span className="h-px flex-1 bg-border" />
        </div>
      )}
      {site.download_register_enabled && (
        <Link
          to="/register"
          className={buttonVariants({ variant: "outline", className: "w-full" })}
        >
          {t("创建账号")}
        </Link>
      )}
    </section>
  )
}
