import { useSyncExternalStore, type CSSProperties } from "react"

import { useEzTheme } from "../../theme"
import { useSiteConfig } from "../../site-config"
import { resolveEzSeason, type ResolvedEzSeason } from "./season"

const query = "(prefers-reduced-motion: reduce)"

function usePrefersReducedMotion() {
  return useSyncExternalStore(
    (onChange) => {
      const media = window.matchMedia(query)
      media.addEventListener("change", onChange)
      return () => media.removeEventListener("change", onChange)
    },
    () => window.matchMedia(query).matches,
    () => false
  )
}

const counts: Record<Exclude<ResolvedEzSeason, "default">, number> = {
  spring: 14,
  summer: 9,
  autumn: 12,
  winter: 16,
}

// 极轻的纯 CSS 季节装饰层。固定背景层，pointer-events-none，不拦截任何点击。
export function SeasonEffectLayer() {
  const config = useSiteConfig()
  const ezTheme = useEzTheme()
  const reducedMotion = usePrefersReducedMotion()
  const season = resolveEzSeason(config?.appearance.ez_season)

  if (
    !ezTheme ||
    !config?.appearance.ez_season_effect ||
    season === "default" ||
    reducedMotion
  ) {
    return null
  }

  return (
    <div
      aria-hidden="true"
      data-season={season}
      className="ez-season-effect pointer-events-none fixed inset-0 z-0 overflow-hidden"
    >
      {Array.from({ length: counts[season] }, (_, index) => {
        const x = (index * 37 + 11) % 100
        const delay = (index * 1.37) % 7
        const duration = season === "summer" ? 8 + (index % 6) : 9 + ((index * 1.7) % 9)
        const size = season === "winter" ? 3 + (index % 4) : 8 + (index % 6)
        const drift = (index % 2 === 0 ? 1 : -1) * (22 + (index % 5) * 9)
        const rotate = (index * 37) % 360
        const style = {
          left: `${x}%`,
          animationDelay: `${-delay}s`,
          animationDuration: `${duration}s`,
          "--size": `${size}px`,
          "--drift": `${drift}px`,
          "--rotate": `${rotate}deg`,
        } as CSSProperties
        return (
          <span
            key={index}
            style={style}
            className="ez-season-particle"
          />
        )
      })}
    </div>
  )
}
