import { Dialog } from "@base-ui/react/dialog"
import { Button } from "@goboard/shared/components/button"
import type { ClientDownload, ClientDownloadGuideText } from "@goboard/shared/lib/clients"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { Download, X } from "lucide-react"

import { DownloadAppIcon } from "./download-icon"

type GuideLanguage = "zh" | "vi" | "en"

function guideLanguage(): GuideLanguage {
  const language = I18n.language
  if (language.startsWith("vi")) return "vi"
  if (language.startsWith("zh")) return "zh"
  return "en"
}

function guideText(
  values: ClientDownloadGuideText | undefined,
  language: GuideLanguage
) {
  if (!values) return ""
  return (
    values[language] ||
    values.en ||
    values.zh ||
    values.vi ||
    ""
  )
}

export function DownloadGuideDialog({
  download,
  siteLogo,
  onClose,
}: {
  download: ClientDownload
  siteLogo: string
  onClose: () => void
}) {
  const language = guideLanguage()
  const guide = download.guide
  const title = guideText(guide?.title, language) || t("安装教程")
  const intro = guideText(guide?.intro, language)
  const steps = guide?.steps ?? []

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
            {intro && (
              <p className="mb-4 text-sm leading-relaxed text-muted-foreground wrap-anywhere">
                {intro}
              </p>
            )}
            {steps.length > 0 ? (
              <ol className="grid gap-4">
                {steps.map((step, index) => {
                  const stepTitle = guideText(step.title, language)
                  const stepDesc = guideText(step.desc, language)
                  const stepNote = guideText(step.note, language)
                  return (
                    <li key={index} className="flex items-start gap-3">
                      <span className="mt-0.5 grid size-6 shrink-0 place-items-center rounded-full bg-orange-500/15 text-xs font-bold text-orange-600 dark:text-orange-400">
                        {index + 1}
                      </span>
                      <div className="min-w-0 flex-1">
                        {stepTitle && (
                          <h3 className="text-sm font-semibold leading-snug wrap-anywhere">
                            {stepTitle}
                          </h3>
                        )}
                        {stepDesc && (
                          <p className="mt-1 text-sm leading-relaxed text-muted-foreground whitespace-pre-line wrap-anywhere">
                            {stepDesc}
                          </p>
                        )}
                        {stepNote && (
                          <div className="mt-2 rounded-r-lg border-l-2 border-orange-500 bg-orange-500/5 px-3 py-2 text-xs leading-relaxed text-muted-foreground whitespace-pre-line wrap-anywhere">
                            {stepNote}
                          </div>
                        )}
                      </div>
                    </li>
                  )
                })}
              </ol>
            ) : null}
          </div>

          <footer className="shrink-0 border-t bg-muted/30 px-4 py-3 pb-[max(0.75rem,env(safe-area-inset-bottom))] sm:px-5">
            <a
              href={download.url}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex h-11 w-full items-center justify-center gap-2 rounded-lg bg-orange-500 px-4 text-sm font-semibold text-white shadow-[0_10px_24px_-14px_rgb(234_88_12/0.9)] transition-colors hover:bg-orange-600 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-orange-500"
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
