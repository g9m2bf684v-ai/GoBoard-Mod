export type ClientPlatform = "windows" | "macos" | "ios" | "android" | "linux" | "harmony"

export type ClientDownloadGuideText = Record<string, string>

export interface ClientDownloadGuideStep {
  title: ClientDownloadGuideText
  desc: ClientDownloadGuideText
  note?: ClientDownloadGuideText
}

export interface ClientDownloadGuide {
  title: ClientDownloadGuideText
  intro: ClientDownloadGuideText
  steps: ClientDownloadGuideStep[]
}

export type TutorialLanguage =
  | "zh-CN"
  | "zh-TW"
  | "en"
  | "ja"
  | "ko"
  | "vi"
  | "ru"
  | "fa"

export const tutorialLanguages: { value: TutorialLanguage; label: string }[] = [
  { value: "zh-CN", label: "简体中文" },
  { value: "zh-TW", label: "繁體中文" },
  { value: "en", label: "English" },
  { value: "ja", label: "日本語" },
  { value: "ko", label: "한국어" },
  { value: "vi", label: "Tiếng Việt" },
  { value: "ru", label: "Русский" },
  { value: "fa", label: "فارسی" },
]

export function tutorialLanguageFromLocale(locale: string): TutorialLanguage {
  const value = locale.toLowerCase()
  if (value === "zh-tw" || value.startsWith("zh-hant")) return "zh-TW"
  if (value.startsWith("zh")) return "zh-CN"
  if (value.startsWith("en")) return "en"
  if (value.startsWith("ja")) return "ja"
  if (value.startsWith("ko")) return "ko"
  if (value.startsWith("vi")) return "vi"
  if (value.startsWith("ru")) return "ru"
  if (value.startsWith("fa")) return "fa"
  return "en"
}

export function resolveTutorialText(
  values: Record<string, string> | undefined,
  language: TutorialLanguage
) {
  if (!values) return ""
  const preferred = [language, "en", "zh-CN"]
  for (const item of preferred) {
    if (values[item]?.trim()) return values[item]
  }
  for (const { value } of tutorialLanguages) {
    if (values[value]?.trim()) return values[value]
  }
  return ""
}

export interface ClientDownload {
  id: string
  platform: ClientPlatform
  name: string
  subtitle: string
  /** @deprecated 旧数据兼容字段；后端始终返回 subtitle */
  description?: string
  url: string
  icon: string
  use_site_logo: boolean
  enabled: boolean
  order: number
  tutorial_title?: Record<string, string>
  tutorial_html?: Record<string, string>
  tutorial_configured?: boolean
  /** @deprecated 旧步骤教程，仅在迁移旧数据时使用 */
  guide?: ClientDownloadGuide
}

export const clientPlatforms: { value: ClientPlatform; label: string }[] = [
  { value: "ios", label: "iOS" },
  { value: "android", label: "Android" },
  { value: "macos", label: "macOS" },
  { value: "windows", label: "Windows" },
  { value: "linux", label: "Linux" },
  { value: "harmony", label: "HarmonyOS" },
]

export const clientPlatformLabels = Object.fromEntries(
  clientPlatforms.map(({ value, label }) => [value, label])
) as Record<ClientPlatform, string>
