export type EzSeasonSetting =
  | "default"
  | "auto"
  | "spring"
  | "summer"
  | "autumn"
  | "winter"

export type ResolvedEzSeason =
  | "default"
  | "spring"
  | "summer"
  | "autumn"
  | "winter"

// 把 Admin 的季节设置解析成实际视觉季节。auto 按当前月份：3-5 春、6-8 夏、9-11 秋、12-2 冬。
export function resolveEzSeason(
  setting?: string,
  date: Date = new Date()
): ResolvedEzSeason {
  if (
    setting === "spring" ||
    setting === "summer" ||
    setting === "autumn" ||
    setting === "winter"
  ) {
    return setting
  }
  if (setting === "auto") {
    const month = date.getMonth() + 1
    if (month >= 3 && month <= 5) return "spring"
    if (month >= 6 && month <= 8) return "summer"
    if (month >= 9 && month <= 11) return "autumn"
    return "winter"
  }
  return "default"
}
