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
  state: "active" | "idle" | "revoked"
  login_at: string | null
  last_active_at: string | null
  logout_at: string | null
  cooldown_until: string | null
  effective_device_limit: number
  device_count: number
  online_devices: number
  alive_ip: number
  created_at: string
}

export interface AdminDeviceFilter {
  q?: string
  user?: string
  device?: string
  ip?: string
  status?: string
}

export const devicesApi = {
  list: (page: Paging, filter: AdminDeviceFilter, signal: AbortSignal) =>
    client.get<Page<AdminDevice>>(
      ApiClient.withQuery("/devices", {
        ...page,
        q: filter.q || undefined,
        user: filter.user || undefined,
        device: filter.device || undefined,
        ip: filter.ip || undefined,
        status: filter.status || undefined,
      }),
      signal
    ),
  kick: (deviceID: number) => client.post(`/devices/${deviceID}/kick`),
  kickUser: (userID: number) => client.post(`/devices/user/${userID}/kick`),
}
