import { Button } from "@goboard/shared/components/button"
import { InputField, TextareaField } from "@goboard/shared/components/fields"
import { Toast } from "@goboard/shared/components/toast"
import { TutorialHtml } from "@goboard/shared/components/tutorial-html"
import { ApiError } from "@goboard/shared/lib/api-client"
import {
  resolveTutorialText,
  tutorialLanguages,
  type ClientPlatform,
  type TutorialLanguage,
} from "@goboard/shared/lib/clients"
import { t } from "@goboard/shared/lib/i18n"
import { Eye, EyeOff, LoaderCircle, RotateCcw } from "lucide-react"
import { useState } from "react"

import { settingsApi } from "../../api/settings"

function updateText(
  current: Record<string, string> | undefined,
  language: TutorialLanguage,
  value: string
) {
  return { ...(current ?? {}), [language]: value }
}

export function ClientDownloadGuideEditor({
  platform,
  title,
  html,
  onChange,
}: {
  platform: ClientPlatform
  title: Record<string, string>
  html: Record<string, string>
  onChange: (title: Record<string, string>, html: Record<string, string>) => void
}) {
  const [language, setLanguage] = useState<TutorialLanguage>("zh-CN")
  const [preview, setPreview] = useState(false)
  const [loading, setLoading] = useState(false)
  const previewTitle = resolveTutorialText(title, language)
  const previewHtml = resolveTutorialText(html, language)

  async function loadDefaults() {
    setLoading(true)
    try {
      const response = await settingsApi.clientDownloadDefaults()
      const item = response.downloads.find(
        (download) => download.platform === platform
      )
      if (!item) throw new Error(t("未找到该平台的默认教程"))
      onChange(item.tutorial_title ?? {}, item.tutorial_html ?? {})
      Toast.success(t("已加载默认教程，请保存"))
    } finally {
      setLoading(false)
    }
  }

  function handleLoadDefaults() {
    void loadDefaults().catch((reason) =>
      Toast.error(ApiError.messageOf(reason))
    )
  }

  return (
    <div className="grid gap-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-sm font-medium">{t("编辑安装教程")}</span>
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={loading}
            title={t(
              "将覆盖当前平台 8 种语言的教程标题和 HTML；其他平台不受影响。"
            )}
            onClick={handleLoadDefaults}
          >
            {loading ? (
              <LoaderCircle className="size-4 animate-spin" aria-hidden />
            ) : (
              <RotateCcw aria-hidden />
            )}
            {t("加载默认教程")}
          </Button>
        </div>
        <div className="flex max-w-full flex-wrap items-center gap-1 rounded-lg border bg-muted/40 p-1">
          {tutorialLanguages.map(({ value, label }) => (
            <button
              key={value}
              type="button"
              aria-pressed={language === value}
              className={`rounded-md px-2 py-1 text-xs font-medium transition-colors ${
                language === value
                  ? "bg-primary text-primary-foreground shadow-sm"
                  : "text-muted-foreground hover:bg-background"
              }`}
              onClick={() => setLanguage(value)}
            >
              {label}
            </button>
          ))}
        </div>
      </div>

      <p className="text-xs leading-relaxed text-muted-foreground">
        {t(
          "支持直接粘贴完整 HTML；脚本、iframe 和事件属性会在预览和前台被移除。当前语言为空时，前台会回退到英文或简体中文。"
        )}
      </p>

      <InputField
        label={t("教程标题")}
        value={title[language] ?? ""}
        maxLength={200}
        onChange={(event) =>
          onChange(updateText(title, language, event.target.value), html)
        }
      />

      <TextareaField
        label={t("教程 HTML")}
        value={html[language] ?? ""}
        rows={14}
        maxLength={100000}
        dir="ltr"
        spellCheck={false}
        className="min-h-72 font-mono text-xs leading-relaxed"
        placeholder={`<p class="modal-subtitle">...</p>\n<ol class="guide-steps">...</ol>`}
        onChange={(event) =>
          onChange(title, updateText(html, language, event.target.value))
        }
      />

      <div className="flex flex-wrap items-center gap-2">
        <Button
          type="button"
          variant="outline"
          size="sm"
          aria-pressed={preview}
          onClick={() => setPreview((value) => !value)}
        >
          {preview ? <EyeOff aria-hidden /> : <Eye aria-hidden />}
          {preview ? t("隐藏预览") : t("预览")}
        </Button>
        {preview && !html[language]?.trim() && (
          <span className="text-xs text-muted-foreground">
            {t("当前语言内容为空，预览使用回退内容")}
          </span>
        )}
      </div>

      {preview && (
        <section
          dir={language === "fa" ? "rtl" : undefined}
          className="grid gap-3 rounded-xl border bg-background/60 p-4"
        >
          {previewTitle && (
            <h3 className="text-base font-semibold leading-snug wrap-anywhere">
              {previewTitle}
            </h3>
          )}
          {previewHtml ? (
            <TutorialHtml
              html={previewHtml}
              dir={language === "fa" ? "rtl" : undefined}
            />
          ) : (
            <p className="text-sm text-muted-foreground">
              {t("暂无安装教程")}
            </p>
          )}
        </section>
      )}

    </div>
  )
}
