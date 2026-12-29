import {
  InputField,
  MaskedSecretField,
  SelectField,
  SwitchField,
} from "@goboard/shared/components/fields"
import { TagsField } from "@goboard/shared/components/tags-field"
import { t } from "@goboard/shared/lib/i18n"

import { resetMethods } from "../../reset-methods"
import { Section, SettingsForm, type GroupProps } from "./SettingsForm"

export function SubscribeSettings(props: GroupProps<"subscribe">) {
  return (
    <SettingsForm
      {...props}
      readers={{
        encryption_plan_ids: (values) =>
          values.list("encryption_plan_ids").map(Number).filter((id) => id > 0),
        encryption_user_agents: (values) =>
          values.list("encryption_user_agents").filter(Boolean),
      }}
      confirm={({ path }) =>
        path === props.settings.path
          ? undefined
          : t(
              "修改订阅路径后，用户现有的订阅地址立即失效，需要重新导入订阅。"
            )
      }
    >
      {(fields, draft) => (
        <>
          <Section title={t("订阅")}>
            <InputField
              label={t("订阅路径")}
              {...fields.value("path")}
              pattern="[A-Za-z0-9_\-]{1,64}"
              title={t("字母、数字、下划线或连字符")}
              autoCapitalize="none"
              spellCheck={false}
              required
            />
            <SelectField
              label={t("默认流量重置方式")}
              {...fields.select("default_reset_method")}
            >
              {Object.entries(resetMethods)
                .filter(([value]) => value !== "system")
                .map(([value, label]) => (
                  <option key={value} value={value}>
                    {t(label)}
                  </option>
                ))}
            </SelectField>
            <SwitchField
              label={t("在节点列表中显示流量与到期时间")}
              {...fields.checked("show_info_nodes")}
            />
            <SwitchField
              label={t("在节点名称中显示协议")}
              {...fields.checked("show_protocol_in_name")}
            />
            <SwitchField
              label={t("在节点名称中显示标签")}
              {...fields.checked("show_tags_in_name")}
            />
          </Section>
          <Section title={t("更换套餐与续费")}>
            <SwitchField
              label={t("允许用户更换套餐")}
              {...fields.checked("plan_change_enabled")}
            />
            {draft.plan_change_enabled && (
              <SwitchField
                label={t("更换时折抵原套餐")}
                {...fields.checked("surplus_enabled")}
              />
            )}
            <SwitchField
              label={t("续费时重置流量")}
              {...fields.checked("reset_on_renewal")}
            />
            {draft.plan_change_enabled && (
              <SwitchField
                label={t("更换套餐时重置流量")}
                {...fields.checked("reset_on_plan_change")}
              />
            )}
          </Section>
          <Section title={t("新用户默认提醒")}>
            <SwitchField
              label={t("到期提醒")}
              {...fields.checked("default_remind_expire")}
            />
            <SwitchField
              label={t("流量提醒")}
              {...fields.checked("default_remind_traffic")}
            />
          </Section>
          <Section title={t("订阅内容加密")}>
            <SwitchField
              fieldClassName="sm:col-span-2"
              label={t("启用 AES-CBC 加密订阅响应")}
              {...fields.checked("encryption_enabled")}
            />
            <p className="text-sm text-muted-foreground sm:col-span-2">
              {t(
                "启用后最终订阅响应体按 AES-128-CBC（16 字节密钥）或 AES-256-CBC（32 字节密钥）加密并输出 base64。客户端可用 X-IV 请求头覆盖固定 IV。"
              )}
            </p>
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
            <p className="text-sm text-muted-foreground sm:col-span-2">
              {t(
                "套餐与 UA 同时填写时两者都需匹配；只填一项时按该项匹配；都留空则对所有订阅生效。UA 匹配不区分大小写。"
              )}
            </p>
          </Section>
        </>
      )}
    </SettingsForm>
  )
}
