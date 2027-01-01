import { FormModal } from "@goboard/shared/components/dialog"
import { InputField, SelectField } from "@goboard/shared/components/fields"
import type { Period } from "@goboard/shared/lib/billing"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import { staffApi, type PlanOption, type StaffCreatedUser } from "../api/staff"
import { PlanPeriodChoice } from "../plan-period-choice"
import { ClientModeNote } from "../site-config"

export function CreateUserDialog({
  plans,
  onCreated,
  onClose,
}: {
  plans: PlanOption[]
  onCreated: (user: StaffCreatedUser) => void
  onClose: () => void
}) {
  const [planId, setPlanId] = useState("")
  const [period, setPeriod] = useState<Period | null>(null)
  const plan = plans.find((item) => String(item.id) === planId)

  return (
    <FormModal
      title={t("新建用户")}
      submitLabel={t("创建用户")}
      submitDisabled={!!planId && period === null}
      onClose={onClose}
      onSubmit={async (values) => {
        if (planId && period === null) return
        const user = await staffApi.createUser({
          email: values.text("email"),
          password: values.raw("password"),
          plan_id: planId ? Number(planId) : null,
          period: planId ? period : null,
        })
        onCreated(user)
      }}
    >
      <InputField
        fieldClassName="sm:col-span-2"
        label={t("邮箱")}
        name="email"
        type="email"
        autoComplete="off"
        maxLength={254}
        required
      />
      <InputField
        fieldClassName="sm:col-span-2"
        label={t("密码（留空自动生成）")}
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
        {t("客户归属于你的名下；选择套餐后会立即创建并自动审批首单。")}
      </p>
      <div className="sm:col-span-2">
        <ClientModeNote />
      </div>
    </FormModal>
  )
}
