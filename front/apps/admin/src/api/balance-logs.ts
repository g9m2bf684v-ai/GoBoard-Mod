import { ApiClient } from "@goboard/shared/lib/api-client"
import type { Paging } from "@goboard/shared/lib/paging"

import { client } from "./client"

export type BalanceAccount = "balance" | "commission"

export interface BalanceLog {
  id: number
  user_id: number
  user_email: string
  account: BalanceAccount
  kind: string
  amount: number
  balance_after: number
  ref: string
  note: string
  created_at: string
  operator_email: string
}

export interface BalanceLogPage {
  items: BalanceLog[]
  total: number
  income: number
  expense: number
}

export interface BalanceLogFilter {
  account?: string
  kind?: string
  keyword?: string
}

export const balanceLogsApi = {
  list(
    page: Paging,
    filter: BalanceLogFilter,
    signal: AbortSignal
  ): Promise<BalanceLogPage> {
    return client.get(
      ApiClient.withQuery("/balance-logs", {
        ...page,
        account: filter.account || undefined,
        kind: filter.kind || undefined,
        keyword: filter.keyword || undefined,
      }),
      signal
    )
  },
}
