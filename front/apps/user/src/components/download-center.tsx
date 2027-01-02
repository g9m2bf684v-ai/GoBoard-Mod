import {
  clientPlatformLabels,
  type ClientDownload,
  type ClientPlatform,
} from "@goboard/shared/lib/clients"
import { msg, t } from "@goboard/shared/lib/i18n"
import {
  Apple,
  Check,
  Download,
  Laptop,
  Monitor,
  QrCode,
  Smartphone,
} from "lucide-react"
import {
  Suspense,
  lazy,
  useId,
  useMemo,
  useState,
  type ReactNode,
} from "react"

import { useSiteConfig } from "../site-config"
import { ResetSubscriptionButton } from "./reset-subscription"

function cx(...values: Array<string | false | null | undefined>) {
  return values.filter(Boolean).join(" ")
}

const NEXTIN_ICON = "/images/nextin-icon.jpg"
const DownloadLinkDialog = lazy(() =>
  import("./download-link-dialog").then((module) => ({
    default: module.DownloadLinkDialog,
  }))
)

const platformMeta: Partial<Record<ClientPlatform, string>> = {
  ios: msg("App Store · iPhone & iPad"),
  android: msg("APK · Android"),
  macos: msg("DMG · macOS"),
  windows: msg("EXE · Windows"),
}

function isHTTPURL(value: string) {
  try {
    const url = new URL(value)
    return url.protocol === "http:" || url.protocol === "https:"
  } catch {
    return false
  }
}

export function usableClientDownloads(downloads: ClientDownload[]) {
  return downloads.filter(
    (download) => download.enabled !== false && isHTTPURL(download.url)
  )
}

function detectPlatform(): ClientPlatform | undefined {
  if (typeof navigator === "undefined") return undefined
  const ua = navigator.userAgent
  if (/iPad|iPhone|iPod/i.test(ua) || (/Macintosh/i.test(ua) && navigator.maxTouchPoints > 1)) {
    return "ios"
  }
  if (/Android/i.test(ua)) return "android"
  if (/HarmonyOS|OpenHarmony/i.test(ua)) return "harmony"
  if (/Macintosh|Mac OS X/i.test(ua)) return "macos"
  if (/Windows/i.test(ua)) return "windows"
  if (/Linux/i.test(ua)) return "linux"
  return undefined
}

function PlatformGlyph({
  platform,
  className,
}: {
  platform: ClientPlatform
  className?: string
}) {
  switch (platform) {
    case "ios":
      return <Apple aria-hidden className={cx("size-4", className)} />
    case "macos":
      return <Monitor aria-hidden className={cx("size-4", className)} />
    case "android":
      return (
        <svg
          aria-hidden
          viewBox="0 0 24 24"
          fill="currentColor"
          className={cx("size-4", className)}
        >
          <path d="M17.523 15.341c-.551 0-.999-.449-.999-1s.448-.999.999-.999.999.448.999.999-.448 1-.999 1m-11.046 0c-.551 0-.999-.449-.999-1s.448-.999.999-.999.999.448.999.999-.448 1-.999 1M17.882 9.32l1.997-3.459a.416.416 0 0 0-.152-.568.416.416 0 0 0-.568.152l-2.022 3.503C15.59 8.244 13.853 7.851 12 7.851s-3.59.393-5.137 1.099L4.841 5.447a.416.416 0 0 0-.568-.152.416.416 0 0 0-.152.568L6.118 9.32C2.689 11.187.343 14.659 0 18.761h24c-.343-4.102-2.689-7.574-6.118-9.441" />
        </svg>
      )
    case "windows":
      return (
        <svg
          aria-hidden
          viewBox="0 0 24 24"
          fill="currentColor"
          className={cx("size-4", className)}
        >
          <path d="M3 3.5h8v8H3zM13 3.5h8v8h-8zM3 13.5h8v8H3zM13 13.5h8v8h-8z" />
        </svg>
      )
    case "linux":
      return <Laptop aria-hidden className={cx("size-4", className)} />
    case "harmony":
      return <Smartphone aria-hidden className={cx("size-4", className)} />
  }
}

function PlatformBadge({ platform }: { platform: ClientPlatform }) {
  return (
    <span className="absolute -end-1 -bottom-1 grid size-[18px] place-items-center rounded-full border border-border bg-card text-foreground shadow-sm">
      <PlatformGlyph platform={platform} className="size-2.5" />
    </span>
  )
}

function iconURL(download: ClientDownload, siteLogo: string) {
  if (download.use_site_logo && siteLogo) return siteLogo
  if (download.icon) return download.icon
  return download.platform === "ios" ? NEXTIN_ICON : ""
}

function DownloadAppIcon({
  download,
  siteLogo,
  current,
}: {
  download: ClientDownload
  siteLogo: string
  current: boolean
}) {
  const [failed, setFailed] = useState(false)
  const src = iconURL(download, siteLogo)
  return (
    <span className="relative size-11 shrink-0">
      <span className="grid size-11 place-items-center overflow-hidden rounded-xl border border-border bg-muted/50">
        {src && !failed ? (
          <img
            src={src}
            alt=""
            className="size-full object-cover"
            onError={() => setFailed(true)}
          />
        ) : (
          <PlatformGlyph platform={download.platform} className="size-5 text-orange-500" />
        )}
      </span>
      <PlatformBadge platform={download.platform} />
      {current && (
        <span
          className="absolute -start-1 -top-1 grid size-4 place-items-center rounded-full bg-orange-500 text-white shadow-sm ring-2 ring-card"
          title={t("当前设备")}
          aria-label={t("当前设备")}
        >
          <Check aria-hidden className="size-2.5" />
        </span>
      )}
    </span>
  )
}

function DownloadRow({
  download,
  siteLogo,
  current,
  onQR,
}: {
  download: ClientDownload
  siteLogo: string
  current: boolean
  onQR: () => void
}) {
  const name = download.name || clientPlatformLabels[download.platform]
  const meta =
    download.description?.trim() ||
    t(platformMeta[download.platform] ?? clientPlatformLabels[download.platform])
  return (
    <li
      className={cx(
        "group flex min-w-0 items-center gap-2.5 rounded-xl border border-border bg-muted/25 p-2.5 transition-colors hover:border-orange-400/50 dark:bg-muted/15",
        current && "border-orange-400/60 bg-orange-500/[0.045] dark:border-orange-400/45"
      )}
    >
      <a
        href={download.url}
        target="_blank"
        rel="noopener noreferrer"
        className="flex min-w-0 flex-1 items-center gap-3"
      >
        <DownloadAppIcon download={download} siteLogo={siteLogo} current={current} />
        <span className="grid min-w-0 gap-0.5">
          <span className="truncate text-[0.94rem] font-semibold leading-tight text-foreground">
            {name}
          </span>
          <span className="truncate text-xs text-muted-foreground">{meta}</span>
        </span>
      </a>
      <span className="flex shrink-0 items-center gap-1.5">
        <button
          type="button"
          className="grid size-9 place-items-center rounded-lg border border-border bg-background/60 text-muted-foreground transition-colors hover:border-orange-400/45 hover:bg-orange-500/10 hover:text-orange-600 dark:hover:text-orange-400"
          aria-label={t("查看二维码与下载链接")}
          title={t("查看二维码与下载链接")}
          onClick={onQR}
        >
          <QrCode aria-hidden className="size-4" />
        </button>
        <a
          href={download.url}
          target="_blank"
          rel="noopener noreferrer"
          className="grid size-9 place-items-center rounded-lg bg-orange-500 text-white shadow-[0_8px_18px_-10px_rgb(234_88_12/0.9)] transition-colors hover:bg-orange-600 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-orange-500"
          aria-label={t("下载 {{name}}", { name })}
          title={t("下载 {{name}}", { name })}
        >
          <Download aria-hidden className="size-4" />
        </a>
      </span>
    </li>
  )
}

export function DownloadList({ downloads }: { downloads: ClientDownload[] }) {
  const site = useSiteConfig()
  const current = useMemo(detectPlatform, [])
  const [qr, setQr] = useState<ClientDownload>()
  const items = usableClientDownloads(downloads)
  if (items.length === 0) return null
  return (
    <>
      <ul className="grid gap-2.5">
        {items.map((download, index) => (
          <DownloadRow
            key={`${download.platform}-${download.url}-${index}`}
            download={download}
            siteLogo={site?.logo_url ?? ""}
            current={download.platform === current}
            onQR={() => setQr(download)}
          />
        ))}
      </ul>
      {qr && (
        <Suspense fallback={null}>
          <DownloadLinkDialog download={qr} onClose={() => setQr(undefined)} />
        </Suspense>
      )}
    </>
  )
}

export function DownloadCard({
  downloads,
  showReset = false,
  onReset,
  children,
}: {
  downloads: ClientDownload[]
  showReset?: boolean
  onReset?: () => void
  children?: ReactNode
}) {
  const site = useSiteConfig()
  const title = site?.download_title?.trim() || t("客户端下载")
  const subtitle =
    site?.download_subtitle?.trim() || t("选择您的设备，下载官方应用。")
  const titleId = useId()
  const items = usableClientDownloads(downloads)
  return (
    <section
      aria-labelledby={titleId}
      className="rounded-2xl border border-border bg-card p-4 shadow-sm sm:p-5"
    >
      <header className="flex items-start justify-between gap-3">
        <div className="flex min-w-0 items-start gap-3">
          <span className="grid size-10 shrink-0 place-items-center rounded-xl bg-orange-500/10 text-orange-500">
            <Download aria-hidden className="size-5" />
          </span>
          <div className="grid min-w-0 gap-1">
            <h2
              id={titleId}
              className="text-base font-semibold tracking-tight text-foreground wrap-anywhere"
            >
              {title}
            </h2>
            <p className="text-xs leading-relaxed text-muted-foreground wrap-anywhere">
              {subtitle}
            </p>
          </div>
        </div>
        {showReset && <ResetSubscriptionButton onReset={onReset} size="sm" />}
      </header>
      <div className="mt-4">
        {items.length > 0 ? (
          <DownloadList downloads={items} />
        ) : (
          <p className="rounded-xl border border-dashed border-border p-4 text-center text-sm text-muted-foreground">
            {t("暂无官方客户端下载")}
          </p>
        )}
      </div>
      {children}
    </section>
  )
}
