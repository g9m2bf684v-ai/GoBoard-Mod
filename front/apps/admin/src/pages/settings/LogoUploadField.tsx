import { Button } from "@goboard/shared/components/button"
import { FormError } from "@goboard/shared/components/fields"
import { Input } from "@goboard/shared/components/input"
import { Toast } from "@goboard/shared/components/toast"
import { ApiError } from "@goboard/shared/lib/api-client"
import { t } from "@goboard/shared/lib/i18n"
import { ImageIcon, LoaderCircle, Trash2, Upload } from "lucide-react"
import { useEffect, useRef, useState } from "react"

import { settingsApi, type SiteSettings } from "../../api/settings"

const MAX_LOGO_BYTES = 2 << 20
const EXTENSIONS = new Set(["png", "jpg", "jpeg", "webp", "ico"])

type Busy = "upload" | "remove" | "url" | null

// 站点图标上传。修改后立即写入 site.logo_url，不依赖外层表单保存。
export function LogoUploadField({
  siteName,
  value,
  onSaved,
}: {
  siteName: string
  value: string
  onSaved: (site: SiteSettings) => void
}) {
  const [logo, setLogo] = useState(value)
  const [url, setUrl] = useState(value)
  const [busy, setBusy] = useState<Busy>(null)
  const [error, setError] = useState<string>()
  const [broken, setBroken] = useState(false)
  const input = useRef<HTMLInputElement>(null)

  useEffect(() => {
    setLogo(value)
    setUrl(value)
    setBroken(false)
  }, [value])

  const initial = Array.from(siteName.trim())[0]?.toUpperCase() ?? "G"

  async function upload(file: File) {
    const name = file.name
    const dot = name.lastIndexOf(".")
    const extension = dot >= 0 ? name.slice(dot + 1).toLowerCase() : ""
    if (!EXTENSIONS.has(extension)) {
      setError(t("仅支持 PNG、JPG、JPEG、WebP、ICO 图片"))
      return
    }
    if (file.size > MAX_LOGO_BYTES) {
      setError(t("Logo 不能超过 2 MB"))
      return
    }
    setBusy("upload")
    setError(undefined)
    try {
      const result = await settingsApi.uploadLogo(file)
      setLogo(result.url)
      setUrl(result.url)
      setBroken(false)
      if (result.site) onSaved(result.site)
      Toast.success(t("Logo 已更新"))
    } catch (reason) {
      setError(ApiError.messageOf(reason))
    } finally {
      setBusy(null)
    }
  }

  async function remove() {
    setBusy("remove")
    setError(undefined)
    try {
      const site = await settingsApi.save("site", { logo_url: "" })
      setLogo("")
      setUrl("")
      setBroken(false)
      onSaved(site)
      Toast.success(t("已删除 Logo"))
    } catch (reason) {
      setError(ApiError.messageOf(reason))
    } finally {
      setBusy(null)
    }
  }

  async function applyURL() {
    const next = url.trim()
    if (!next) {
      setError(t("请输入 Logo URL"))
      return
    }
    setBusy("url")
    setError(undefined)
    try {
      const site = await settingsApi.save("site", { logo_url: next })
      setLogo(site.logo_url)
      setUrl(site.logo_url)
      setBroken(false)
      onSaved(site)
      Toast.success(t("Logo URL 已保存"))
    } catch (reason) {
      setError(ApiError.messageOf(reason))
    } finally {
      setBusy(null)
    }
  }

  return (
    <div className="grid min-w-0 gap-4 sm:col-span-2">
      <div className="flex flex-wrap items-center gap-4">
        <div className="grid size-20 shrink-0 place-items-center overflow-hidden rounded-xl border bg-muted text-2xl font-semibold text-muted-foreground">
          {logo && !broken ? (
            <img
              src={logo}
              alt={siteName}
              className="size-full object-contain"
              onError={() => setBroken(true)}
            />
          ) : (
            <span aria-hidden>{initial}</span>
          )}
        </div>
        <div className="grid min-w-0 gap-2">
          <div className="flex flex-wrap gap-2">
            <Button
              type="button"
              variant="outline"
              disabled={busy !== null}
              onClick={() => input.current?.click()}
            >
              {busy === "upload" ? (
                <LoaderCircle className="size-4 animate-spin" aria-hidden />
              ) : (
                <Upload aria-hidden />
              )}
              {busy === "upload" ? t("正在上传…") : t("上传 Logo")}
            </Button>
            {logo && (
              <Button
                type="button"
                variant="destructive"
                disabled={busy !== null}
                onClick={() => void remove()}
              >
                {busy === "remove" ? (
                  <LoaderCircle className="size-4 animate-spin" aria-hidden />
                ) : (
                  <Trash2 aria-hidden />
                )}
                {t("删除 Logo")}
              </Button>
            )}
          </div>
          <p className="text-xs leading-relaxed text-muted-foreground">
            {t("支持 PNG、JPG、JPEG、WebP、ICO，最大 2 MB。上传后立即生效。")}
          </p>
        </div>
      </div>

      <details className="group">
        <summary className="flex w-fit cursor-pointer items-center gap-1.5 text-xs text-muted-foreground hover:text-foreground">
          <ImageIcon aria-hidden className="size-3.5" />
          {t("或输入 URL")}
        </summary>
        <div className="mt-2 flex flex-wrap items-center gap-2">
          <Input
            aria-label={t("Logo URL")}
            value={url}
            maxLength={2048}
            spellCheck={false}
            placeholder="https://"
            className="sm:max-w-md"
            onChange={(event) => setUrl(event.target.value)}
            onKeyDown={(event) => {
              if (event.key !== "Enter") return
              event.preventDefault()
              void applyURL()
            }}
          />
          <Button
            type="button"
            variant="outline"
            disabled={busy !== null}
            onClick={() => void applyURL()}
          >
            {busy === "url" ? (
              <LoaderCircle className="size-4 animate-spin" aria-hidden />
            ) : (
              <ImageIcon aria-hidden />
            )}
            {t("使用此 URL")}
          </Button>
        </div>
        <p className="mt-1.5 text-xs text-muted-foreground">
          {t("支持外部 HTTPS 图片，或上传后生成的 /uploads/ 地址。")}
        </p>
      </details>

      <input
        ref={input}
        type="file"
        accept=".png,.jpg,.jpeg,.webp,.ico"
        className="sr-only"
        onChange={(event) => {
          const file = event.currentTarget.files?.[0]
          event.currentTarget.value = ""
          if (file) void upload(file)
        }}
      />
      <FormError>{error}</FormError>
    </div>
  )
}
