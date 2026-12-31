import { Button } from "@goboard/shared/components/button"
import {
  durationNames,
  durationPeriods,
  type Period,
  type Prices,
} from "@goboard/shared/lib/billing"
import { t } from "@goboard/shared/lib/i18n"

export function PlanPeriodChoice({
  prices,
  value,
  onChange,
}: {
  prices: Prices
  value: Period | null
  onChange: (period: Period) => void
}) {
  const available = durationPeriods.filter(
    (period) => prices[period] !== undefined
  )
  if (available.length === 0) {
    return (
      <p className="text-sm text-muted-foreground">
        {t("该套餐没有可用的购买周期")}
      </p>
    )
  }
  return (
    <div
      role="group"
      aria-label={t("套餐时长")}
      className="flex flex-wrap gap-2"
    >
      {available.map((period) => (
        <Button
          key={period}
          type="button"
          size="sm"
          variant={value === period ? "default" : "outline"}
          aria-pressed={value === period}
          onClick={() => onChange(period)}
        >
          {t(durationNames[period]!)}
        </Button>
      ))}
    </div>
  )
}
