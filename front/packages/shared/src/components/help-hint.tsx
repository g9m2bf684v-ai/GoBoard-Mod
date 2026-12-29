import { Tooltip } from "@base-ui/react/tooltip"
import { CircleHelp } from "lucide-react"
import type { ReactNode } from "react"

// 详细说明放在问号提示里，页面只保留简短描述。
export function HelpHint({
  label,
  children,
}: {
  label: string
  children: ReactNode
}) {
  return (
    <Tooltip.Provider delay={200}>
      <Tooltip.Root>
        <Tooltip.Trigger
          render={
            <button
              type="button"
              aria-label={label}
              className="inline-flex size-11 shrink-0 items-center justify-center rounded-full text-muted-foreground transition-colors outline-none hover:bg-muted hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/60 compact:size-6"
            >
              <CircleHelp className="size-4" aria-hidden />
            </button>
          }
        />
        <Tooltip.Portal>
          <Tooltip.Positioner sideOffset={6} className="z-60">
            <Tooltip.Popup className="max-w-xs rounded-md bg-foreground px-2.5 py-1.5 text-xs leading-relaxed text-balance text-background shadow-md">
              {children}
            </Tooltip.Popup>
          </Tooltip.Positioner>
        </Tooltip.Portal>
      </Tooltip.Root>
    </Tooltip.Provider>
  )
}
