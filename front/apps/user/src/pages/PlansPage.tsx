import { buttonVariants } from "@goboard/shared/components/button"
import { Card, CardContent, CardHeader } from "@goboard/shared/components/card"
import { EmptyState } from "@goboard/shared/components/empty-state"
import { PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { Tabs, type Tab } from "@goboard/shared/components/tabs"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { resetMethodNames, type Period } from "@goboard/shared/lib/billing"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { Limit, Traffic } from "@goboard/shared/lib/units"
import { Package } from "lucide-react"
import { useState, type ReactNode } from "react"
import { Link } from "react-router"

import { plansApi, type Plan } from "../api/plans"
import { cx } from "../components/download-icon"
import { unavailableReasons } from "../PlanInfo"
import {
  PlanPeriods,
  availablePlanCycles,
  type PlanCycle,
} from "../plan-periods"

export function PlansPage() {
  const plans = useQuery((signal) => plansApi.list(signal))

  return (
    <>
      <PageHeader title={t("套餐")} />
      <QueryView query={plans}>
        {(plans) => {
          const available = availablePlanCycles(plans)
          if (available.length === 0) {
            return <EmptyState>{t("暂无套餐")}</EmptyState>
          }
          const tabs: Tab[] = available.map(({ value, label }) => ({
            value,
            label: t(label),
            content: () => {
              const plansInCycle =
                value === "all"
                  ? plans.filter(
                      (plan) => PlanPeriods.subscription(plan).length > 0
                    )
                  : plans.filter(
                      (plan) => PlanPeriods.inCycle(plan, value).length > 0
                    )
              return (
                <PlanList
                  plans={plansInCycle}
                  group={value}
                  periods={(plan) => PlanPeriods.inCycle(plan, value)}
                />
              )
            },
          }))
          return (
            <Tabs
              label={t("套餐周期")}
              param="cycle"
              listClassName="gap-2"
              tabs={[tabs[0]!, ...tabs.slice(1)]}
            />
          )
        }}
      </QueryView>
    </>
  )
}

function PlanList({
  plans,
  group,
  periods,
}: {
  plans: Plan[]
  group: PlanCycle
  periods: (plan: Plan) => Period[]
}) {
  if (plans.length === 0) return <EmptyState>{t("暂无套餐")}</EmptyState>
  return (
    <ul className="grid gap-2.5 md:grid-cols-2 xl:grid-cols-3">
      {plans.map((plan) => (
        <li key={`${group}-${plan.id}`} className="min-w-0">
          <PlanCard plan={plan} periods={periods(plan)} group={group} />
        </li>
      ))}
    </ul>
  )
}

function PlanCard({
  plan,
  periods,
  group,
}: {
  plan: Plan
  periods: Period[]
  group: PlanCycle
}) {
  const [chosen, setChosen] = useState<Period>()
  const period = chosen && periods.includes(chosen) ? chosen : periods[0]
  const showChips = group === "long" && periods.length > 1
  const showCycle = group === "all" && period

  return (
    <Card
      size="sm"
      className={cx(
        "h-full gap-2 py-3",
        plan.current && "ring-2 ring-primary"
      )}
    >
      <CardHeader>
        <div className="flex items-start justify-between gap-2">
          <div className="flex min-w-0 items-center gap-2">
            <span className="grid size-7 shrink-0 place-items-center rounded-lg bg-primary/10 text-primary">
              <Package aria-hidden className="size-4" />
            </span>
            <div className="flex min-w-0 flex-wrap items-center gap-1.5">
              <h2
                className="min-w-0 truncate text-base leading-tight font-semibold"
                title={plan.name}
              >
                <bdi>{plan.name}</bdi>
              </h2>
              {showCycle && (
                <span className="rounded-full bg-muted px-1.5 py-0.5 text-[10px] leading-none font-medium text-muted-foreground">
                  {PlanPeriods.label(period)}
                </span>
              )}
            </div>
          </div>
          {period && (
            <p className="shrink-0 text-right leading-none whitespace-nowrap">
              <span className="text-[17px] font-semibold tabular-nums">
                {Money.format(plan.prices[period]!)}
              </span>
              <span className="ms-1 text-[11px] text-muted-foreground">
                / {PlanPeriods.label(period)}
              </span>
            </p>
          )}
        </div>
      </CardHeader>
      <CardContent className="grid gap-2">
        <dl className="flex flex-wrap gap-x-3 gap-y-1 text-xs leading-5">
          <Spec>
            <bdi>{Traffic.format(plan.traffic_limit)}</bdi>
          </Spec>
          <Spec>
            <bdi>
              {plan.speed_limit === null
                ? t("不限速")
                : t("限速 {{speed}}", {
                    speed: Limit.speed(plan.speed_limit),
                  })}
            </bdi>
          </Spec>
          <Spec>
            <bdi>
              {plan.device_limit === null || plan.device_limit <= 0
                ? t("不限设备")
                : t("{{count}} 台设备", { count: plan.device_limit })}
            </bdi>
          </Spec>
          <Spec label={plan.reset_method === "never" ? undefined : t("重置")}>
            <bdi>{t(resetMethodNames[plan.reset_method])}</bdi>
          </Spec>
          {plan.remaining !== null && (
            <Spec label={t("剩")}>
              <bdi>{I18n.number(plan.remaining)}</bdi>
            </Spec>
          )}
        </dl>
        <div className="flex flex-wrap items-center gap-2">
          {showChips && (
            <div className="flex flex-wrap gap-1">
              {periods.map((item) => (
                <button
                  key={item}
                  type="button"
                  aria-pressed={period === item}
                  className={cx(
                    "inline-flex h-6 items-center rounded-full border px-2 text-[11px] font-medium whitespace-nowrap transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring/60",
                    period === item
                      ? "border-primary/35 bg-primary/10 text-primary"
                      : "border-border bg-background text-muted-foreground hover:bg-muted hover:text-foreground"
                  )}
                  onClick={() => setChosen(item)}
                >
                  {PlanPeriods.label(item)}
                </button>
              ))}
            </div>
          )}
          <div className="ms-auto flex items-center gap-2">
            {plan.resettable && (
              <Link
                to={`/plans/${plan.id}?period=reset_traffic`}
                className="shrink-0 text-xs font-medium text-muted-foreground underline-offset-4 transition-colors hover:text-foreground hover:underline"
              >
                {t("重置流量")}
              </Link>
            )}
            <PurchaseLink plan={plan} period={period} />
          </div>
        </div>
      </CardContent>
    </Card>
  )
}

function Spec({
  label,
  children,
}: {
  label?: string
  children: ReactNode
}) {
  return (
    <div className="inline-flex items-baseline gap-1 whitespace-nowrap">
      {label && <dt className="text-muted-foreground">{label}</dt>}
      <dd className="m-0">{children}</dd>
    </div>
  )
}

function PurchaseLink({
  plan,
  period,
}: {
  plan: Plan
  period?: Period
}) {
  if (!period || plan.availability !== "available") {
    const reason = period ? plan.availability : "not_for_sale"
    return (
      <p className="flex min-h-8 items-center justify-center rounded-xl bg-muted px-3 py-2 text-center text-xs text-muted-foreground">
        {reason !== "available" && t(unavailableReasons[reason])}
      </p>
    )
  }
  const { text, name } = PlanPeriods.action(plan, period)
  return (
    <Link
      to={`/plans/${plan.id}?period=${period}`}
      aria-label={name}
      className={buttonVariants({
        className: "ez-plan-buy h-auto rounded-xl px-4 py-2 text-sm font-medium",
      })}
    >
      {text}
    </Link>
  )
}
