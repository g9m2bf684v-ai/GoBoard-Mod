import { client } from "./client"

export interface SubSitePermissions {
  custom_plan: boolean
  custom_order: boolean
  custom_describe_plan: boolean
  custom_email_password: boolean
  custom_traffic: boolean
  custom_expired: boolean
  custom_plan_id: boolean
  custom_status: boolean
  custom_speed_device: boolean
  custom_delete_user: boolean
  custom_subscribe_url: boolean
  custom_ticket: boolean
  custom_notice: boolean
  allowed_plan_ids: number[]
}

export const emptySubSitePermissions: SubSitePermissions = {
  custom_plan: false,
  custom_order: false,
  custom_describe_plan: false,
  custom_email_password: false,
  custom_traffic: false,
  custom_expired: false,
  custom_plan_id: false,
  custom_status: false,
  custom_speed_device: false,
  custom_delete_user: false,
  custom_subscribe_url: false,
  custom_ticket: false,
  custom_notice: false,
  allowed_plan_ids: [],
}

export interface SubSiteInput {
  staff_email: string
  domain: string
  staff_path: string
  enabled: boolean
  commission_percent: number
  permissions: SubSitePermissions
}

export interface SubSite extends SubSiteInput {
  id: number
  staff_id: number
  total_users: number
  created_at: string
  updated_at: string
}

export const subSitesApi = {
  list: (signal: AbortSignal) => client.get<SubSite[]>("/sub-sites", signal),
  create: (input: SubSiteInput) => client.post<SubSite>("/sub-sites", input),
  update: (id: number, input: SubSiteInput) =>
    client.put<SubSite>(`/sub-sites/${id}`, input),
  setEnabled: (id: number, enabled: boolean) =>
    client.put<null>(`/sub-sites/${id}/enabled`, { enabled }),
  delete: (id: number) => client.delete(`/sub-sites/${id}`),
}
