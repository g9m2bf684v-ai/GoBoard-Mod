import { Button } from "@goboard/shared/components/button"
import { ClientDownloadList } from "@goboard/shared/components/client-downloads"
import {
  InputField,
  SelectField,
  SwitchField,
  TextareaField,
} from "@goboard/shared/components/fields"
import { HelpHint } from "@goboard/shared/components/help-hint"
import { t } from "@goboard/shared/lib/i18n"
import {
  clientPlatforms,
  type ClientDownload,
  type ClientPlatform,
} from "@goboard/shared/lib/clients"
import { Plus, Trash2 } from "lucide-react"
import { useState } from "react"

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
          <Section title={t("官方客户端下载")}>
            <ClientDownloadsEditor initial={props.settings.downloads} />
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

function ClientDownloadsEditor({ initial }: { initial: ClientDownload[] }) {
  const [downloads, setDownloads] = useState(initial)
  const update = (index: number, patch: Partial<ClientDownload>) =>
    setDownloads((items) =>
      items.map((item, i) => (i === index ? { ...item, ...patch } : item))
    )
  return (
    <div className="grid gap-3 sm:col-span-2">
      <input type="hidden" name="downloads" value={JSON.stringify(downloads)} />
      {downloads.map((download, index) => (
        <div
          key={index}
          className="grid gap-2 rounded-lg border p-3 sm:grid-cols-[10rem_minmax(0,1fr)_minmax(0,1fr)_auto] sm:items-end"
        >
          <SelectField
            label={t("平台")}
            value={download.platform}
            onChange={(event) =>
              update(index, { platform: event.target.value as ClientPlatform })
            }
          >
            {clientPlatforms.map(({ value, label }) => (
              <option key={value} value={value}>
                {label}
              </option>
            ))}
          </SelectField>
          <InputField
            label={t("名称")}
            value={download.name}
            onChange={(event) => update(index, { name: event.target.value })}
            maxLength={64}
          />
          <InputField
            label={t("下载地址")}
            value={download.url}
            onChange={(event) => update(index, { url: event.target.value })}
            type="url"
            placeholder="https://"
          />
          <div className="grid gap-1 sm:col-span-4 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-end">
            <InputField
              label={t("图标地址（可选）")}
              value={download.icon}
              onChange={(event) => update(index, { icon: event.target.value })}
              type="url"
              placeholder={t("留空使用平台预置图标")}
            />
            <Button
              variant="ghost"
              size="icon"
              className="text-destructive"
              aria-label={t("删除客户端")}
              onClick={() =>
                setDownloads((items) => items.filter((_, i) => i !== index))
              }
            >
              <Trash2 className="size-4" />
            </Button>
          </div>
        </div>
      ))}
      <div>
        <Button
          variant="outline"
          onClick={() =>
            setDownloads((items) => [
              ...items,
              { platform: "ios", name: "", url: "", icon: "" },
            ])
          }
        >
          <Plus className="size-4" />
          {t("添加客户端")}
        </Button>
      </div>
      <div className="rounded-lg border bg-muted/40 p-3">
        <p className="mb-2 text-xs text-muted-foreground">{t("用户端预览")}</p>
        <ClientDownloadList clients={downloads} />
      </div>
    </div>
  )
}
