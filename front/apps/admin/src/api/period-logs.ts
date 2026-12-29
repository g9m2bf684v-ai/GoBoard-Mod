import { ApiClient } from "@goboard/shared/lib/api-client"
import type { Paging } from "@goboard/shared/lib/paging"

import { client, type Page } from "./client"

export type PeriodLogType = 1 | 2

export interface PeriodLog {
  id: number
  user_id: number
  user_email: string
  type: PeriodLogType
  order_id: number | null
  order_no: string
  plan_id: number | null
  plan_name: string
  new_plan_id: number | null
  new_plan_name: string
  deduct_days: number
  old_expired_at: number
  new_expired_at: number
  u: number
  d: number
  transfer_enable: number
  created_at: string
}

export interface PeriodLogFilter {
  type?: string
  keyword?: string
}

export const periodLogsApi = {
  list(
    page: Paging,
    filter: PeriodLogFilter,
    signal: AbortSignal
  ): Promise<Page<PeriodLog>> {
    return client.get(
      ApiClient.withQuery("/period-logs", {
        ...page,
        type: filter.type || undefined,
        keyword: filter.keyword || undefined,
      }),
      signal
    )
  },
}
