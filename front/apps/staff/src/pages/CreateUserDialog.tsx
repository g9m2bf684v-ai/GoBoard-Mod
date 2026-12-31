import { FormModal } from "@goboard/shared/components/dialog"
import {
  DateTimeField,
  InputField,
  SelectField,
  TextareaField,
} from "@goboard/shared/components/fields"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import { staffApi, type PlanOption, type StaffCreatedUser } from "../api/staff"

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

  return (
    <FormModal
      title={t("新建用户")}
      submitLabel={t("创建用户")}
      onClose={onClose}
      onSubmit={async (values) => {
        const user = await staffApi.createUser({
          email: values.text("email"),
          password: values.raw("password"),
          plan_id: planId ? Number(planId) : null,
          expired_at: values.dateTime("expired_at"),
          remarks: values.text("remarks"),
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
      <TextareaField
        fieldClassName="sm:col-span-2"
        label={t("备注")}
        name="remarks"
        maxLength={500}
      />
      <p className="text-xs wrap-anywhere text-muted-foreground sm:col-span-2">
        {t("客户会归属于你的名下；后台会强制记录邀请人为本账号。")}
      </p>
    </FormModal>
  )
}
