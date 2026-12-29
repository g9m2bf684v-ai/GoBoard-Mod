export type ClientPlatform = "windows" | "macos" | "ios" | "android" | "linux" | "harmony"

export interface ClientDownload {
  platform: ClientPlatform
  name: string
  url: string
  icon: string
}

export const clientPlatforms: { value: ClientPlatform; label: string }[] = [
  { value: "windows", label: "Windows" },
  { value: "macos", label: "macOS" },
  { value: "ios", label: "iOS" },
  { value: "android", label: "Android" },
  { value: "linux", label: "Linux" },
  { value: "harmony", label: "HarmonyOS" },
]

export const clientPlatformLabels = Object.fromEntries(
  clientPlatforms.map(({ value, label }) => [value, label])
) as Record<ClientPlatform, string>
