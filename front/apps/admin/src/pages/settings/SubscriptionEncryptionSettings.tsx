import {
  InputField,
  MaskedSecretField,
  SwitchField,
} from "@goboard/shared/components/fields"
import { HelpHint } from "@goboard/shared/components/help-hint"
import { TagsField } from "@goboard/shared/components/tags-field"
import { t } from "@goboard/shared/lib/i18n"

import { Section, SettingsForm, type GroupProps } from "./SettingsForm"

// 订阅响应体加密。放在“订阅规则”页里，与 UA/域名/Clash 规则集中管理。
export function SubscriptionEncryptionSettings(props: GroupProps<"subscribe">) {
  return (
    <SettingsForm
      {...props}
      readers={{
        encryption_plan_ids: (values) =>
          values.list("encryption_plan_ids").map(Number).filter((id) => id > 0),
        encryption_user_agents: (values) =>
          values.list("encryption_user_agents").filter(Boolean),
      }}
    >
      {(fields) => (
        <Section title={t("订阅内容加密")}>
          <div className="flex items-start gap-1 sm:col-span-2">
            <SwitchField
              label={t("启用 AES-CBC 加密订阅响应")}
              {...fields.checked("encryption_enabled")}
            />
            <HelpHint label={t("说明")}>
              {t(
                "最终响应体按 AES-128-CBC（16 字节密钥）或 AES-256-CBC（32 字节密钥）加密并输出 base64；客户端可用 X-IV 请求头覆盖固定 IV。套餐与 UA 同时填写时两者都需匹配；只填一项时按该项匹配；都留空则对所有订阅生效。"
              )}
            </HelpHint>
          </div>
          <MaskedSecretField
            label={t("加密密钥")}
            placeholder={t("16 或 32 字节")}
            {...fields.value("encryption_key")}
            autoComplete="off"
          />
          <InputField
            label={t("固定 IV（16 字节）")}
            {...fields.value("encryption_iv")}
            maxLength={64}
            autoComplete="off"
          />
          <input type="hidden" name="encryption_plan_ids" value="" />
          <input type="hidden" name="encryption_user_agents" value="" />
          <TagsField
            fieldClassName="sm:col-span-2"
            label={t("仅加密这些套餐（留空表示全部）")}
            name="encryption_plan_ids"
            defaultValues={props.settings.encryption_plan_ids.map(String)}
            placeholder={t("输入套餐 ID 后回车")}
          />
          <TagsField
            fieldClassName="sm:col-span-2"
            label={t("仅加密这些 UA（留空表示全部）")}
            name="encryption_user_agents"
            defaultValues={props.settings.encryption_user_agents}
            placeholder={t("输入 UA 关键词后回车，不区分大小写")}
          />
          <p className="text-xs text-muted-foreground sm:col-span-2">
            {t("UA 匹配不区分大小写；范围留空表示对所有订阅生效。")}
          </p>
        </Section>
      )}
    </SettingsForm>
  )
}
