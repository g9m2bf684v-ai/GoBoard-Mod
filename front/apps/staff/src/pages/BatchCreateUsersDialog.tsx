import { FormModal } from "@goboard/shared/components/dialog"
import { InputField, SelectField } from "@goboard/shared/components/fields"
import { useQuery } from "@goboard/shared/hooks/use-query"
import type { Period } from "@goboard/shared/lib/billing"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import {
  staffApi,
  type PlanOption,
  type StaffCreatedUser,
} from "../api/staff"
import { PlanPeriodChoice } from "../plan-period-choice"
import { ClientModeNote } from "../site-config"

export function BatchCreateUsersDialog({
  plans,
  onCreated,
  onClose,
}: {
  plans: PlanOption[]
  onCreated: (users: StaffCreatedUser[]) => void
  onClose: () => void
}) {
  const quota = useQuery((signal) => staffApi.userQuota(signal), "")
  const [planId, setPlanId] = useState("")
  const [period, setPeriod] = useState<Period | null>(null)
  const [count, setCount] = useState(10)
  const plan = plans.find((item) => String(item.id) === planId)
  const remaining = quota.data?.remaining_today ?? 0
  const invalid =
    !quota.data ||
    quota.pending ||
    remaining <= 0 ||
    count < 1 ||
    count > 100 ||
    count > remaining ||
    (!!planId && period === null)

  return (
    <FormModal
      title={t("批量生成用户")}
      submitLabel={t("生成用户")}
      submitDisabled={invalid}
      onClose={onClose}
      onSubmit={async (values) => {
        if (invalid) return
        const suffix = values.text("email_suffix")
        const result = await staffApi.createUsersBatch({
          email_suffix:
            suffix && !suffix.startsWith("@") ? `@${suffix}` : suffix,
          count,
          password: values.raw("password"),
          plan_id: planId ? Number(planId) : null,
          period: planId ? period : null,
        })
        onCreated(result.items)
      }}
    >
      <div className="rounded-lg border bg-muted/30 p-3 text-sm sm:col-span-2">
        {quota.data ? (
          <p className="font-medium">
            {t("今日已生成 {{used}} / {{limit}} · 剩余 {{remaining}} 个", {
              used: quota.data.used_today,
              limit: quota.data.daily_limit,
              remaining: quota.data.remaining_today,
            })}
          </p>
        ) : quota.error ? (
          <p className="text-destructive">{quota.error}</p>
        ) : (
          <p className="text-muted-foreground">{t("读取中…")}</p>
        )}
        <p className="mt-1 text-xs text-muted-foreground">
          {t("每日最多创建 100 个账号，单次创建与批量创建共用此额度。")}
        </p>
      </div>
      <InputField
        fieldClassName="sm:col-span-2"
        label={t("邮箱后缀")}
        name="email_suffix"
        autoComplete="off"
        maxLength={120}
        placeholder="@example.com"
        required
      />
      <InputField
        label={t("数量")}
        name="count"
        type="number"
        inputMode="numeric"
        min={1}
        max={Math.max(1, Math.min(100, remaining || 100))}
        value={count}
        onChange={(event) => setCount(Number(event.target.value))}
        required
      />
      <InputField
        label={t("统一密码（留空则每个用户随机生成）")}
        name="password"
        type="password"
        autoComplete="new-password"
        minLength={8}
        maxLength={72}
      />
      <SelectField
        label={t("套餐", { context: "item" })}
        value={planId}
        onChange={(event) => {
          setPlanId(event.target.value)
          setPeriod(null)
        }}
      >
        <option value="">{t("没有套餐")}</option>
        {plans.map((plan) => (
          <option key={plan.id} value={plan.id}>
            {plan.name}
          </option>
        ))}
      </SelectField>
      {plan && (
        <div className="grid content-start gap-2 sm:col-span-2">
          <p className="text-sm font-medium">{t("套餐时长")}</p>
          <PlanPeriodChoice
            prices={plan.prices}
            value={period}
            onChange={setPeriod}
          />
        </div>
      )}
      <p className="text-xs wrap-anywhere text-muted-foreground sm:col-span-2">
        {t("邮箱由系统随机生成，密码只在生成后显示一次，请立即保存。选择套餐后会立即创建并自动审批首单。")}
      </p>
      <div className="sm:col-span-2">
        <ClientModeNote />
      </div>
    </FormModal>
  )
}
