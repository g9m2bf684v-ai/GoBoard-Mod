import { useSiteConfig } from "./site-config"

// 用户端可选主题标识，与后端 AppearanceSettings.ThemeID 保持一致。
export const EZ_THEME_ID = "ez-goboard" as const

// 当前是否启用 EZ-GoBoard 主题。站点配置加载前按默认主题显示。
export function useEzTheme(): boolean {
  return useSiteConfig()?.appearance.theme_id === EZ_THEME_ID
}
