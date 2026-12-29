import { Apple, Download, Laptop, Monitor, Smartphone } from "lucide-react"

import { clientPlatforms, type ClientDownload, type ClientPlatform } from "../lib/clients"
import { t } from "../lib/i18n"

export function ClientDownloadList({ clients }: { clients: ClientDownload[] }) {
  if (clients.length === 0) {
    return (
      <p className="text-sm text-muted-foreground">{t("暂无官方客户端下载")}</p>
    )
  }
  return (
    <div className="grid gap-4">
      {clientPlatforms.map(({ value, label }) => {
        const items = clients.filter((client) => client.platform === value)
        if (items.length === 0) return null
        return (
          <section key={value} className="grid gap-2">
            <h3 className="text-sm font-medium">{label}</h3>
            <ul className="grid gap-2">
              {items.map((client) => (
                <li
                  key={`${client.platform}-${client.name}-${client.url}`}
                  className="flex flex-wrap items-center gap-3 rounded-lg border bg-background p-3"
                >
                  <span className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary">
                    {client.icon ? (
                      <img
                        src={client.icon}
                        alt=""
                        className="size-7 object-contain"
                      />
                    ) : (
                      <PlatformIcon platform={client.platform} />
                    )}
                  </span>
                  <span className="min-w-0 flex-1">
                    <bdi className="block text-sm font-medium wrap-anywhere">
                      {client.name}
                    </bdi>
                    <span className="block text-xs text-muted-foreground">
                      {label}
                    </span>
                  </span>
                  <a
                    href={client.url}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="inline-flex items-center gap-1 rounded-md border px-3 py-1.5 text-sm font-medium hover:bg-muted"
                  >
                    <Download className="size-4" />
                    {t("下载")}
                  </a>
                </li>
              ))}
            </ul>
          </section>
        )
      })}
    </div>
  )
}

export function PlatformIcon({ platform }: { platform: ClientPlatform }) {
  switch (platform) {
    case "ios":
    case "macos":
      return <Apple className="size-6" />
    case "android":
      return <Smartphone className="size-6" />
    case "windows":
      return <Monitor className="size-6" />
    case "linux":
      return <Laptop className="size-6" />
    case "harmony":
      return <Smartphone className="size-6" />
  }
}
