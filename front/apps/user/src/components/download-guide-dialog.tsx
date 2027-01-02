import { Dialog } from "@base-ui/react/dialog"
import { Button } from "@goboard/shared/components/button"
import { Toast } from "@goboard/shared/components/toast"
import { TutorialHtml } from "@goboard/shared/components/tutorial-html"
import type { ClientDownload } from "@goboard/shared/lib/clients"
import {
  resolveTutorialText,
  tutorialLanguageFromLocale,
} from "@goboard/shared/lib/clients"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { Download, X } from "lucide-react"
import type { MouseEvent } from "react"

import { DownloadAppIcon } from "./download-icon"

export function DownloadGuideDialog({
  download,
  siteLogo,
  onClose,
}: {
  download: ClientDownload
  siteLogo: string
  onClose: () => void
}) {
  const language = tutorialLanguageFromLocale(I18n.language)
  const title =
    resolveTutorialText(download.tutorial_title, language) || t("安装教程")
  const html = resolveTutorialText(download.tutorial_html, language)

  function copyCode(event: MouseEvent<HTMLDivElement>) {
    const target = event.target
    if (!(target instanceof Element)) return
    const code = target.closest(".step-code")
    if (!code) return
    const text = code.textContent?.trim()
    if (!text) return
    if (!navigator.clipboard) {
      Toast.error(t("复制失败"))
      return
    }
    void navigator.clipboard
      .writeText(text)
      .then(() => Toast.success(t("已复制")))
      .catch(() => Toast.error(t("复制失败")))
  }

  return (
    <Dialog.Root
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <Dialog.Portal>
        <Dialog.Backdrop className="fixed inset-0 z-40 bg-black/70 backdrop-blur-sm" />
        <Dialog.Popup className="fixed top-1/2 left-1/2 z-50 flex max-h-[86dvh] w-[calc(100%-2rem)] max-w-lg -translate-1/2 flex-col overflow-hidden rounded-2xl border border-border bg-popover text-popover-foreground shadow-2xl outline-none">
          <header className="flex shrink-0 items-center justify-between gap-3 border-b px-4 py-3 sm:px-5">
            <div className="flex min-w-0 items-center gap-3">
              <DownloadAppIcon
                download={download}
                siteLogo={siteLogo}
                current={false}
                badge={false}
                accent
              />
              <Dialog.Title className="min-w-0 text-base font-semibold leading-snug tracking-tight wrap-anywhere">
                {title}
              </Dialog.Title>
            </div>
            <Dialog.Close
              render={
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label={t("关闭")}
                />
              }
            >
              <X aria-hidden />
            </Dialog.Close>
          </header>

          <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-4 py-4 sm:px-5 sm:py-5">
            {html ? (
              <TutorialHtml
                html={html}
                dir={language === "fa" ? "rtl" : undefined}
                onClick={copyCode}
              />
            ) : (
              <p className="text-sm text-muted-foreground">
                {t("暂无安装教程")}
              </p>
            )}
          </div>

          <footer className="shrink-0 border-t bg-muted/30 px-4 py-3 pb-[max(0.75rem,env(safe-area-inset-bottom))] sm:px-5">
            <a
              href={download.url}
              target="_blank"
              rel="noopener noreferrer"
              className="ez-download-now inline-flex h-11 w-full items-center justify-center gap-2 rounded-lg bg-orange-500 px-4 text-sm font-semibold text-white shadow-[0_10px_24px_-14px_rgb(234_88_12/0.9)] transition-colors hover:bg-orange-600 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-orange-500"
            >
              <Download aria-hidden className="size-4" />
              {t("立即下载")}
            </a>
          </footer>
        </Dialog.Popup>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
