// 搜索菜单的使用记录：仅保存在当前浏览器，存储被禁用时静默降级。
// 以路由路径为 key，count 为打开次数，lastUsed 为最近一次打开的毫秒时间戳。
export interface CommandUsageEntry {
  count: number
  lastUsed: number
}

const USAGE_KEY = "goboard.admin.commandUsage"

export function readCommandUsage(): Record<string, CommandUsageEntry> {
  try {
    const raw = localStorage.getItem(USAGE_KEY)
    if (!raw) return {}
    const parsed: unknown = JSON.parse(raw)
    if (parsed === null || typeof parsed !== "object" || Array.isArray(parsed)) {
      return {}
    }
    const usage: Record<string, CommandUsageEntry> = {}
    for (const [key, value] of Object.entries(parsed)) {
      if (value === null || typeof value !== "object") continue
      const rawCount = (value as { count?: unknown }).count
      const rawLastUsed = (value as { lastUsed?: unknown }).lastUsed
      const count = Number(rawCount)
      const lastUsed = Number(rawLastUsed)
      if (!Number.isFinite(count) || count <= 0) continue
      usage[key] = {
        count,
        lastUsed: Number.isFinite(lastUsed) && lastUsed > 0 ? lastUsed : 0,
      }
    }
    return usage
  } catch {
    return {}
  }
}

export function recordCommandUsage(key: string) {
  if (!key) return
  try {
    const usage = readCommandUsage()
    const previous = usage[key]
    usage[key] = {
      count: (previous?.count ?? 0) + 1,
      lastUsed: Date.now(),
    }
    localStorage.setItem(USAGE_KEY, JSON.stringify(usage))
  } catch {
    // 浏览器禁止存储或空间已满时不影响正常跳转
  }
}

export const COMMAND_USAGE_KEY = USAGE_KEY
