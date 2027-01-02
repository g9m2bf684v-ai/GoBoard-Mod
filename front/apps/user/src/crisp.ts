import { DateTime } from "@goboard/shared/lib/date-time"
import { t, type Language } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"

import { accountApi } from "./api/account"
import { tokens } from "./api/client"
import { subscriptionApi } from "./api/subscription"
import { CustomContent } from "./custom-content"
import type { ResolvedEzSeason } from "./theme/ez/season"

declare global {
  interface Window {
    $crisp?: { push: (command: unknown[]) => void }
    CRISP_WEBSITE_ID?: string
    CRISP_RUNTIME_CONFIG?: { locale?: string; [key: string]: unknown }
  }
}

const CRISP_SCRIPT_SRC = "https://client.crisp.chat/l.js"

const localeMap: Record<Language, string> = {
  "zh-CN": "zh-cn",
  "zh-TW": "zh-tw",
  "en-US": "en",
  "ja-JP": "ja",
  "ko-KR": "ko",
  "vi-VN": "vi",
  "ru-RU": "ru",
  "fa-IR": "fa",
}

const colorMap: Record<ResolvedEzSeason, string> = {
  default: "#f97316",
  spring: "#ec4899",
  summer: "#0ea5e9",
  autumn: "#d97706",
  winter: "#6366f1",
}

let managedScript: HTMLScriptElement | undefined

export function crispLocale(language: Language): string {
  return localeMap[language] ?? "en"
}

export function crispColor(season: ResolvedEzSeason): string {
  return colorMap[season]
}

export function validCrispWebsiteID(value: string): boolean {
  return /^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$/.test(
    value.trim()
  )
}

export class Crisp {
  // 只由用户端 App 根组件调用；同一页面只插入一个 Crisp 脚本。
  static load(websiteID: string, locale: string): void {
    window.CRISP_RUNTIME_CONFIG = {
      ...(window.CRISP_RUNTIME_CONFIG ?? {}),
      locale,
    }
    window.CRISP_WEBSITE_ID = websiteID
    window.$crisp =
      window.$crisp ??
      ([] as unknown as { push: (command: unknown[]) => void })

    if (document.querySelector(`script[src*="client.crisp.chat/l.js"]`)) return

    const script = document.createElement("script")
    script.src = CRISP_SCRIPT_SRC
    script.async = true
    script.dataset.crispManaged = "true"
    managedScript = script
    document.head.appendChild(script)
  }

  // 关闭配置或整个用户端卸载时清理，避免多个脚本和残留的客服浮窗。
  static unload(): void {
    if (!managedScript) return
    managedScript.remove()
    managedScript = undefined
    if (document.querySelector('script[src*="client.crisp.chat/l.js"]')) return
    document.querySelectorAll(".crisp-client").forEach((node) => node.remove())
    delete window.$crisp
    delete window.CRISP_WEBSITE_ID
    delete window.CRISP_RUNTIME_CONFIG
  }

  static setLocale(locale: string): void {
    window.CRISP_RUNTIME_CONFIG = {
      ...(window.CRISP_RUNTIME_CONFIG ?? {}),
      locale,
    }
    window.$crisp?.push(["config", "locale", [locale]])
  }

  static setColor(color: string): void {
    window.$crisp?.push(["config", "color:theme", [color]])
  }

  // 只推送基础客服资料；不发送密码、登录令牌或节点/订阅 UUID。
  static async identify(signal: AbortSignal): Promise<void> {
    await CustomContent.ready
    if (signal.aborted || !window.$crisp) return
    const [{ email, display_name, balance }, subscription] = await Promise.all([
      accountApi.profile(signal),
      subscriptionApi.get(signal),
    ])
    const planName = subscription.plan_name || t("我的套餐")
    const expireText = subscription.expired_at
      ? DateTime.formatDate(subscription.expired_at)
      : subscription.plan_name
        ? t("长期有效")
        : "-"
    const data = [
      ["plan", planName],
      ["balance", Money.format(balance)],
      ["expire", expireText],
    ]
    window.$crisp.push(["set", "user:email", [email]])
    window.$crisp.push(["set", "user:nickname", [display_name?.trim() || email]])
    window.$crisp.push(["set", "session:data", [data]])
  }

  // 已退出登录时结束会话，避免下一个使用者看到聊天记录。
  static signOut(): void {
    if (!tokens.get()) window.$crisp?.push(["do", "session:reset"])
  }
}
