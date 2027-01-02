import {
  clientPlatformLabels,
  type ClientDownload,
  type ClientPlatform,
} from "@goboard/shared/lib/clients"
import { t } from "@goboard/shared/lib/i18n"
import { Download } from "lucide-react"
import {
  Suspense,
  lazy,
  useId,
  useMemo,
  useState,
  type ReactNode,
} from "react"

import { useSiteConfig } from "../site-config"
import { DownloadAppIcon, cx } from "./download-icon"
import { ResetSubscriptionButton } from "./reset-subscription"


const DownloadGuideDialog = lazy(() =>
  import("./download-guide-dialog").then((module) => ({
    default: module.DownloadGuideDialog,
  }))
)

function isHTTPURL(value: string) {
  try {
    const url = new URL(value)
    return url.protocol === "http:" || url.protocol === "https:"
  } catch {
    return false
  }
}

export function usableClientDownloads(downloads: ClientDownload[]) {
  return [...downloads]
    .sort((left, right) => left.order - right.order)
    .filter(
      (download) => download.enabled !== false && isHTTPURL(download.url)
    )
}

export function hasDownloadGuide(download: ClientDownload) {
  if (
    Object.values(download.tutorial_html ?? {}).some((value) => value.trim())
  ) {
    return true
  }
  const guide = download.guide
  if (!guide) return false
  const hasText = (values?: Record<string, string>) =>
    Object.values(values ?? {}).some((value) => value.trim())
  return (
    hasText(guide.title) ||
    hasText(guide.intro) ||
    (guide.steps ?? []).some(
      (step) =>
        hasText(step.title) || hasText(step.desc) || hasText(step.note)
    )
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

function DownloadRow({
  download,
  siteLogo,
  current,
  onGuide,
}: {
  download: ClientDownload
  siteLogo: string
  current: boolean
  onGuide: () => void
}) {
  const name = download.name || clientPlatformLabels[download.platform]
  const subtitle = download.subtitle?.trim() || download.description?.trim()
  const guideAvailable = hasDownloadGuide(download)
  const actionClass =
    "grid size-9 place-items-center rounded-lg bg-orange-500 text-white shadow-[0_8px_18px_-10px_rgb(234_88_12/0.9)] transition-colors hover:bg-orange-600 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-orange-500"
  const actionLabel = t("下载 {{name}}", { name })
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
          {subtitle && (
            <span className="truncate text-xs text-muted-foreground">
              {subtitle}
            </span>
          )}
        </span>
      </a>
      <span className="flex shrink-0 items-center">
        {guideAvailable ? (
          <button
            type="button"
            className={actionClass}
            aria-label={actionLabel}
            title={actionLabel}
            aria-haspopup="dialog"
            onClick={onGuide}
          >
            <Download aria-hidden className="size-4" />
          </button>
        ) : (
          <a
            href={download.url}
            target="_blank"
            rel="noopener noreferrer"
            className={actionClass}
            aria-label={actionLabel}
            title={actionLabel}
          >
            <Download aria-hidden className="size-4" />
          </a>
        )}
      </span>
    </li>
  )
}

export function DownloadList({ downloads }: { downloads: ClientDownload[] }) {
  const site = useSiteConfig()
  const current = useMemo(detectPlatform, [])
  const [guide, setGuide] = useState<ClientDownload>()
  const siteLogo = site?.logo_url ?? ""
  const items = usableClientDownloads(downloads)
  if (items.length === 0) return null
  return (
    <>
      <ul className="grid gap-2.5">
        {items.map((download, index) => (
          <DownloadRow
            key={`${download.id || download.platform}-${download.url}-${index}`}
            download={download}
            siteLogo={siteLogo}
            current={download.platform === current}
            onGuide={() => setGuide(download)}
          />
        ))}
      </ul>
      {guide && (
        <Suspense fallback={null}>
          <DownloadGuideDialog
            download={guide}
            siteLogo={siteLogo}
            onClose={() => setGuide(undefined)}
          />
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
