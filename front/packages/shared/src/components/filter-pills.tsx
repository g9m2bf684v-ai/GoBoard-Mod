import type { LucideIcon } from "lucide-react"
import { useEffect, useLayoutEffect, useRef, useState } from "react"
import { cn } from "cn"

import { I18n } from "../lib/i18n"

export interface FilterPillItem<T extends string> {
  value: T
  label: string
  count?: number
  icon?: LucideIcon
}

// 列表筛选：横向滚动的胶囊按钮，可带数量。适合移动端，不折行。
export function FilterPills<T extends string>({
  label,
  value,
  onChange,
  items,
  className,
}: {
  label: string
  value: T
  onChange: (value: T) => void
  items: FilterPillItem<T>[]
  className?: string
}) {
  const list = useRef<HTMLDivElement>(null)
  const [more, setMore] = useState(false)

  function checkMore() {
    const element = list.current
    if (!element) return
    setMore(
      element.scrollWidth - element.clientWidth - Math.abs(element.scrollLeft) > 1
    )
  }

  useLayoutEffect(() => {
    if (!list.current) return
    const observer = new ResizeObserver(checkMore)
    observer.observe(list.current)
    return () => observer.disconnect()
  }, [])

  useEffect(() => {
    checkMore()
  }, [items.length])

  return (
    <div
      ref={list}
      role="group"
      aria-label={label}
      onScroll={checkMore}
      className={cn(
        "flex touch-pan-x [scrollbar-width:none] gap-2 overflow-x-auto overflow-y-hidden pb-0.5 overscroll-x-contain scroll-smooth",
        more &&
          "mask-r-from-[calc(100%-3rem)] rtl:mask-r-from-100% rtl:mask-l-from-[calc(100%-3rem)]",
        className
      )}
    >
      {items.map(({ value: itemValue, label: itemLabel, count, icon: Icon }) => {
        const active = value === itemValue
        return (
          <button
            key={itemValue}
            type="button"
            aria-pressed={active}
            onClick={() => onChange(itemValue)}
            className={cn(
              "inline-flex min-h-10 shrink-0 items-center gap-1.5 rounded-full border px-3 text-sm whitespace-nowrap transition-colors outline-none focus-visible:ring-3 focus-visible:ring-ring/60 compact:min-h-8 compact:px-2.5",
              active
                ? "border-primary/35 bg-primary/10 font-medium text-primary"
                : "border-border bg-background text-muted-foreground hover:bg-muted hover:text-foreground"
            )}
          >
            {Icon && <Icon className="size-4 shrink-0" aria-hidden />}
            {itemLabel}
            {count !== undefined && (
              <span className="text-xs tabular-nums opacity-70">
                ({I18n.number(count)})
              </span>
            )}
          </button>
        )
      })}
    </div>
  )
}
