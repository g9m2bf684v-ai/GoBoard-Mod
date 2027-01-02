import {
  InputField,
  SwitchField,
  TextareaField,
} from "@goboard/shared/components/fields"
import { HelpHint } from "@goboard/shared/components/help-hint"
import type { ClientDownload } from "@goboard/shared/lib/clients"
import { t } from "@goboard/shared/lib/i18n"

import { ClientDownloadsEditor } from "./ClientDownloadsEditor"
import { Section, SettingsForm, type GroupProps } from "./SettingsForm"

export function ClientSettings(props: GroupProps<"client">) {
  return (
    <SettingsForm
      {...props}
      readers={{
        downloads: (values) =>
          JSON.parse(values.raw("downloads")) as ClientDownload[],
      }}
    >
      {(fields) => (
        <>
          <Section title={t("客户端下载")}>
            <SwitchField
              fieldClassName="sm:col-span-2"
              label={t("在用户端首页显示客户端下载区块")}
              {...fields.checked("downloads_enabled")}
            />
            <SwitchField
              fieldClassName="sm:col-span-2"
              label={t("开启公开下载页 /download")}
              {...fields.checked("download_page_enabled")}
            />
            <InputField
              fieldClassName="sm:col-span-2"
              label={t("下载页标题")}
              {...fields.value("download_title")}
              maxLength={120}
              placeholder={t("留空时首页显示“客户端下载”，下载页显示“下载 + 站点名称”")}
            />
            <TextareaField
              fieldClassName="sm:col-span-2"
              label={t("下载页副标题")}
              {...fields.value("download_subtitle")}
              rows={2}
              maxLength={300}
              placeholder={t("留空时使用默认说明")}
            />
            <SwitchField
              label={t("下载页显示登录按钮")}
              {...fields.checked("download_login_enabled")}
            />
            <SwitchField
              label={t("下载页显示注册按钮")}
              {...fields.checked("download_register_enabled")}
            />
            <p className="text-xs leading-relaxed text-muted-foreground sm:col-span-2">
              {t("标题和副标题留空时按用户当前语言自动显示；首页与公开下载页共用这两个字段。")}
            </p>
          </Section>

          <Section title={t("下载平台")}>
            <p className="text-xs leading-relaxed text-muted-foreground sm:col-span-2">
              {t("管理各平台的显示状态、名称、描述、下载地址、图标与顺序。")}
            </p>
            <ClientDownloadsEditor initial={props.settings.downloads ?? []} />
          </Section>

          <Section title={t("客户端模式")}>
            <SwitchField
              fieldClassName="sm:col-span-2"
              label={t("只允许使用客户端")}
              {...fields.checked("client_only_mode")}
            />
            <div className="flex items-start gap-1 sm:col-span-2">
              <p className="min-w-0 text-sm text-muted-foreground">
                {t("开启后用户端只显示官方客户端下载。")}
              </p>
              <HelpHint label={t("说明")}>
                {t(
                  "用户端首页会隐藏订阅地址、复制、二维码与一键导入，只保留下方官方客户端下载；订阅接口仍可供 App 使用。"
                )}
              </HelpHint>
            </div>
          </Section>

          <Section title={t("客户端 UA 识别")}>
            <TextareaField
              fieldClassName="sm:col-span-2"
              label={t("每行一条“名称=UA 关键词”")}
              {...fields.value("order_client_ua")}
              placeholder={"Clash Verge=clash-verge\nShadowrocket=Shadowrocket"}
              rows={5}
            />
            <div className="flex items-start gap-1 sm:col-span-2">
              <p className="min-w-0 text-sm text-muted-foreground">
                {t("按 UA 关键词识别下单来源。")}
              </p>
              <HelpHint label={t("说明")}>
                {t(
                  "下单请求的 UA 包含关键词时（不区分大小写），订单来源记为 client:名称，管理员通知中显示为 Client (名称)。"
                )}
              </HelpHint>
            </div>
          </Section>
        </>
      )}
    </SettingsForm>
  )
}
