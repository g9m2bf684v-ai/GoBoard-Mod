import { ApiClient } from "@goboard/shared/lib/api-client"
import type { Paging } from "@goboard/shared/lib/paging"

import { client, type Page } from "./client"

export interface AdminDevice {
  id: number
  user_id: number
  user_email: string
  device_id: string
  name: string
  platform: string
  ua: string
  ip: string
  source: string
  status: number
  login_at: string | null
  last_active_at: string | null
  logout_at: string | null
  created_at: string
}

export const devicesApi = {
  list: (page: Paging, q: string, signal: AbortSignal) =>
    client.get<Page<AdminDevice>>(
      ApiClient.withQuery("/devices", { ...page, q: q || undefined }),
      signal
    ),
  kick: (userID: number, deviceID: number) =>
    client.delete(`/users/${userID}/devices/${deviceID}`),
}
