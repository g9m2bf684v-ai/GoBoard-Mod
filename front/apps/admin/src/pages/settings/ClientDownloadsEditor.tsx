import { Button } from "@goboard/shared/components/button"
import { ConfirmDialog } from "@goboard/shared/components/dialog"
import {
  InputField,
  SelectField,
  SwitchField,
} from "@goboard/shared/components/fields"
import { Toast } from "@goboard/shared/components/toast"
import type { ClientDownload, ClientPlatform } from "@goboard/shared/lib/clients"
import {
  clientPlatforms,
  tutorialLanguages,
} from "@goboard/shared/lib/clients"
import { t } from "@goboard/shared/lib/i18n"
import {
  BookOpen,
  ChevronDown,
  ChevronUp,
  Plus,
  RotateCcw,
  Trash2,
} from "lucide-react"
import { useState } from "react"

import { settingsApi } from "../../api/settings"
import { useSiteSettings } from "../../site-settings"
import { ClientDownloadGuideEditor } from "./ClientDownloadGuideEditor"
import { ClientDownloadIconField } from "./ClientDownloadIconField"

type PlatformDefault = {
  name: string
  subtitle: string
  useSiteLogo: boolean
}

const platformDefaults: Record<ClientPlatform, PlatformDefault> = {
  ios: {
    name: "iOS (Nextin)",
    subtitle: "App Store · iPhone & iPad",
    useSiteLogo: false,
  },
  android: { name: "Android", subtitle: "APK · Android", useSiteLogo: true },
  macos: { name: "macOS", subtitle: "DMG · macOS", useSiteLogo: true },
  windows: { name: "Windows", subtitle: "EXE · Windows", useSiteLogo: true },
  linux: { name: "Linux", subtitle: "", useSiteLogo: false },
  harmony: { name: "HarmonyOS", subtitle: "", useSiteLogo: false },
}

const defaultPlatforms: ClientPlatform[] = ["ios", "android", "macos", "windows"]

function normalizeTutorial(values?: Record<string, string>) {
  return Object.fromEntries(
    tutorialLanguages.map(({ value }) => [value, values?.[value] ?? ""])
  )
}

function normalizeDownload(download: ClientDownload): ClientDownload {
  const preset = platformDefaults[download.platform]
  const subtitle =
    download.subtitle ?? download.description ?? preset?.subtitle ?? ""
  const rest = { ...download }
  delete rest.guide
  return {
    ...rest,
    id: download.id || download.platform,
    enabled: download.enabled ?? true,
    order: download.order ?? 0,
    name: download.name || preset?.name || download.platform,
    subtitle,
    description: download.description ?? subtitle,
    url: download.url ?? "",
    icon: download.icon ?? "",
    use_site_logo: download.use_site_logo ?? preset?.useSiteLogo ?? false,
    tutorial_title: normalizeTutorial(download.tutorial_title),
    tutorial_html: normalizeTutorial(download.tutorial_html),
    tutorial_configured: true,
  }
}

function reindex(downloads: ClientDownload[]) {
  return downloads.map((download, index) => ({
    ...download,
    order: index + 1,
  }))
}

function sortDownloads(downloads: ClientDownload[]) {
  return [...downloads].sort((left, right) => left.order - right.order)
}

function nextID(base: string, downloads: ClientDownload[]) {
  let id = base
  let suffix = 2
  while (downloads.some((download) => download.id === id)) {
    id = `${base}-${suffix++}`
  }
  return id
}

function blankDownload(
  platform: ClientPlatform,
  downloads: ClientDownload[]
): ClientDownload {
  const preset = platformDefaults[platform]
  return {
    id: nextID(platform, downloads),
    platform,
    enabled: true,
    order: downloads.length + 1,
    name: preset.name,
    subtitle: preset.subtitle,
    description: preset.subtitle,
    url: "",
    icon: "",
    use_site_logo: preset.useSiteLogo,
    tutorial_title: normalizeTutorial(),
    tutorial_html: normalizeTutorial(),
    tutorial_configured: true,
  }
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
    reindex(
      sortDownloads(initial.map(normalizeDownload))
    )
  )
  const [confirmingReset, setConfirmingReset] = useState(false)
  const { site } = useSiteSettings()
  const siteLogo = site?.logo_url ?? ""
  const siteName = site?.name ?? ""

  const update = (index: number, patch: Partial<ClientDownload>) => {
    setDownloads((items) =>
      reindex(
        items.map((item, i) => (i === index ? { ...item, ...patch } : item))
      )
    )
  }

  const move = (index: number, offset: number) => {
    setDownloads((items) => {
      const target = index + offset
      if (target < 0 || target >= items.length) return items
      const next = [...items]
      ;[next[index], next[target]] = [next[target], next[index]]
      return reindex(next)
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
    setDownloads((items) => reindex([...items, blankDownload(missing, items)]))
  }

  const remove = (index: number) => {
    setDownloads((items) =>
      reindex(items.filter((_, i) => i !== index))
    )
  }

  async function restoreDefaults() {
    const response = await settingsApi.clientDownloadDefaults()
    setDownloads(reindex(response.downloads.map(normalizeDownload)))
    Toast.success(t("已恢复默认平台，请保存"))
  }

  return (
    <div className="grid gap-4 sm:col-span-2">
      <input type="hidden" name="downloads" value={JSON.stringify(downloads)} />
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-xs leading-relaxed text-muted-foreground">
          {t("管理各平台的显示状态、名称、副标题、下载地址、图标、安装教程与顺序。")}
        </p>
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={() => setConfirmingReset(true)}
        >
          <RotateCcw aria-hidden />
          {t("恢复默认")}
        </Button>
      </div>

      {downloads.map((download, index) => (
        <div
          key={download.id || index}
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
                onClick={() => remove(index)}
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
              label={t("副标题")}
              name={`download-subtitle-${index}`}
              value={download.subtitle}
              maxLength={120}
              placeholder={t("留空时使用默认说明")}
              onChange={(event) =>
                update(index, { subtitle: event.target.value })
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

          <details className="rounded-xl border bg-background/40 p-3">
            <summary className="flex cursor-pointer list-none items-center gap-2 text-sm font-medium">
              <BookOpen aria-hidden className="size-4 text-orange-500" />
              {t("安装教程")}
              <span className="text-xs font-normal text-muted-foreground">
                (
                {
                  Object.values(download.tutorial_html ?? {}).filter((value) =>
                    value.trim()
                  ).length
                }
                /8)
              </span>
            </summary>
            <div className="mt-3">
              <ClientDownloadGuideEditor
                platform={download.platform}
                title={download.tutorial_title ?? {}}
                html={download.tutorial_html ?? {}}
                onChange={(tutorial_title, tutorial_html) =>
                  update(index, { tutorial_title, tutorial_html })
                }
              />
            </div>
          </details>
        </div>
      ))}

      <div>
        <Button type="button" variant="outline" onClick={add}>
          <Plus aria-hidden />
          {t("添加客户端")}
        </Button>
      </div>

      {confirmingReset && (
        <ConfirmDialog
          title={t("恢复默认平台？")}
          description={t(
            "将恢复 4 个默认平台和安装教程，当前平台配置和教程修改会被替换；点击保存后生效。"
          )}
          confirmLabel={t("恢复默认")}
          onClose={() => setConfirmingReset(false)}
          onConfirm={async () => {
            await restoreDefaults()
            setConfirmingReset(false)
          }}
        />
      )}
    </div>
  )
}
