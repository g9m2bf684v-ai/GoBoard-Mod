import { ApiClient } from "@goboard/shared/lib/api-client"
import type { Paging } from "@goboard/shared/lib/paging"

import { client } from "./client"

export interface BlacklistItem {
  id: number
  ip: string
  ip_region: string
  source: string
  reason: string
  hit_count: number
  last_blocked_at: string | null
  created_by: number | null
  expires_at: string | null
  created_at: string
  updated_at: string
}

export interface Activity {
  id: number
  user_id: number | null
  event_type: string
  ip_address: string
  ip_region: string
  raw_ua: string
  hour_start: string
  times: number
  first_at: string
  last_at: string
}

export interface Page<T> {
  items: T[]
  total: number
}

export const riskApi = {
  blacklist: (page: Paging, signal: AbortSignal) =>
    client.get<Page<BlacklistItem>>(
      ApiClient.withQuery("/risk/blacklist", { ...page }),
      signal
    ),
  addBlacklist: (ip: string, reason: string) =>
    client.post<null>("/risk/blacklist", { ip, reason }),
  removeBlacklist: (id: number) => client.delete(`/risk/blacklist/${id}`),
  activities: (
    page: Paging,
    filter: { event: string; ip: string; user_id: string },
    signal: AbortSignal
  ) =>
    client.get<Page<Activity>>(
      ApiClient.withQuery("/risk/activities", {
        ...page,
        event: filter.event,
        ip: filter.ip,
        user_id: filter.user_id,
      }),
      signal
    ),
}
