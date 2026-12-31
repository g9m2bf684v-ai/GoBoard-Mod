import { Button } from "@goboard/shared/components/button"
import {
  ConfirmDialog,
  FormModal,
  Modal,
  ModalBody,
} from "@goboard/shared/components/dialog"
import {
  CheckboxField,
  DateTimeField,
  InputField,
  MoneyField,
  SelectField,
  TextareaField,
} from "@goboard/shared/components/fields"
import { QueryView } from "@goboard/shared/components/query-view"
import { useQuery } from "@goboard/shared/hooks/use-query"
import type { Period } from "@goboard/shared/lib/billing"
import { t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { Traffic } from "@goboard/shared/lib/units"
import { useState, type ReactNode } from "react"

import type { Plan } from "../api/plans"
import {
  usersApi,
  type BalanceAccount,
  type CommissionMode,
  type CreatedUser,
  type User,
  type UserDetail,
} from "../api/users"
import { AssignOrderDialog } from "./AssignOrderDialog"
import { CreatedUsersDialog } from "./CreatedUsersDialog"
import { PlanPeriodChoice } from "./PlanPeriodChoice"
import { QuickExpiryField } from "./QuickExpiryField"
import { ResetNoteField } from "./UserBatches"

export type UserDialog =
  | { kind: "create" | "generate" }
  | {
      kind:
        | "edit"
        | "password"
        | "assign-order"
        | "balance"
        | "reset-traffic"
        | "reset-subscription"
        | "delete"
      user: User
    }

interface DialogProps {
  onDone: () => void
  onClose: () => void
}

export function UserDialogs({
  dialog,
  plans,
  onDone,
  onClose,
}: DialogProps & { dialog: UserDialog; plans: Plan[] }) {
  switch (dialog.kind) {
    case "create":
      return <CreateDialog plans={plans} onDone={onDone} onClose={onClose} />
    case "generate":
      return <GenerateDialog plans={plans} onDone={onDone} onClose={onClose} />
    case "edit":
      return (
        <EditDialog
          id={dialog.user.id}
          plans={plans}
          onDone={onDone}
          // 版本冲突后关闭时也要刷新列表，再次打开才是最新数据
          onClose={onDone}
        />
      )
    case "password":
      return (
        <FormModal
          title={t("修改用户密码")}
          onClose={onClose}
          onSubmit={async (values) => {
            await usersApi.setPassword(dialog.user.id, values.raw("password"))
            onDone()
          }}
        >
          <UserEmail email={dialog.user.email} />
          <PasswordField label={t("新密码")} />
        </FormModal>
      )
    case "assign-order":
      return (
        <AssignOrderDialog
          email={dialog.user.email}
          plans={plans}
          onDone={onDone}
          onClose={onClose}
        />
      )
    case "balance":
      // 余额与看到的不符时提交会失败，关闭时刷新
      return (
        <BalanceDialog user={dialog.user} onDone={onDone} onClose={onDone} />
      )
    case "reset-traffic":
      return (
        <FormModal
          title={t("重置已用流量？")}
          submitLabel={t("重置")}
          onClose={onClose}
          onSubmit={async (values) => {
            await usersApi.resetTraffic(dialog.user.id, values.text("note"))
            onDone()
          }}
        >
          <p className="text-sm wrap-anywhere text-muted-foreground sm:col-span-2">
            {t("{{name}} 的已用流量将清零。", { name: dialog.user.email })}
          </p>
          <ResetNoteField />
        </FormModal>
      )
    case "reset-subscription":
      return (
        <ConfirmDialog
          title={t("重置订阅？")}
          description={t("{{name}} 的订阅地址和已导入的节点将立即失效。", {
            name: dialog.user.email,
          })}
          confirmLabel={t("重置")}
          onClose={onClose}
          onConfirm={async () => {
            await usersApi.resetSubscription(dialog.user.id)
            onDone()
          }}
        />
      )
    case "delete":
      return (
        <ConfirmDialog
          title={t("删除用户？")}
          description={t("{{name}} 删除后无法恢复。", {
            name: dialog.user.email,
          })}
          confirmLabel={t("删除")}
          onClose={onClose}
          onConfirm={async () => {
            await usersApi.delete(dialog.user.id)
            onDone()
          }}
        />
      )
    default:
      return dialog satisfies never
  }
}

function CreateDialog({
  plans,
  onDone,
  onClose,
}: DialogProps & { plans: Plan[] }) {
  const [planId, setPlanId] = useState("")
  const [period, setPeriod] = useState<Period | null>(null)
  const [manualExpiry, setManualExpiry] = useState("")
  const [created, setCreated] = useState<CreatedUser[]>()
  const plan = plans.find((item) => String(item.id) === planId)
  const missingDuration =
    !!planId && period === null && manualExpiry === ""

  if (created) {
    return <CreatedUsersDialog users={created} onClose={onDone} />
  }

  return (
    <FormModal
      title={t("新建用户")}
      submitLabel={t("创建用户")}
      submitDisabled={missingDuration}
      onClose={onClose}
      onSubmit={async (values) => {
        if (missingDuration) return
        const result = await usersApi.create({
          email: values.text("email"),
          password: values.raw("password"),
          plan_id: planId ? Number(planId) : null,
          period: manualExpiry ? null : period,
          expired_at: values.dateTime("expired_at"),
          inviter_email: values.text("inviter_email"),
          discount: values.optionalNumber("discount"),
          balance: values.cents("balance") ?? 0,
          remarks: values.text("remarks"),
        })
        setCreated([
          {
            email: result.email,
            password: result.password,
            order_id: result.order?.id,
            order: result.order,
          },
        ])
      }}
    >
      <EmailField />
      <PasswordField label={t("密码（留空自动生成）")} required={false} />
      <SelectField
        label={t("套餐", { context: "item" })}
        name="plan_id"
        value={planId}
        onChange={(event) => {
          setPlanId(event.target.value)
          setPeriod(null)
          setManualExpiry("")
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
            onChange={(next) => {
              setPeriod(next)
              setManualExpiry("")
            }}
          />
        </div>
      )}
      <details className="min-w-0 sm:col-span-2">
        <summary className="cursor-pointer text-sm font-medium text-muted-foreground">
          {t("高级选项")}
        </summary>
        <div className="mt-3 grid gap-4 sm:grid-cols-2">
          <MoneyField label={t("余额")} name="balance" />
          <DiscountField />
          <InviterField />
          <DateTimeField
            label={t("到期时间（手动）")}
            name="expired_at"
            value={manualExpiry}
            onChange={(event) => {
              const value = event.target.value
              setManualExpiry(value)
              if (value) setPeriod(null)
            }}
          />
          <RemarksField />
        </div>
      </details>
      <p className="text-xs wrap-anywhere text-muted-foreground sm:col-span-2">
        {t("选择套餐时长后会立即创建并自动审批首单。")}
      </p>
    </FormModal>
  )
}

function GenerateDialog({
  plans,
  onDone,
  onClose,
}: DialogProps & { plans: Plan[] }) {
  const [planId, setPlanId] = useState("")
  const [period, setPeriod] = useState<Period | null>(null)
  const [count, setCount] = useState(10)
  const [created, setCreated] = useState<CreatedUser[]>()
  const plan = plans.find((item) => String(item.id) === planId)
  const invalid =
    count < 1 || count > 1000 || (!!planId && period === null)

  if (created) {
    return <CreatedUsersDialog users={created} onClose={onDone} />
  }

  return (
    <FormModal
      title={t("批量生成用户")}
      submitLabel={t("生成用户")}
      submitDisabled={invalid}
      onClose={onClose}
      onSubmit={async (values) => {
        if (invalid) return
        const suffix = values.text("email_suffix")
        const result = await usersApi.batchCreate({
          email_suffix:
            suffix && !suffix.startsWith("@") ? `@${suffix}` : suffix,
          count,
          password: values.raw("password"),
          plan_id: planId ? Number(planId) : null,
          period: planId ? period : null,
        })
        setCreated(result.items)
      }}
    >
      <InputField
        label={t("生成数量")}
        name="count"
        type="number"
        inputMode="numeric"
        min={1}
        max={1000}
        value={count}
        onChange={(event) => setCount(Number(event.target.value))}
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
        fieldClassName="sm:col-span-2"
        label={t("密码（留空则每个用户随机生成）")}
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
          <PlanPeriodChoice prices={plan.prices} value={period} onChange={setPeriod} />
        </div>
      )}
      <p className="text-xs wrap-anywhere text-muted-foreground sm:col-span-2">
        {t("邮箱由系统随机生成；选择套餐后会立即创建并自动审批首单。密码只在生成后显示一次。")}
      </p>
    </FormModal>
  )
}

function EditDialog({
  id,
  plans,
  onDone,
  onClose,
}: DialogProps & { id: number; plans: Plan[] }) {
  const user = useQuery((signal) => usersApi.get(id, signal), String(id))
  if (user.data) {
    return (
      <EditForm
        user={user.data}
        plans={plans}
        onDone={onDone}
        onClose={onClose}
      />
    )
  }
  return (
    <Modal title={t("编辑用户")} onClose={onClose}>
      <ModalBody>
        <QueryView query={user}>{() => null}</QueryView>
      </ModalBody>
    </Modal>
  )
}

function EditForm({
  user,
  plans,
  onDone,
  onClose,
}: DialogProps & { user: UserDetail; plans: Plan[] }) {
  const [limits, setLimits] = useState({
    traffic: Traffic.toGigabytes(user.traffic_limit),
    speed: String(user.speed_limit ?? ""),
    devices: String(user.device_limit ?? ""),
  })
  const [editingUsage, setEditingUsage] = useState(false)

  // 更换套餐时带出该套餐的额度和限制，仍可单独调整
  function applyPlan(id: string) {
    const plan = plans.find((item) => String(item.id) === id)
    if (!plan) return
    setLimits({
      traffic: Traffic.toGigabytes(plan.traffic_limit),
      speed: String(plan.speed_limit ?? ""),
      devices: String(plan.device_limit ?? ""),
    })
  }

  return (
    <FormModal
      title={t("编辑用户")}
      className="max-w-2xl"
      onClose={onClose}
      onSubmit={async (values) => {
        const inviter = values.text("inviter_email")
        await usersApi.update(user.id, {
          version: user.version,
          email: values.text("email"),
          plan_id: values.optionalNumber("plan_id"),
          expired_at: values.dateTime("expired_at", user.expired_at),
          traffic_limit: values.gigabytes("traffic_limit"),
          speed_limit: values.optionalNumber("speed_limit"),
          device_limit: values.optionalNumber("device_limit"),
          upload: editingUsage ? values.gigabytes("upload") : null,
          download: editingUsage ? values.gigabytes("download") : null,
          banned: values.checked("banned"),
          is_admin: values.checked("is_admin"),
          discount: values.optionalNumber("discount"),
          commission_mode: values.text("commission_mode") as CommissionMode,
          commission_rate: values.optionalNumber("commission_rate"),
          inviter_email: inviter === user.inviter_email ? null : inviter,
          remarks: values.text("remarks"),
          remind_expire: values.checked("remind_expire"),
          remind_traffic: values.checked("remind_traffic"),
        })
        await usersApi.setStaff(user.id, values.checked("is_staff"))
        onDone()
      }}
    >
      <Section title={t("账号")}>
        <EmailField email={user.email} />
        <CheckboxField
          label={t("封禁")}
          name="banned"
          defaultChecked={user.banned}
        />
        <CheckboxField
          label={t("管理员")}
          name="is_admin"
          defaultChecked={user.is_admin}
        />
        <CheckboxField
          label={t("员工")}
          name="is_staff"
          defaultChecked={user.is_staff}
        />
        <RemarksField remarks={user.remarks} />
      </Section>
      <Section title={t("订阅")}>
        <PlanField
          plans={plans}
          planId={user.plan_id}
          onChange={(id) => applyPlan(id)}
        />
        <ExpiryField expiredAt={user.expired_at} />
        <GigabytesField
          label={t("流量额度")}
          name="traffic_limit"
          value={limits.traffic}
          onChange={(event) =>
            setLimits({ ...limits, traffic: event.target.value })
          }
        />
        <InputField
          label={t("限速")}
          name="speed_limit"
          type="number"
          inputMode="numeric"
          min={1}
          suffix={t("Mbps")}
          placeholder={t("不限")}
          value={limits.speed}
          onChange={(event) =>
            setLimits({ ...limits, speed: event.target.value })
          }
        />
        <InputField
          label={t("设备数")}
          name="device_limit"
          type="number"
          inputMode="numeric"
          min={1}
          suffix={t("台")}
          placeholder={t("不限")}
          value={limits.devices}
          onChange={(event) =>
            setLimits({ ...limits, devices: event.target.value })
          }
        />
        {editingUsage ? (
          <>
            <GigabytesField
              label={t("已用上传")}
              name="upload"
              defaultValue={Traffic.toGigabytes(user.upload)}
              autoFocus
            />
            <GigabytesField
              label={t("已用下载")}
              name="download"
              defaultValue={Traffic.toGigabytes(user.download)}
            />
          </>
        ) : (
          <Button
            variant="outline"
            className="self-end"
            onClick={() => setEditingUsage(true)}
          >
            {t("修改已用流量")}
          </Button>
        )}
        <CheckboxField
          label={t("到期提醒")}
          name="remind_expire"
          fieldClassName="sm:col-start-1"
          defaultChecked={user.remind_expire}
        />
        <CheckboxField
          label={t("流量提醒")}
          name="remind_traffic"
          defaultChecked={user.remind_traffic}
        />
      </Section>
      <Section title={t("优惠与返佣")}>
        <DiscountField discount={user.discount} />
        <InviterField email={user.inviter_email} />
        <SelectField
          label={t("返佣方式")}
          name="commission_mode"
          defaultValue={user.commission_mode}
        >
          <option value="system">{t("跟随系统设置")}</option>
          <option value="every">{t("每笔订单")}</option>
          <option value="first">{t("仅首笔订单")}</option>
        </SelectField>
        <InputField
          label={t("返佣比例")}
          name="commission_rate"
          type="number"
          inputMode="numeric"
          min={0}
          max={100}
          suffix="%"
          placeholder={t("跟随系统设置")}
          defaultValue={user.commission_rate ?? ""}
        />
      </Section>
    </FormModal>
  )
}

function BalanceDialog({
  user,
  onDone,
  onClose,
}: DialogProps & { user: User }) {
  const [account, setAccount] = useState<BalanceAccount>("balance")
  const current = account === "balance" ? user.balance : user.commission_balance

  return (
    <FormModal
      title={t("调整余额")}
      submitLabel={t("调整")}
      onClose={onClose}
      onSubmit={async (values) => {
        const amount = values.cents("amount") ?? 0
        await usersApi.adjustBalance(user.id, {
          account,
          amount: values.text("direction") === "less" ? -amount : amount,
          current,
          note: values.text("note"),
        })
        onDone()
      }}
    >
      <UserEmail email={user.email} />
      <SelectField
        label={t("账户")}
        value={account}
        onChange={({ target }) => setAccount(target.value as BalanceAccount)}
      >
        <option value="balance">{t("余额")}</option>
        <option value="commission">{t("佣金余额")}</option>
      </SelectField>
      <div className="grid content-start gap-2 text-sm">
        <p className="leading-none font-medium">{t("当前金额")}</p>
        <p className="flex min-h-11 items-center text-base tabular-nums compact:min-h-9">
          {Money.format(current)}
        </p>
      </div>
      <SelectField label={t("调整方式")} name="direction">
        <option value="more">{t("增加")}</option>
        <option value="less">{t("减少")}</option>
      </SelectField>
      <MoneyField label={t("调整金额")} name="amount" required />
      <InputField
        fieldClassName="sm:col-span-2"
        label={t("备注（选填）")}
        name="note"
        maxLength={255}
        autoComplete="off"
      />
    </FormModal>
  )
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section
      aria-label={title}
      className="grid min-w-0 content-start gap-4 sm:col-span-2 sm:grid-cols-2"
    >
      <h3 className="mb-3 w-full min-w-fit border-b pb-2 font-medium whitespace-nowrap sm:col-span-2">
        {title}
      </h3>
      {children}
    </section>
  )
}

function UserEmail({ email }: { email: string }) {
  return (
    <p className="text-sm wrap-anywhere text-muted-foreground sm:col-span-2">
      <bdi>{email}</bdi>
    </p>
  )
}

function EmailField({ email }: { email?: string }) {
  return (
    <InputField
      fieldClassName="sm:col-span-2"
      label={t("邮箱")}
      name="email"
      type="email"
      autoComplete="off"
      defaultValue={email}
      required
    />
  )
}

function PasswordField({
  label,
  required = true,
}: {
  label: string
  required?: boolean
}) {
  return (
    <InputField
      fieldClassName="sm:col-span-2"
      label={label}
      name="password"
      type="password"
      autoComplete="new-password"
      minLength={8}
      maxLength={72}
      required={required}
    />
  )
}

function ExpiryField({ expiredAt = null }: { expiredAt?: string | null }) {
  return (
    <QuickExpiryField
      label={t("到期时间（留空为长期有效）")}
      name="expired_at"
      defaultIso={expiredAt}
      permanent
      extend
    />
  )
}

function GigabytesField(
  props: Omit<Parameters<typeof InputField>[0], "type" | "suffix">
) {
  return (
    <InputField
      type="number"
      inputMode="decimal"
      min={0}
      max={2 ** 30}
      step="any"
      suffix={t("GB")}
      required
      {...props}
    />
  )
}

function DiscountField({ discount = null }: { discount?: number | null }) {
  return (
    <InputField
      label={t("专属折扣（减免）")}
      name="discount"
      type="number"
      inputMode="numeric"
      min={0}
      max={100}
      suffix="%"
      placeholder={t("没有")}
      defaultValue={discount ?? ""}
    />
  )
}

function InviterField({ email = "" }: { email?: string }) {
  return (
    <InputField
      label={t("邀请人（选填）")}
      name="inviter_email"
      type="email"
      autoComplete="off"
      defaultValue={email}
    />
  )
}

function RemarksField({ remarks = "" }: { remarks?: string }) {
  return (
    <TextareaField
      fieldClassName="sm:col-span-2"
      label={t("备注（选填）")}
      name="remarks"
      maxLength={500}
      defaultValue={remarks}
    />
  )
}

function PlanField({
  plans,
  planId = null,
  onChange,
}: {
  plans: Plan[]
  planId?: number | null
  onChange?: (id: string) => void
}) {
  return (
    <SelectField
      label={t("套餐", { context: "item" })}
      name="plan_id"
      defaultValue={planId ?? ""}
      onChange={(event) => onChange?.(event.target.value)}
    >
      <option value="">{t("没有套餐")}</option>
      {plans.map((plan) => (
        <option key={plan.id} value={plan.id}>
          {plan.name}
        </option>
      ))}
    </SelectField>
  )
}
