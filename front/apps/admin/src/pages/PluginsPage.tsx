import { Button } from "@goboard/shared/components/button"
import { Card, CardContent, CardHeader, CardTitle } from "@goboard/shared/components/card"
import {
  InputField,
  MultiSelectField,
  SecretField,
  SwitchField,
} from "@goboard/shared/components/fields"
import { PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { Badge } from "@goboard/shared/components/status-badge"
import { Toast } from "@goboard/shared/components/toast"
import { useAction } from "@goboard/shared/hooks/use-action"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"

import { pluginsApi } from "../api/plugins"
import { settingsApi } from "../api/settings"
import { Section, SettingsForm } from "./settings/SettingsForm"

const events = ["order.created", "payment.received"]

export function PluginsPage() {
  const settings = useQuery((signal) => settingsApi.get(signal), "")
  const plugins = useQuery((signal) => pluginsApi.list(signal), "")
  const { pending, run } = useAction()

  return (
    <>
      <PageHeader
        title={t("插件管理")}
        description={t(
          "GoBoard 只加载编译进程序的安全扩展，不执行上传的脚本或运行时插件代码。"
        )}
      >
        <Button
          variant="outline"
          disabled={!settings.data?.plugins || pending}
          onClick={() =>
            void run(async () => {
              await pluginsApi.testWebhook()
              Toast.success(t("测试事件已发送"))
            })
          }
        >
          {t("发送 Webhook 测试")}
        </Button>
      </PageHeader>
      <QueryView query={plugins}>
        {(list) => (
          <div className="mb-6 grid gap-3">
            {list.map((plugin) => (
              <Card key={plugin.code}>
                <CardHeader className="flex-row flex-wrap items-center justify-between gap-2">
                  <CardTitle className="flex flex-wrap items-center gap-2">
                    <span>{plugin.name}</span>
                    <code className="text-xs text-muted-foreground">
                      {plugin.code} v{plugin.version}
                    </code>
                    <Badge tone="primary">{t("内置")}</Badge>
                    <Badge tone={plugin.enabled ? "good" : "neutral"}>
                      {plugin.enabled ? t("已启用") : t("已停用")}
                    </Badge>
                  </CardTitle>
                </CardHeader>
                <CardContent className="text-sm text-muted-foreground">
                  {plugin.description}
                </CardContent>
              </Card>
            ))}
          </div>
        )}
      </QueryView>
      <QueryView query={settings}>
        {(all) => (
          <SettingsForm
            group="plugins"
            settings={all.plugins}
            onSaved={() => {
              settings.reload()
              plugins.reload()
            }}
          >
            {(fields) => (
              <>
                <Section title={t("Webhook 推送")}>
                  <SwitchField
                    label={t("启用 Webhook")}
                    {...fields.checked("webhook_enabled")}
                  />
                  <InputField
                    fieldClassName="sm:col-span-2"
                    label={t("HTTPS 推送地址")}
                    type="url"
                    placeholder="https://example.com/webhook"
                    {...fields.value("webhook_url")}
                  />
                  <SecretField
                    fieldClassName="sm:col-span-2"
                    label={t("签名密钥（至少 16 个字符）")}
                    {...fields.value("webhook_secret")}
                  />
                  <MultiSelectField
                    fieldClassName="sm:col-span-2"
                    label={t("推送事件")}
                    name="webhook_events"
                    options={events.map((value) => ({ value, label: value }))}
                    defaultValues={all.plugins.webhook_events}
                  />
                  <p className="text-sm text-muted-foreground sm:col-span-2">
                    {t(
                      "请求体为 JSON，请求头 X-Signature 为 hex(HMAC-SHA256(密钥, 请求体))。推送失败由共享任务队列重试；目标地址只允许公网 HTTPS，且不跟随重定向。"
                    )}
                  </p>
                </Section>
              </>
            )}
          </SettingsForm>
        )}
      </QueryView>
    </>
  )
}
