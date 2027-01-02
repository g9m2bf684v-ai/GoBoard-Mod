import {
  durationNames,
  periodNames,
  periods,
  type Period,
} from "@goboard/shared/lib/billing"
import { msg, t } from "@goboard/shared/lib/i18n"

import type { Plan } from "./api/plans"

export type PlanCycle =
  | "all"
  | "week"
  | "month"
  | "quarter"
  | "long"
  | "onetime"

// 套餐列表的周期分组，顺序与界面标签一致
export const planCycles: { value: PlanCycle; label: string }[] = [
  { value: "all", label: msg("全部") },
  { value: "week", label: msg("1 周") },
  { value: "month", label: msg("1 个月") },
  { value: "quarter", label: msg("3 个月") },
  { value: "long", label: msg("长期") },
  { value: "onetime", label: msg("一次套餐") },
]

const cyclePeriods: Record<Exclude<PlanCycle, "all">, Period[]> = {
  week: ["weekly"],
  month: ["monthly"],
  quarter: ["quarterly"],
  long: ["half_yearly", "yearly", "two_yearly", "three_yearly"],
  onetime: ["onetime"],
}

// 只返回当前套餐列表里确实有商品的周期分组
export function availablePlanCycles(plans: Plan[]) {
  return planCycles.filter(({ value }) =>
    plans.some((plan) => PlanPeriods.inCycle(plan, value).length > 0)
  )
}

// 套餐出售的周期，按显示顺序排列
export class PlanPeriods {
  static recurring(this: void, { prices }: Plan): Period[] {
    return periods.filter(
      (period) =>
        period !== "onetime" &&
        period !== "reset_traffic" &&
        prices[period] !== undefined
    )
  }

  // 不含流量重置包
  static subscription(this: void, { prices }: Plan): Period[] {
    return periods.filter(
      (period) => period !== "reset_traffic" && prices[period] !== undefined
    )
  }

  // GoBoard 的 period 映射到列表周期分组；流量重置包不属于任何分组
  static cycleOf(this: void, period: Period): Exclude<PlanCycle, "all"> | undefined {
    return (Object.keys(cyclePeriods) as Exclude<PlanCycle, "all">[]).find(
      (cycle) => cyclePeriods[cycle].includes(period)
    )
  }

  // 套餐在某个分组下出售的周期，all 包含所有非重置周期
  static inCycle(this: void, plan: Plan, cycle: PlanCycle): Period[] {
    if (cycle === "all") return PlanPeriods.subscription(plan)
    return cyclePeriods[cycle].filter(
      (period) => plan.prices[period] !== undefined
    )
  }

  // 套餐卡片上的周期短标签，例如 1周 / 6个月 / 一次性
  static label(this: void, period: Period): string {
    if (period === "onetime") return t(periodNames.onetime)
    return t(durationNames[period] ?? periodNames[period])
  }

  // 购买该周期的按钮文字，name 为可访问名称
  static action(plan: Plan, period: Period): { text: string; name: string } {
    const name = { name: plan.name }
    if (plan.order_types[period] === "change") {
      return { text: t("更换"), name: t("更换为 {{name}}", name) }
    }
    return plan.current
      ? { text: t("续费"), name: t("续费 {{name}}", name) }
      : { text: t("购买"), name: t("购买 {{name}}", name) }
  }

  // 当前用户可以下单的周期
  static orderable(plan: Plan): Period[] {
    return [
      ...(plan.availability === "available"
        ? PlanPeriods.subscription(plan)
        : []),
      ...(plan.resettable ? (["reset_traffic"] as const) : []),
    ]
  }
}
