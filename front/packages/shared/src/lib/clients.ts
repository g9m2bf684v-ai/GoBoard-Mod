export type ClientPlatform = "windows" | "macos" | "ios" | "android" | "linux" | "harmony"

export interface ClientDownload {
  platform: ClientPlatform
  name: string
  description: string
  url: string
  icon: string
  use_site_logo: boolean
  enabled: boolean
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
