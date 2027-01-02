import { SwitchField } from "@goboard/shared/components/fields"
import { msg, t } from "@goboard/shared/lib/i18n"

const seasons: { value: string; label: string; dot: string; note?: string }[] = [
  {
    value: "default",
    label: msg("默认"),
    dot: "bg-[#f97316]",
  },
  {
    value: "auto",
    label: msg("自动 (按月份)"),
    dot: "bg-[conic-gradient(#ec4899_0_25%,#0ea5e9_0_50%,#d97706_0_75%,#6366f1_0)]",
    note: msg("3–5 春 / 6–8 夏 / 9–11 秋 / 12–2 冬"),
  },
  {
    value: "spring",
    label: msg("春季"),
    dot: "bg-[#ec4899]",
  },
  {
    value: "summer",
    label: msg("夏季"),
    dot: "bg-[#0ea5e9]",
  },
  {
    value: "autumn",
    label: msg("秋季"),
    dot: "bg-[#d97706]",
  },
  {
    value: "winter",
    label: msg("冬季"),
    dot: "bg-[#6366f1]",
  },
]

export function SeasonField({
  value,
  effect,
}: {
  value: string
  effect: boolean
}) {
  return (
    <fieldset className="min-w-0 sm:col-span-2">
      <legend className="mb-2 text-sm font-medium">{t("季节风格")}</legend>
      <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
        {seasons.map(({ value: id, label, dot, note }) => (
          <label key={id} className="relative min-w-0 cursor-pointer">
            <input
              type="radio"
              name="ez_season"
              value={id}
              defaultChecked={value === id}
              className="peer sr-only"
            />
            <span className="flex h-full min-w-0 items-start gap-2 rounded-xl border p-2.5 transition-colors peer-checked:border-primary peer-checked:bg-primary/5 peer-focus-visible:ring-3 peer-focus-visible:ring-ring/60 has-[:focus-visible]:ring-3 has-[:focus-visible]:ring-ring/60">
              <span
                aria-hidden
                className={`mt-0.5 size-3 shrink-0 rounded-full ${dot}`}
              />
              <span className="grid min-w-0 gap-1">
                <span className="text-sm leading-snug font-medium">
                  {t(label)}
                </span>
                {note && (
                  <span className="text-[10px] leading-snug text-muted-foreground">
                    {t(note)}
                  </span>
                )}
              </span>
            </span>
          </label>
        ))}
      </div>
      <div className="mt-4 grid gap-1.5">
        <SwitchField
          label={t("启用季节轻动画")}
          name="ez_season_effect"
          defaultChecked={effect}
        />
        <p className="text-xs leading-relaxed text-muted-foreground">
          {t(
            "仅显示很轻的装饰（樱花 / 雪 / 落叶 / 光束），设备启用减少动态效果时自动关闭。"
          )}
        </p>
      </div>
    </fieldset>
  )
}
