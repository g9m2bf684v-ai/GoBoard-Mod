import { InputField, SwitchField } from "@goboard/shared/components/fields"
import { t } from "@goboard/shared/lib/i18n"

import { Section, SettingsForm, type GroupProps } from "./SettingsForm"

const websiteIDPattern =
  "^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$"

export function CrispSettings(props: GroupProps<"crisp">) {
  return (
    <SettingsForm {...props}>
      {(fields, draft) => (
        <Section title={t("Crisp 在线客服")}>
          <SwitchField
            fieldClassName="sm:col-span-2"
            label={t("开启 Crisp Chat")}
            {...fields.checked("crisp_enabled")}
          />
          {draft.crisp_enabled && (
            <InputField
              fieldClassName="sm:col-span-2"
              label={t("Crisp Website ID")}
              {...fields.value("crisp_website_id")}
              required
              pattern={websiteIDPattern}
              maxLength={36}
              placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
              className="font-mono"
              autoComplete="off"
              spellCheck={false}
            />
          )}
          <p className="text-sm leading-relaxed text-muted-foreground sm:col-span-2">
            {t(
              "在 Crisp Dashboard 的 Settings -> Website Settings -> Setup Instructions 中可以找到 Website ID。"
            )}
          </p>
          <p className="text-xs leading-relaxed text-muted-foreground sm:col-span-2">
            {t(
              "此配置只影响用户端；管理端和员工端不会加载 Crisp。启用后用户端右下角会出现在线客服入口，季节主题时会自动同步强调色。"
            )}
          </p>
        </Section>
      )}
    </SettingsForm>
  )
}
