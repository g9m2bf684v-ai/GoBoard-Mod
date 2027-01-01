import { client } from "./client"

// Oxrift policy documents are always JSON objects in the API, never JSON text.
export type JsonObject = Record<string, unknown>

export interface NodeError {
  node_id: number
  error: string
}

export interface Machine {
  id: number
  name: string
  enroll_expires_at?: string
  enrolled_at?: string
  hostname: string
  version: string
  ip: string
  last_seen_at?: string
  log_level: string
  update_version?: string
  update_id?: number
  update_error?: string
  node_errors: NodeError[]
  sort: number
  remark: string
  created_at: string
  updated_at: string
  enrolled: boolean
  online: boolean
  server_ids: number[]
}

export interface MachineInput {
  name: string
  server_ids: number[]
  log_level: string
  remark: string
}

export interface CreatedMachine {
  machine: Machine
  code: string
  expires_at: number
}

export interface NodeSummary {
  id: number
  name: string
  protocol: string
  machine_id?: number
  enabled: boolean
  sort: number
}

export interface NodeSettings {
  machine_id?: number
  listen_ip: string
  trusted_x_forwarded_for: string[]
  cert_mode: string
  cert_file: string
  key_file: string
  provider: string
  dns_env: string
  tls_cert?: string
  tls_key?: string
  reject_unknown_sni: boolean
  mtu: number
  server_port_range: string
  user_hint_is_mandatory: boolean
  audit_enable: boolean
  ss2022_mode: string
  oxrift_routing?: JsonObject
  oxrift_multiplex?: JsonObject
  oxrift_tuic?: JsonObject
  sort: number
  created_at?: string
  updated_at?: string
}

export interface NodeSettingsInput {
  listen_ip: string
  trusted_x_forwarded_for: string[]
  cert_mode: string
  cert_file: string
  key_file: string
  provider: string
  dns_env: string
  tls_cert: string
  tls_key: string
  reject_unknown_sni: boolean
  mtu: number
  server_port_range: string
  user_hint_is_mandatory: boolean
  audit_enable: boolean
  ss2022_mode: string
  oxrift_routing?: JsonObject
  oxrift_multiplex?: JsonObject
  oxrift_tuic?: JsonObject
}

export interface NodeSettingsView {
  enabled: boolean
  node_id: number
  protocol: string
  name: string
  node_token?: string
  machine_id?: number
  listen_ip: string
  trusted_x_forwarded_for: string[]
  cert_mode: string
  cert_file: string
  key_file: string
  provider: string
  dns_env: string
  tls_cert?: string
  tls_key?: string
  reject_unknown_sni: boolean
  mtu: number
  server_port_range: string
  user_hint_is_mandatory: boolean
  audit_enable: boolean
  ss2022_mode: string
  oxrift_routing?: JsonObject
  oxrift_multiplex?: JsonObject
  oxrift_tuic?: JsonObject
  sort: number
}

export const v2nodeApi = {
  machines: (signal: AbortSignal) => client.get<Machine[]>("/machines", signal),
  createMachine: (input: MachineInput) =>
    client.post<CreatedMachine>("/machines", input),
  updateMachine: (id: number, input: MachineInput) =>
    client.put<Machine>(`/machines/${id}`, input),
  enrollMachine: (id: number) =>
    client.post<CreatedMachine>(`/machines/${id}/enroll`),
  revokeMachine: (id: number) => client.post<null>(`/machines/${id}/revoke`),
  deleteMachine: (id: number) => client.delete(`/machines/${id}`),
  sortMachines: (ids: number[]) => client.post<null>("/machines/sort", { ids }),
  nodes: (signal: AbortSignal) =>
    client.get<NodeSummary[]>("/v2node/nodes", signal),
  sortNodes: (ids: number[]) =>
    client.post<null>("/v2node/nodes/sort", { ids }),
  nodeSettings: (id: number, signal?: AbortSignal) =>
    client.get<NodeSettingsView>(`/servers/${id}/v2node`, signal),
  saveNodeSettings: (id: number, input: NodeSettingsInput) =>
    client.put<NodeSettingsView>(`/servers/${id}/v2node`, input),
  deleteNodeSettings: (id: number) => client.delete(`/servers/${id}/v2node`),
}
