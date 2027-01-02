import { Button } from "@goboard/shared/components/button"
import { PlatformIcon } from "@goboard/shared/components/client-downloads"
import {
  FormError,
  InputField,
  SwitchField,
} from "@goboard/shared/components/fields"
import { Toast } from "@goboard/shared/components/toast"
import { ApiError } from "@goboard/shared/lib/api-client"
import type { ClientPlatform } from "@goboard/shared/lib/clients"
import { t } from "@goboard/shared/lib/i18n"
import { LoaderCircle, Trash2, Upload } from "lucide-react"
import { useEffect, useRef, useState } from "react"

import { settingsApi } from "../../api/settings"

const MAX_ICON_BYTES = 2 << 20
const EXTENSIONS = new Set(["png", "jpg", "jpeg", "webp", "ico"])
const UPLOAD_ICON_PATTERN = /^\/uploads\/logo_[0-9a-f]{64}\.(png|jpg|webp|ico)$/i

function validIconURL(value: string) {
  return !value || /^https:\/\//i.test(value) || UPLOAD_ICON_PATTERN.test(value)
}

export function ClientDownloadIconField({
  platform,
  icon,
  useSiteLogo,
  siteLogo,
  siteName,
  onIconChange,
  onUseSiteLogoChange,
}: {
  platform: ClientPlatform
  icon: string
  useSiteLogo: boolean
  siteLogo: string
  siteName: string
  onIconChange: (value: string) => void
  onUseSiteLogoChange: (value: boolean) => void
}) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string>()
  const [failed, setFailed] = useState(false)
  const input = useRef<HTMLInputElement>(null)
  const source = useSiteLogo ? siteLogo : icon
  const initial = Array.from(siteName.trim())[0]?.toUpperCase()

  useEffect(() => {
    setFailed(false)
  }, [icon, useSiteLogo, siteLogo])

  async function upload(file: File) {
    const dot = file.name.lastIndexOf(".")
    const extension = dot >= 0 ? file.name.slice(dot + 1).toLowerCase() : ""
    if (!EXTENSIONS.has(extension)) {
      setError(t("仅支持 PNG、JPG、JPEG、WebP、ICO 图片"))
      return
    }
    if (file.size > MAX_ICON_BYTES) {
      setError(t("Logo 不能超过 2 MB"))
      return
    }
    setBusy(true)
    setError(undefined)
    try {
      const result = await settingsApi.uploadLogo(file, "download")
      onIconChange(result.url)
      Toast.success(t("图标已上传"))
    } catch (reason) {
      setError(ApiError.messageOf(reason))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="grid gap-3">
      <span className="text-sm font-medium">{t("应用图标")}</span>
      <div className="flex flex-wrap items-center gap-4">
        <span className="grid size-12 shrink-0 place-items-center overflow-hidden rounded-xl border bg-muted text-lg font-semibold text-muted-foreground">
          {source && !failed ? (
            <img
              src={source}
              alt=""
              className="size-full object-cover"
              onError={() => setFailed(true)}
            />
          ) : useSiteLogo && initial ? (
            <span aria-hidden>{initial}</span>
          ) : (
            <PlatformIcon platform={platform} />
          )}
        </span>
        <div className="grid min-w-0 gap-2">
          <SwitchField
            label={t("使用站点 Logo")}
            checked={useSiteLogo}
            onChange={(event) => {
              event.stopPropagation()
              onUseSiteLogoChange(event.target.checked)
            }}
          />
          <p className="text-xs leading-relaxed text-muted-foreground">
            {useSiteLogo
              ? t("使用站点设置中的 Logo 作为图标。")
              : t("可上传 PNG、JPG、JPEG、WebP、ICO 图片，或填写 HTTPS 图片地址。")}
          </p>
        </div>
      </div>

      {!useSiteLogo && (
        <>
          <div className="flex flex-wrap items-center gap-2">
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={busy}
              onClick={() => input.current?.click()}
            >
              {busy ? (
                <LoaderCircle className="size-4 animate-spin" aria-hidden />
              ) : (
                <Upload aria-hidden />
              )}
              {busy ? t("正在上传…") : t("上传图标")}
            </Button>
            {icon && (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={busy}
                onClick={() => {
                  setError(undefined)
                  onIconChange("")
                }}
              >
                <Trash2 aria-hidden />
                {t("清除图标")}
              </Button>
            )}
          </div>
          <InputField
            label={t("图标地址")}
            value={icon}
            maxLength={2048}
            spellCheck={false}
            placeholder="https:// 或 /uploads/logo_..."
            error={
              !validIconURL(icon)
                ? t("图标地址应为 HTTPS 地址或已上传的图标地址")
                : undefined
            }
            onChange={(event) => onIconChange(event.target.value)}
          />
        </>
      )}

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
