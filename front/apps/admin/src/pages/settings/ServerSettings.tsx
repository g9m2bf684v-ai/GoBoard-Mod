import {
  InputField,
  MaskedSecretField,
  SwitchField,
} from "@goboard/shared/components/fields"
import { HelpHint } from "@goboard/shared/components/help-hint"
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
          <InputField
            fieldClassName="sm:col-span-2"
            label={t("v2node 一键安装脚本地址")}
            {...fields.value("node_install_script_url")}
            type="url"
            placeholder="https://"
          />
          <div className="flex items-start gap-1 sm:col-span-2">
            <p className="min-w-0 text-sm text-muted-foreground">
              {t("用于生成节点机一键安装命令。")}
            </p>
            <HelpHint label={t("说明")}>
              {t(
                "节点机注册码弹窗会用此地址生成一键安装命令；可替换为 GitHub Raw、R2 或自建镜像。留空或旧地址会回退到默认值。"
              )}
            </HelpHint>
          </div>
        </Section>
        <Section title={t("节点鉴权")}>
          <SwitchField
            fieldClassName="sm:col-span-2"
            label={t("允许 v2node 使用查询参数 ?token=")}
            {...fields.checked("allow_query_token")}
          />
          <p className="text-sm text-muted-foreground sm:col-span-2">
            {t("关闭后只接受 X-Token 或 Authorization 请求头。")}
          </p>
          <SwitchField
            fieldClassName="sm:col-span-2"
            label={t("允许 v2node 旧节点使用共享对接密钥")}
            {...fields.checked("allow_legacy_shared_token")}
          />
          <div className="flex items-start gap-1 sm:col-span-2">
            <p className="min-w-0 text-sm text-muted-foreground">
              {t("用于从共享 key 逐步迁移到 per-node token。")}
            </p>
            <HelpHint label={t("说明")}>
              {t(
                "关闭后旧共享 key 不能访问 v2node 接口；soga 节点接口仍使用对接密钥。"
              )}
            </HelpHint>
          </div>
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
