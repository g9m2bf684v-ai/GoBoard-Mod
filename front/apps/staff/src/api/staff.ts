import { ApiClient } from "@goboard/shared/lib/api-client"
import type { Paging } from "@goboard/shared/lib/paging"

import { client } from "./client"

export interface StaffClient {
  id: number
  email: string
  display_name: string
  banned: boolean
  expired_at: string | null
  active_devices: number
}

export interface Page<T> {
  items: T[]
  total: number
}

export interface Device {
  id: number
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
  logout_type: string | null
  cooldown_until: string | null
  current: boolean
  created_at: string
}

export interface DeviceList {
  device_limit: number
  active_devices: number
  items: Device[]
}

export const staffApi = {
  clients: (page: Paging, q: string, signal: AbortSignal) =>
    client.get<Page<StaffClient>>(
      ApiClient.withQuery("/clients", { ...page, q }),
      signal
    ),
  devices: (pubid: number, signal: AbortSignal) =>
    client.get<DeviceList>(`/clients/${pubid}/devices`, signal),
  kickDevice: (pubid: number, deviceID: number) =>
    client.delete(`/clients/${pubid}/devices/${deviceID}`),
}
