import { FormModal } from "@goboard/shared/components/dialog"
import {
  DateTimeField,
  InputField,
  SelectField,
} from "@goboard/shared/components/fields"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import {
  staffApi,
  type PlanOption,
  type StaffCreatedUser,
} from "../api/staff"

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
  const [count, setCount] = useState(10)
  const remaining = quota.data?.remaining_today ?? 0
  const invalid =
    !quota.data ||
    quota.pending ||
    remaining <= 0 ||
    count < 1 ||
    count > 100 ||
    count > remaining

  return (
    <FormModal
      title={t("批量生成用户")}
      submitLabel={t("生成用户")}
      submitDisabled={invalid}
      onClose={onClose}
      onSubmit={async (values) => {
        if (invalid) return
        const users = await staffApi.createUsersBatch({
          email_prefix: values.text("email_prefix"),
          email_suffix: values.text("email_suffix"),
          count,
          password: values.raw("password"),
          plan_id: planId ? Number(planId) : null,
          expired_at: values.dateTime("expired_at"),
          remarks: values.text("remarks"),
        })
        onCreated(users)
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
        label={t("邮箱前缀")}
        name="email_prefix"
        autoComplete="off"
        maxLength={120}
        placeholder="user"
        required
      />
      <InputField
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
        onChange={(event) => setPlanId(event.target.value)}
      >
        <option value="">{t("暂不分配套餐")}</option>
        {plans.map((plan) => (
          <option key={plan.id} value={plan.id}>
            {plan.name}
          </option>
        ))}
      </SelectField>
      <DateTimeField
        label={t("到期时间（留空为长期有效）")}
        name="expired_at"
      />
      <p className="text-xs wrap-anywhere text-muted-foreground sm:col-span-2">
        {t("邮箱按“前缀 + 序号 + 后缀”生成，例如 user1@example.com。密码只在生成后显示一次，请立即保存。")}
      </p>
    </FormModal>
  )
}
