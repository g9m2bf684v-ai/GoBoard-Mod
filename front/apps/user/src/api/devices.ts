import { client } from "./client"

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

export const devicesApi = {
  list: (signal: AbortSignal) => client.get<DeviceList>("/devices", signal),
  remove: (id: number) => client.delete(`/devices/${id}`),
}
