import {
  InputField,
  MaskedSecretField,
  SelectField,
  SwitchField,
} from "@goboard/shared/components/fields"
import { msg, t } from "@goboard/shared/lib/i18n"
import { useEffect, useState } from "react"

import {
  NumberField,
  Section,
  SettingsForm,
  type GroupProps,
} from "./SettingsForm"
import type { ServerClock } from "./server-clock"

const weekdayOptions = [
  { value: 0, label: msg("周日") },
  { value: 1, label: msg("周一") },
  { value: 2, label: msg("周二") },
  { value: 3, label: msg("周三") },
  { value: 4, label: msg("周四") },
  { value: 5, label: msg("周五") },
  { value: 6, label: msg("周六") },
]

const hourOptions = [1, 3, 6, 12]

export function BackupSettings({
  available,
  clock,
  ...props
}: GroupProps<"backup"> & { available: boolean; clock: ServerClock }) {
  return (
    <SettingsForm {...props}>
      {(fields, draft) => (
        <>
          <Section title={t("自动备份")}>
            <SwitchField
              label={t("开启自动备份")}
              {...fields.checked("enabled")}
              // 已经开启时仍然可以关闭
              disabled={!available && !fields.settings.enabled}
            />
            {!available && (
              <p className="text-sm text-destructive sm:col-span-2">
                {t(
                  "没有设置备份目录，请在服务器上设置环境变量 GOBOARD_BACKUP_DIR"
                )}
              </p>
            )}
            <SelectField
              fieldClassName="sm:col-span-2"
              label={t("备份计划")}
              {...fields.select("schedule")}
            >
              <option value="hours">{t("每 N 小时")}</option>
              <option value="daily">{t("每天")}</option>
              <option value="weekly">{t("每周")}</option>
              <option value="cron">{t("自定义 Cron")}</option>
            </SelectField>
            {draft.schedule === "hours" && (
              <SelectField label={t("间隔")} {...fields.select("interval_hours")}>
                {hourOptions.map((hours) => (
                  <option key={hours} value={hours}>
                    {t("每 {{count}} 小时", { count: hours })}
                  </option>
                ))}
              </SelectField>
            )}
            {draft.schedule === "weekly" && (
              <SelectField label={t("备份星期")} {...fields.select("weekday")}>
                {weekdayOptions.map((weekday) => (
                  <option key={weekday.value} value={weekday.value}>
                    {t(weekday.label)}
                  </option>
                ))}
              </SelectField>
            )}
            {(draft.schedule === "daily" || draft.schedule === "weekly") && (
              <div className="grid min-w-0 content-start gap-2">
                <InputField
                  label={t("备份时间（服务器时区）")}
                  type="time"
                  required
                  aria-describedby="server-time"
                  {...fields.value("time")}
                />
              </div>
            )}
            {draft.schedule === "cron" && (
              <InputField
                fieldClassName="sm:col-span-2"
                label={t("Cron 表达式")}
                {...fields.value("cron")}
                placeholder="0 3 * * *"
                autoCapitalize="none"
                spellCheck={false}
                required
              />
            )}
            <div className="grid min-w-0 content-start gap-2 sm:col-span-2">
              <ServerTime clock={clock} />
              {draft.schedule === "cron" && (
                <p className="text-sm text-muted-foreground">
                  {t("Cron 使用 5 段格式：分 时 日 月 周，例如 0 3 * * *。")}
                </p>
              )}
            </div>
            <NumberField
              label={t("保留份数")}
              {...fields.value("keep")}
              min={1}
              max={100}
            />
          </Section>
          <Section title={t("上传到 S3 兼容存储")}>
            <SwitchField
              label={t("备份后上传")}
              {...fields.checked("upload_enabled")}
            />
            {draft.upload_enabled && (
              <>
                <InputField
                  label={t("存储服务地址")}
                  {...fields.value("endpoint")}
                  type="url"
                  required
                  placeholder="https://storage.googleapis.com"
                />
                <InputField
                  label={t("存储桶")}
                  {...fields.value("bucket")}
                  required
                  autoCapitalize="none"
                  spellCheck={false}
                />
                <InputField
                  label={t("区域（可选）")}
                  {...fields.value("region")}
                  autoCapitalize="none"
                  spellCheck={false}
                />
                <InputField
                  label={t("目录（可选）")}
                  {...fields.value("prefix")}
                  autoCapitalize="none"
                  spellCheck={false}
                />
                <InputField
                  label={t("访问密钥 ID")}
                  {...fields.value("access_key")}
                  required
                  autoComplete="off"
                  autoCapitalize="none"
                  spellCheck={false}
                />
                <MaskedSecretField
                  label={t("访问密钥")}
                  {...fields.value("secret_key")}
                />
              </>
            )}
          </Section>
        </>
      )}
    </SettingsForm>
  )
}

function ServerTime({ clock }: { clock: ServerClock }) {
  const [time, setTime] = useState(() => clock.now())
  useEffect(() => {
    const timer = setInterval(() => setTime(clock.now()), 1000)
    return () => clearInterval(timer)
  }, [clock])
  return (
    <p id="server-time" className="text-sm text-muted-foreground">
      {t("服务器当前时间 {{time}}（{{zone}}）", { time, zone: clock.zone })}
    </p>
  )
}
