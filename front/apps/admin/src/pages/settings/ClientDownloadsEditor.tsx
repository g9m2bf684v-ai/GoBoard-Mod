import { Button } from "@goboard/shared/components/button"
import {
  InputField,
  SelectField,
  SwitchField,
} from "@goboard/shared/components/fields"
import {
  clientPlatforms,
  type ClientDownload,
  type ClientPlatform,
} from "@goboard/shared/lib/clients"
import { t } from "@goboard/shared/lib/i18n"
import { ChevronDown, ChevronUp, Plus, Trash2 } from "lucide-react"
import { useState } from "react"

import { useSiteSettings } from "../../site-settings"
import { ClientDownloadIconField } from "./ClientDownloadIconField"

type PlatformDefault = {
  name: string
  useSiteLogo: boolean
}

const platformDefaults: Record<ClientPlatform, PlatformDefault> = {
  ios: { name: "iOS (Nextin)", useSiteLogo: false },
  android: { name: "Android", useSiteLogo: true },
  macos: { name: "macOS", useSiteLogo: true },
  windows: { name: "Windows", useSiteLogo: true },
  linux: { name: "Linux", useSiteLogo: false },
  harmony: { name: "HarmonyOS", useSiteLogo: false },
}

const defaultPlatforms: ClientPlatform[] = ["ios", "android", "macos", "windows"]

function blankDownload(platform: ClientPlatform): ClientDownload {
  const preset = platformDefaults[platform]
  return {
    platform,
    name: preset.name,
    description: "",
    url: "",
    icon: "",
    use_site_logo: preset.useSiteLogo,
    enabled: true,
  }
}

function normalizeDownload(download: ClientDownload): ClientDownload {
  const preset = platformDefaults[download.platform]
  return {
    ...download,
    description: download.description ?? "",
    icon: download.icon ?? "",
    use_site_logo: download.use_site_logo ?? preset?.useSiteLogo ?? false,
    enabled: download.enabled ?? true,
  }
}

function defaults() {
  return defaultPlatforms.map((platform) => blankDownload(platform))
}

function validDownloadURL(value: string) {
  if (!value) return true
  try {
    const url = new URL(value)
    return url.protocol === "http:" || url.protocol === "https:"
  } catch {
    return false
  }
}

export function ClientDownloadsEditor({
  initial,
}: {
  initial: ClientDownload[]
}) {
  const [downloads, setDownloads] = useState(() =>
    initial.length > 0 ? initial.map(normalizeDownload) : defaults()
  )
  const { site } = useSiteSettings()
  const siteLogo = site?.logo_url ?? ""
  const siteName = site?.name ?? ""

  const update = (index: number, patch: Partial<ClientDownload>) => {
    setDownloads((items) =>
      items.map((item, i) => (i === index ? { ...item, ...patch } : item))
    )
  }

  const move = (index: number, offset: number) => {
    setDownloads((items) => {
      const target = index + offset
      if (target < 0 || target >= items.length) return items
      const next = [...items]
      ;[next[index], next[target]] = [next[target], next[index]]
      return next
    })
  }

  const add = () => {
    const missing =
      defaultPlatforms.find(
        (platform) => !downloads.some((item) => item.platform === platform)
      ) ??
      clientPlatforms.find(
        (item) => !downloads.some((download) => download.platform === item.value)
      )?.value ??
      "ios"
    setDownloads((items) => [...items, blankDownload(missing)])
  }

  return (
    <div className="grid gap-4 sm:col-span-2">
      <input type="hidden" name="downloads" value={JSON.stringify(downloads)} />
      {downloads.map((download, index) => (
        <div
          key={`${download.platform}-${index}`}
          className="grid gap-4 rounded-xl border bg-muted/20 p-4"
        >
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div className="flex flex-wrap items-end gap-3">
              <div className="w-48">
                <SelectField
                  label={t("平台")}
                  value={download.platform}
                  onChange={(event) =>
                    update(index, {
                      platform: event.target.value as ClientPlatform,
                    })
                  }
                >
                  {clientPlatforms.map(({ value, label }) => (
                    <option key={value} value={value}>
                      {label}
                    </option>
                  ))}
                </SelectField>
              </div>
              <SwitchField
                label={t("启用")}
                checked={download.enabled}
                onChange={(event) => {
                  event.stopPropagation()
                  update(index, { enabled: event.target.checked })
                }}
              />
            </div>
            <div className="flex items-center gap-1">
              <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label={t("上移")}
                title={t("上移")}
                disabled={index === 0}
                onClick={() => move(index, -1)}
              >
                <ChevronUp aria-hidden />
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label={t("下移")}
                title={t("下移")}
                disabled={index === downloads.length - 1}
                onClick={() => move(index, 1)}
              >
                <ChevronDown aria-hidden />
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="text-destructive"
                aria-label={t("删除客户端")}
                title={t("删除客户端")}
                onClick={() =>
                  setDownloads((items) =>
                    items.filter((_, i) => i !== index)
                  )
                }
              >
                <Trash2 aria-hidden />
              </Button>
            </div>
          </div>

          <div className="grid gap-4 sm:grid-cols-2">
            <InputField
              label={t("名称")}
              name={`download-name-${index}`}
              value={download.name}
              required
              maxLength={64}
              onChange={(event) => update(index, { name: event.target.value })}
            />
            <InputField
              label={t("描述")}
              name={`download-description-${index}`}
              value={download.description}
              maxLength={120}
              placeholder={t("留空时使用默认说明")}
              onChange={(event) =>
                update(index, { description: event.target.value })
              }
            />
          </div>

          <InputField
            label={t("下载地址")}
            name={`download-url-${index}`}
            value={download.url}
            type="url"
            pattern="https?://.*"
            maxLength={2048}
            spellCheck={false}
            placeholder="https://"
            error={
              validDownloadURL(download.url)
                ? undefined
                : t("请输入有效的 http:// 或 https:// 地址")
            }
            onChange={(event) => update(index, { url: event.target.value })}
          />

          <ClientDownloadIconField
            platform={download.platform}
            icon={download.icon}
            useSiteLogo={download.use_site_logo}
            siteLogo={siteLogo}
            siteName={siteName}
            onIconChange={(icon) => update(index, { icon })}
            onUseSiteLogoChange={(use_site_logo) =>
              update(index, { use_site_logo })
            }
          />
        </div>
      ))}
      <div>
        <Button type="button" variant="outline" onClick={add}>
          <Plus aria-hidden />
          {t("添加客户端")}
        </Button>
      </div>
    </div>
  )
}
