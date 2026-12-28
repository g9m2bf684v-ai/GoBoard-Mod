import { MaskedSecretField, SwitchField } from "@goboard/shared/components/fields"
import { t } from "@goboard/shared/lib/i18n"

import {
  NumberField,
  Section,
  SettingsForm,
  type GroupProps,
} from "./SettingsForm"

export function ServerSettings(props: GroupProps<"server">) {
  return (
    <SettingsForm
      {...props}
      confirm={({ node_key }) =>
        node_key === props.settings.node_key
          ? undefined
          : t(
              "更换对接密钥后，所有节点立即断开，重新运行安装命令后才能恢复对接。"
            )
      }
    >
      {(fields) => (
        <>
        <Section title={t("通信")}>
          <MaskedSecretField
            fieldClassName="sm:col-span-2"
            label={t("对接密钥")}
            {...fields.value("node_key")}
            placeholder={t("留空自动生成")}
          />
          <NumberField
            label={t("节点拉取间隔")}
            {...fields.value("pull_interval")}
            min={10}
            max={3600}
            suffix={t("秒")}
          />
          <NumberField
            label={t("节点上报间隔")}
            {...fields.value("push_interval")}
            min={10}
            max={3600}
            suffix={t("秒")}
          />
        </Section>
        <Section title={t("设备限制")}>
          <SwitchField
            fieldClassName="sm:col-span-2"
            label={t("仅由面板执行设备数量限制")}
            {...fields.checked("disable_node_device_limit")}
          />
          <p className="text-sm text-muted-foreground sm:col-span-2">
            {t(
              "开启后，节点仍接收用户列表，但 device_limit 下发为 0；由面板的 v2_user_devices 计数并通过 8 条提示节点引导用户到设备管理。关闭则恢复向节点下发套餐设备上限。"
            )}
          </p>
        </Section>
        </>
      )}
    </SettingsForm>
  )
}
