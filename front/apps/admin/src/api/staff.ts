import { client } from "./client"

export interface StaffOption {
  id: number
  email: string
}

export const staffApi = {
  list: (signal: AbortSignal) => client.get<StaffOption[]>("/staff", signal),
}
