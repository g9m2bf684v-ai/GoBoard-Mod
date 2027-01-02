import type { ClientDownload, ClientPlatform } from "@goboard/shared/lib/clients"
import { t } from "@goboard/shared/lib/i18n"
import { Apple, Check, Laptop, Monitor, Smartphone } from "lucide-react"
import { useState } from "react"

export function cx(...values: Array<string | false | null | undefined>) {
  return values.filter(Boolean).join(" ")
}

const NEXTIN_ICON = "/images/nextin-icon.jpg"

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

export function DownloadAppIcon({
  download,
  siteLogo,
  current,
  badge = true,
  accent = false,
}: {
  download: ClientDownload
  siteLogo: string
  current: boolean
  badge?: boolean
  accent?: boolean
}) {
  const [failed, setFailed] = useState(false)
  const src = iconURL(download, siteLogo)
  return (
    <span className="relative size-11 shrink-0">
      <span
        className={cx(
          "grid size-11 place-items-center overflow-hidden rounded-xl border",
          accent
            ? "border-orange-500/30 bg-orange-500/10"
            : "border-border bg-muted/50"
        )}
      >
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
      {badge && <PlatformBadge platform={download.platform} />}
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

