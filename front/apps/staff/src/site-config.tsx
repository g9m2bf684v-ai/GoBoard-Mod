import { t } from "@goboard/shared/lib/i18n"
import { createContext, useContext } from "react"

export const ClientOnlyContext = createContext(false)

export function useClientOnly(): boolean {
  return useContext(ClientOnlyContext)
}

// 员工端需要隐藏订阅链接时统一显示这句说明。
export function ClientModeNote() {
  const clientOnly = useClientOnly()
  if (!clientOnly) return null
  return (
    <p className="text-xs wrap-anywhere text-muted-foreground">
      {t("已开启客户端模式，仅支持官方客户端")}
    </p>
  )
}
