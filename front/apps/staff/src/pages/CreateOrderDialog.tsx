import { FormModal } from "@goboard/shared/components/dialog"
import {
  CheckboxField,
  InputField,
  MoneyField,
  SelectField,
} from "@goboard/shared/components/fields"
import {
  periodNames,
  periods,
  type Period,
} from "@goboard/shared/lib/billing"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import { staffApi } from "../api/staff"

export function CreateOrderDialog({
  client,
  onDone,
  onClose,
}: {
  client?: { id: number; email: string }
  onDone: () => void
  onClose: () => void
}) {
  const plans = useQuery((signal) => staffApi.plans(signal), "")
  const [planId, setPlanId] = useState("")
  const [period, setPeriod] = useState<Period>("monthly")

  return (
    <FormModal
      title={t("创建 / 分配订单")}
      submitLabel={t("创建订单")}
      onClose={onClose}
      onSubmit={async (values) => {
        await staffApi.createOrder({
          user_id: client?.id ?? Number(values.text("user_id")),
          plan_id: Number(planId),
          period,
          total_amount: values.cents("total_amount"),
          auto_approve: values.checked("auto_approve"),
        })
        onDone()
      }}
    >
      {client ? (
        <p className="text-sm wrap-anywhere text-muted-foreground sm:col-span-2">
          {t("客户：{{email}}（公开 ID {{id}}）", {
            email: client.email,
            id: client.id,
          })}
        </p>
      ) : (
        <InputField
          fieldClassName="sm:col-span-2"
          label={t("客户公开 ID")}
          name="user_id"
          type="number"
          inputMode="numeric"
          min={1}
          required
        />
      )}
      <SelectField
        label={t("套餐", { context: "item" })}
        value={planId}
        required
        onChange={(event) => setPlanId(event.target.value)}
      >
        <option value="" disabled>
          {t("请选择")}
        </option>
        {(plans.data ?? []).map((plan) => (
          <option key={plan.id} value={plan.id}>
            {plan.name}
          </option>
        ))}
      </SelectField>
      <SelectField
        label={t("周期")}
        value={period}
        onChange={(event) => setPeriod(event.target.value as Period)}
      >
        {periods.map((item) => (
          <option key={item} value={item}>
            {t(periodNames[item])}
          </option>
        ))}
      </SelectField>
      <MoneyField
        label={t("支付金额（留空按套餐价格）")}
        name="total_amount"
      />
      <CheckboxField
        fieldClassName="sm:col-span-2"
        label={t("创建后立即自动审批并开通套餐")}
        name="auto_approve"
        defaultChecked
      />
      <p className="text-xs wrap-anywhere text-muted-foreground sm:col-span-2">
        {t("系统会把审批来源记录为员工创建，并关联你的 Staff 账号。")}
      </p>
    </FormModal>
  )
}
