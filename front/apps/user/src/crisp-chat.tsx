import { I18n } from "@goboard/shared/lib/i18n"
import { useEffect, useSyncExternalStore } from "react"

import { tokens } from "./api/client"
import { Crisp, crispColor, crispLocale, validCrispWebsiteID } from "./crisp"
import { usePrivateConfig, useSiteConfig } from "./site-config"
import { useEzTheme } from "./theme"
import { resolveEzSeason } from "./theme/ez/season"

export function useCrispChat() {
  const config = useSiteConfig()
  const privateConfig = usePrivateConfig()
  const ezTheme = useEzTheme()
  const token = useSyncExternalStore(tokens.subscribe, tokens.get)
  const websiteID = config?.crisp_website_id?.trim() ?? ""
  const enabled =
    config?.crisp_enabled === true && validCrispWebsiteID(websiteID)
  const locale = crispLocale(I18n.language)
  const season = ezTheme
    ? resolveEzSeason(config?.appearance.ez_season)
    : "default"

  useEffect(() => {
    if (!enabled) return
    Crisp.load(websiteID, locale)
    return () => Crisp.unload()
  }, [enabled, websiteID])

  useEffect(() => {
    if (!enabled) return
    Crisp.setLocale(locale)
  }, [enabled, locale])

  useEffect(() => {
    if (!enabled) return
    Crisp.setColor(crispColor(season))
  }, [enabled, season])

  useEffect(() => {
    if (token === null) {
      Crisp.signOut()
      return
    }
    const controller = new AbortController()
    Crisp.identify(controller.signal).catch(() => {})
    return () => controller.abort()
  }, [token, enabled, websiteID, privateConfig?.currency_symbol])
}

export function CrispChat() {
  useCrispChat()
  return null
}
