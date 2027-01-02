import { buttonVariants } from "@goboard/shared/components/button"
import { CopyButton } from "@goboard/shared/components/copy-button"
import { Modal, ModalBody } from "@goboard/shared/components/dialog"
import type { ClientDownload } from "@goboard/shared/lib/clients"
import { t } from "@goboard/shared/lib/i18n"
import { Download } from "lucide-react"
import { QRCodeSVG } from "qrcode.react"

import { useSiteConfig } from "../site-config"

export function DownloadLinkDialog({
  download,
  onClose,
}: {
  download: ClientDownload
  onClose: () => void
}) {
  const logo = useSiteConfig()?.logo_url
  return (
    <Modal title={t("下载二维码")} className="max-w-md" onClose={onClose}>
      <ModalBody className="grid content-start gap-4">
        <p className="text-sm text-muted-foreground">
          {t("扫描二维码，在手机上打开下载链接。")}
        </p>
        <QRCodeSVG
          value={download.url}
          title={t("下载二维码")}
          size={256}
          marginSize={4}
          bgColor="#ffffff"
          fgColor="#000000"
          level={logo ? "H" : "M"}
          imageSettings={
            logo
              ? { src: logo, width: 48, height: 48, excavate: true }
              : undefined
          }
          className="h-auto max-h-[50dvh] w-full max-w-72 justify-self-center rounded-lg"
        />
        <p
          dir="ltr"
          className="rounded-lg bg-muted p-3 font-mono text-sm break-all select-all"
        >
          {download.url}
        </p>
        <div className="flex flex-wrap justify-center gap-2">
          <CopyButton text={download.url} label={t("复制下载链接")} />
          <a
            href={download.url}
            target="_blank"
            rel="noopener noreferrer"
            className={buttonVariants()}
          >
            <Download aria-hidden />
            {t("立即下载")}
          </a>
        </div>
      </ModalBody>
    </Modal>
  )
}
