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
