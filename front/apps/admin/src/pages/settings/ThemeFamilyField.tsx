import { LayoutDashboard, Sparkles } from "lucide-react"
import { msg, t } from "@goboard/shared/lib/i18n"

const themes = [
  {
    value: "classic",
    title: msg("GoBoard 默认主题"),
    description: msg("保留当前 React 用户端的布局与交互。"),
    icon: LayoutDashboard,
  },
  {
    value: "ez-goboard",
    title: msg("EZ-GoBoard 主题"),
    description: msg("采用 EZ 风格的暖色卡片、橙色强调与移动端优先布局。"),
    icon: Sparkles,
  },
] as const

// 用户端主题选择。字段名与后端 AppearanceSettings.ThemeID 一致，随外观设置一起保存。
export function ThemeFamilyField({
  name,
  value,
  onChange,
}: {
  name: string
  value: string
  onChange?: (value: string) => void
}) {
  return (
    <fieldset className="min-w-0 sm:col-span-2">
      <legend className="sr-only">{t("用户端主题")}</legend>
      <div className="grid gap-3 sm:grid-cols-2" aria-describedby="theme-family-hint">
        {themes.map(({ value: id, title, description, icon: Icon }) => (
          <label key={id} className="relative min-w-0 cursor-pointer">
            <input
              type="radio"
              name={name}
              value={id}
              checked={value === id}
              onChange={() => onChange?.(id)}
              className="peer sr-only"
            />
            <span className="grid gap-3 rounded-xl border p-3 transition-colors peer-checked:border-primary peer-checked:bg-primary/5 peer-focus-visible:ring-3 peer-focus-visible:ring-ring/60 has-[:focus-visible]:ring-3 has-[:focus-visible]:ring-ring/60">
              <span
                aria-hidden
                className={
                  id === "ez-goboard"
                    ? "flex h-24 gap-2 overflow-hidden rounded-lg bg-[#fff7ed] p-2 dark:bg-[#211810]"
                    : "flex h-24 gap-2 overflow-hidden rounded-lg bg-muted p-2"
                }
              >
                {id === "ez-goboard" ? (
                  <>
                    <span className="flex w-1/4 flex-col gap-1 rounded-md border border-orange-200/70 bg-white/80 p-1.5 dark:border-orange-900/60 dark:bg-white/5">
                      <span className="h-2 w-2/3 rounded-full bg-orange-500" />
                      <span className="h-1.5 w-full rounded-full bg-orange-200 dark:bg-orange-900/70" />
                      <span className="h-1.5 w-4/5 rounded-full bg-orange-200 dark:bg-orange-900/70" />
                    </span>
                    <span className="flex min-w-0 flex-1 flex-col gap-1.5">
                      <span className="h-7 rounded-md border border-orange-200/70 bg-gradient-to-br from-[#2b2118] to-[#4a2a12] p-1.5 dark:border-orange-900/60">
                        <span className="block h-full w-1/2 rounded-full bg-orange-400/80" />
                      </span>
                      <span className="flex min-w-0 flex-1 gap-1.5">
                        <span className="min-w-0 flex-1 rounded-md border border-orange-200/70 bg-white/85 dark:border-orange-900/60 dark:bg-white/5" />
                        <span className="w-1/3 rounded-md bg-orange-500" />
                      </span>
                    </span>
                  </>
                ) : (
                  <>
                    <span className="flex w-1/4 flex-col gap-1 rounded-md bg-card p-1.5 ring-1 ring-border">
                      <span className="h-2 w-2/3 rounded-full bg-foreground/70" />
                      <span className="h-1.5 w-full rounded-full bg-muted-foreground/25" />
                      <span className="h-1.5 w-4/5 rounded-full bg-muted-foreground/25" />
                    </span>
                    <span className="flex min-w-0 flex-1 flex-col gap-1.5">
                      <span className="h-7 rounded-md bg-card ring-1 ring-border" />
                      <span className="flex min-w-0 flex-1 gap-1.5">
                        <span className="min-w-0 flex-1 rounded-md bg-card ring-1 ring-border" />
                        <span className="min-w-0 flex-1 rounded-md bg-card ring-1 ring-border" />
                      </span>
                    </span>
                  </>
                )}
              </span>
              <span className="flex items-center gap-2 text-sm font-medium">
                <Icon
                  aria-hidden
                  className={
                    id === "ez-goboard"
                      ? "size-4 text-orange-600 dark:text-orange-400"
                      : "size-4 text-muted-foreground"
                  }
                />
                {t(title)}
              </span>
              <span className="text-xs leading-relaxed text-muted-foreground">
                {t(description)}
              </span>
            </span>
          </label>
        ))}
      </div>
      <p id="theme-family-hint" className="mt-2 text-xs text-muted-foreground">
        {t("选择后点击页面底部保存立即切换，无需重新构建后端。")}
      </p>
    </fieldset>
  )
}
