import type {
  OrderStatus,
  OrderType,
  Period,
  Prices,
} from "@goboard/shared/lib/billing"
import { ApiClient } from "@goboard/shared/lib/api-client"
import { msg } from "@goboard/shared/lib/i18n"
import type { Paging } from "@goboard/shared/lib/paging"

import { client } from "./client"

export type StaffClientStatus = "active" | "expired" | "traffic" | "banned"

export interface StaffClient {
  id: number
  email: string
  display_name: string
  banned: boolean
  expired_at: string | null
  active_devices: number
  device_count: number
  online_devices: number
  alive_ip: number
  plan_id: number | null
  upload: number
  download: number
  traffic_limit: number
  effective_device_limit: number
  status: StaffClientStatus
}

export interface StaffClientDetail extends StaffClient {
  remarks: string
  created_at: string
  last_online_at: string | null
  subscribe_url: string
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

export type StaffDeviceState = "active" | "revoked" | "idle"

export interface StaffManagedDevice {
  id: number
  user_id: number
  user_pubid: number
  user_email: string
  device_id: string
  name: string
  platform: string
  ua: string
  ip: string
  source: string
  status: number
  state: StaffDeviceState
  login_at: string | null
  last_active_at: string | null
  logout_at: string | null
  effective_device_limit: number
  device_count: number
  online_devices: number
  alive_ip: number
  created_at: string
}

export interface PlanOption {
  id: number
  name: string
  prices: Prices
}

export interface StaffDashboard {
  total_clients: number
  new_today: number
  new_this_month: number
  active_clients: number
  month_revenue: number
  total_revenue: number
  pending_orders: number
  waiting_tickets: number
  commission_balance: number
  commission_pending: number
  commission_earned: number
  invite_code: string
  invitee_count: number
  code_limit: number
  withdrawal_pending: boolean
  site_url: string
}

export type ApprovalSource =
  | "payment"
  | "admin_create"
  | "admin_approve"
  | "staff_create"
  | "balance"
  | "free_coupon"

export const approvalSources: Record<ApprovalSource, string> = {
  payment: msg("支付回调"),
  admin_create: msg("管理员创建"),
  admin_approve: msg("管理员手动审批"),
  staff_create: msg("员工创建"),
  balance: msg("余额支付"),
  free_coupon: msg("优惠券/免费"),
}

export interface CreatedOrderInfo {
  id: number
  order_no: string
  status: OrderStatus
  approval_source?: ApprovalSource
  plan_id: number
  plan_name: string
  period: Period
}

export interface StaffCreatedUser {
  email: string
  password: string
  order_id?: number
  order?: CreatedOrderInfo
}

export interface StaffUserQuota {
  daily_limit: number
  used_today: number
  remaining_today: number
  // Admin full-scope API calls are not limited by the Staff daily quota.
  unlimited?: boolean
}

export interface StaffCreateUserInput {
  email: string
  password: string
  plan_id: number | null
  period: Period | null
}

export interface StaffBatchCreateInput {
  email_suffix: string
  count: number
  password: string
  plan_id: number | null
  period: Period | null
}

export interface StaffBatchCreateResult {
  items: StaffCreatedUser[]
  quota: StaffUserQuota
}

export interface StaffCreateOrderInput {
  user_id: number
  plan_id: number
  period: Period
  total_amount: number | null
  auto_approve: boolean
}

export interface StaffOrder {
  id: number
  order_no: string
  client_id: number
  email: string
  plan_name: string
  total_amount: number
  handling_amount: number
  type: OrderType
  period: Period
  status: OrderStatus
  commission_amount: number
  commission_status: "pending" | "paid" | "invalid" | null
  approval_source: ApprovalSource | null
  created_at: string
  paid_at: string | null
  completed_at: string | null
}

export interface InviteCode {
  code: string
  visits: number
  created_at: string
  used: boolean
}

export interface StaffInviteOverview {
  codes: InviteCode[]
  code_limit: number
  code_reusable: boolean
  invitee_count: number
  commission_balance: number
  earned: number
  pending: number
  commission_rate: number
  first_order_only: boolean
  hold_days: number
  auto_confirm: boolean
  withdrawal_pending: boolean
  withdraw_enabled: boolean
  withdraw_min: number
  withdraw_methods: string[]
  site_url: string
}

export interface StaffCommission {
  id: number
  level: number
  email: string
  order_no: string
  order_amount: number
  amount: number
  created_at: string
}

export interface StaffWithdrawal {
  id: number
  amount: number
  method: string
  account: string
  status: "pending" | "approved" | "rejected"
  note: string
  ticket_id: number
  created_at: string
  reviewed_at: string | null
}

export interface StaffTicket {
  id: number
  client_id: number
  email: string
  subject: string
  level: "low" | "medium" | "high"
  status: "open" | "closed"
  reply_status: "waiting" | "replied"
  created_at: string
  last_message_at: string
  waiting_since: string | null
}

export interface StaffTicketMessage {
  id: number
  from_admin: boolean
  content: string
  created_at: string
}

export interface StaffTicketDetail {
  ticket: StaffTicket
  messages: StaffTicketMessage[]
}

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

export interface StaffSubSite {
  id: number
  domain: string
  staff_path: string
  enabled: boolean
  commission_percent: number
  permissions: SubSitePermissions
  total_users: number
  created_at: string
  updated_at: string
}

export const staffApi = {
  dashboard: (signal: AbortSignal) => client.get<StaffDashboard>("/dashboard", signal),
  plans: (signal: AbortSignal) => client.get<PlanOption[]>("/plans", signal),
  userQuota: (signal: AbortSignal) =>
    client.get<StaffUserQuota>("/users/quota", signal),
  createUser: (input: StaffCreateUserInput) =>
    client.post<StaffCreatedUser>("/users", input),
  createUsersBatch: (input: StaffBatchCreateInput) =>
    client.post<StaffBatchCreateResult>("/users/batch", input),
  managedDevices: (
    page: Paging,
    filter: { q?: string; status?: string },
    signal: AbortSignal
  ) =>
    client.get<Page<StaffManagedDevice>>(
      ApiClient.withQuery("/devices", { ...page, ...filter }),
      signal
    ),
  kickManagedDevice: (id: number) => client.post(`/devices/${id}/kick`),
  createOrder: (input: StaffCreateOrderInput) =>
    client.post<{ order_no: string }>("/orders", input),
  clients: (
    page: Paging,
    filter: { q?: string; status?: string; plan_id?: number | null },
    signal: AbortSignal
  ) =>
    client.get<Page<StaffClient>>(
      ApiClient.withQuery("/clients", { ...page, ...filter }),
      signal
    ),
  client: (pubid: number, signal: AbortSignal) =>
    client.get<StaffClientDetail>(`/clients/${pubid}`, signal),
  resetClientPassword: (pubid: number) =>
    client.post<{ password: string }>(`/clients/${pubid}/password`),
  resetClientSubscription: (pubid: number) =>
    client.post<{ subscribe_url?: string; client_only?: boolean }>(
      `/clients/${pubid}/reset-subscription`
    ),
  setClientBanned: (pubid: number, banned: boolean) =>
    client.post(`/clients/${pubid}/ban`, { banned }),
  setClientNotes: (pubid: number, remarks: string) =>
    client.put(`/clients/${pubid}/notes`, { remarks }),
  devices: (pubid: number, signal: AbortSignal) =>
    client.get<DeviceList>(`/clients/${pubid}/devices`, signal),
  kickDevice: (pubid: number, deviceID: number) =>
    client.delete(`/clients/${pubid}/devices/${deviceID}`),
  orders: (
    page: Paging,
    filter: { status?: string; client?: number | null },
    signal: AbortSignal
  ) =>
    client.get<Page<StaffOrder>>(
      ApiClient.withQuery("/orders", { ...page, ...filter }),
      signal
    ),
  invites: (signal: AbortSignal) =>
    client.get<StaffInviteOverview>("/invites", signal),
  generateInvite: () => client.post("/invites/generate"),
  commissions: (page: Paging, signal: AbortSignal) =>
    client.get<Page<StaffCommission>>(ApiClient.withQuery("/commissions", { ...page }), signal),
  withdrawals: (page: Paging, signal: AbortSignal) =>
    client.get<Page<StaffWithdrawal>>(ApiClient.withQuery("/withdrawals", { ...page }), signal),
  requestWithdrawal: (input: { amount: number; method: string; account: string }) =>
    client.post<{ ticket_id: number }>("/withdrawals", input),
  tickets: (
    page: Paging,
    filter: { status?: string; q?: string },
    signal: AbortSignal
  ) =>
    client.get<Page<StaffTicket>>(
      ApiClient.withQuery("/tickets", { ...page, ...filter }),
      signal
    ),
  ticket: (id: number, after: number, signal: AbortSignal) =>
    client.get<StaffTicketDetail>(
      ApiClient.withQuery(`/tickets/${id}`, { after }),
      signal
    ),
  replyTicket: (id: number, requestID: string, content: string) =>
    client.post(`/tickets/${id}/reply`, { request_id: requestID, content }),
  closeTicket: (id: number) => client.post(`/tickets/${id}/close`),
  subSites: (signal: AbortSignal) =>
    client.get<StaffSubSite[]>("/sub-sites", signal),
}
