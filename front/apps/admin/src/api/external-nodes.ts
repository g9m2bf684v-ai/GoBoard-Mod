import { client } from "./client"

export interface ExternalNode {
  id: number
  name: string
  group_ids: number[]
  plan_ids: number[]
  show: boolean
  node_group_id: number | null
  sort: number
  allow_private: boolean
  protocol: string
  host: string
  port: number
  config: Record<string, unknown>
  client: Record<string, unknown>
  ddns_enabled: boolean
  ddns_domain: string
  ddns_source_domain: string
  ddns_update_url: string
  doh_conf_url: string
  proxy_dns_url: string
  proxy_url: string
  cf_api_token: string
  cf_api_token_set: boolean
  cf_zone_id: string
  ddns_record_type: "v4" | "v6" | "both"
  ddns_interval: number
  ddns_last_ip: string
  ddns_last_ipv6: string
  ddns_last_sync_at: string | null
  ddns_last_error: string
  health_enabled: boolean
  health_mode: "tcp" | "url" | "icmp" | "http"
  health_url: string
  health_interval: number
  health_timeout_ms: number
  health_state: string
  health_alert: boolean
  health_fail_count: number
  health_last_check_at: string | null
  health_last_latency_ms: number
  health_last_error: string
  health_next_retry_at: string | null
  created_at: string
  updated_at: string
}

export interface ExternalHeartbeat {
  checked_at: string
  ok: boolean
  status: string
  latency_ms: number
  error?: string
}

export interface ExternalHealthItem {
  node_id: number
  name: string
  ddns_domain: string
  probe_type: "url" | "tcp" | "icmp"
  ip_mode: "v4" | "v6" | "both"
  ip_port: string
  ip_ports: string[]
  status: "online" | "retrying" | "offline" | "error"
  consecutive_failures: number
  next_retry_at: string | null
  latency_ms: number
  uptime_24h: number | null
  heartbeats: ExternalHeartbeat[]
  last_checked_at: string | null
  last_doh_sync_at: string | null
  last_error: string
  health_state: string
  health_enabled: boolean
  ddns_enabled: boolean
  health_alert: boolean
  ddns_record_type: "v4" | "v6" | "both"
  port: number
  active_proxy_index?: number
  active_proxy_label?: string
  proxy_pool_total?: number
  proxy_pool_healthy?: number
}

export interface ExternalBulkDoHInput {
  proxy_dns_url: string
  doh_conf_url: string
  ddns_update_url: string
}

export interface ExternalBulkCloudflareInput {
  cf_api_token: string
  cf_zone_id: string
  cf_api_token_clear: boolean
}

export interface ExternalDDNSHistoryItem {
  id: number
  node_id: number
  record_type: "A" | "AAAA"
  old_ip: string
  new_ip: string
  port: number
  trigger_source: "manual" | "auto_health" | "schedule" | string
  changed_at: string
}

export interface ExternalNodeInput {
  name: string
  group_ids: number[]
  plan_ids: number[]
  show: boolean
  node_group_id: number | null
  sort: number
  allow_private: boolean
  protocol: string
  host: string
  port: number
  config: Record<string, unknown>
  client: Record<string, unknown>
  ddns_enabled: boolean
  ddns_domain: string
  ddns_source_domain: string
  ddns_update_url: string
  doh_conf_url: string
  proxy_dns_url: string
  proxy_url: string
  cf_api_token: string
  cf_api_token_clear: boolean
  cf_zone_id: string
  ddns_record_type: "v4" | "v6" | "both"
  ddns_interval: number
  health_enabled: boolean
  health_mode: "tcp" | "url" | "icmp" | "http"
  health_url: string
  health_interval: number
  health_timeout_ms: number
}

export const externalNodesApi = {
  list: (signal: AbortSignal) =>
    client.get<ExternalNode[]>("/external-nodes", signal),
  get: (id: number) => client.get<ExternalNode>(`/external-nodes/${id}`),
  create: (input: ExternalNodeInput) =>
    client.post<ExternalNode>("/external-nodes", input),
  update: (id: number, input: ExternalNodeInput) =>
    client.put<ExternalNode>(`/external-nodes/${id}`, input),
  delete: (id: number) => client.delete(`/external-nodes/${id}`),
  setShow: (id: number, show: boolean) =>
    client.post<null>(`/external-nodes/${id}/show`, { show }),
  sync: (id: number) => client.post<true>(`/external-nodes/${id}/sync`),
  health: (id: number) => client.post<true>(`/external-nodes/${id}/health`),
  healthList: (signal: AbortSignal) =>
    client.get<ExternalHealthItem[]>("/external-nodes/ddns-health", signal),
  history: (id: number, limit = 50) =>
    client.get<ExternalDDNSHistoryItem[]>(
      `/external-nodes/${id}/ddns-ip-history?limit=${limit}`
    ),
  batchSyncDoh: (ids: number[]) =>
    client.post<BatchSyncResult>("/external-nodes/batch-sync-doh", { ids }),
  batchSetShow: (ids: number[], show: boolean) =>
    client.post<{ updated: number }>("/external-nodes/batch-show", { ids, show }),
  batchSetNodeGroup: (ids: number[], node_group_id: number | null) =>
    client.post<{ updated: number }>("/external-nodes/batch-group", {
      ids,
      node_group_id,
    }),
  batchSetGroups: (ids: number[], group_ids: number[]) =>
    client.post<{ updated: number }>("/external-nodes/batch-groups", {
      ids,
      group_ids,
    }),
  batchSetProxy: (ids: number[], proxy_url: string) =>
    client.post<{ updated: number }>("/external-nodes/batch-proxy", {
      ids,
      proxy_url,
    }),
  batchDelete: (ids: number[]) =>
    client.post<{ deleted: number }>("/external-nodes/batch-delete", { ids }),
  batchSetDDNSEnabled: (ids: number[], enabled: boolean) =>
    client.post<{ updated: number }>("/external-nodes/batch-ddns", {
      ids,
      ddns_enabled: enabled ? 1 : 0,
    }),
  batchSetDDNSInterval: (ids: number[], minutes: number) =>
    client.post<{ updated: number }>("/external-nodes/batch-interval", {
      ids,
      ddns_interval: minutes,
    }),
  batchSetRecordType: (ids: number[], recordType: "v4" | "v6" | "both") =>
    client.post<{ updated: number }>("/external-nodes/batch-record-type", {
      ids,
      ddns_record_type: recordType,
    }),
  batchSetHealthInterval: (ids: number[], seconds: number) =>
    client.post<{ updated: number }>("/external-nodes/batch-interval", {
      ids,
      health_interval: seconds,
    }),
  batchSetHealthMode: (ids: number[], mode: "url" | "tcp" | "icmp") =>
    client.post<{ updated: number }>("/external-nodes/batch-health-mode", {
      ids,
      health_mode: mode,
    }),
  batchSetDoH: (ids: number[], input: ExternalBulkDoHInput) =>
    client.post<{ updated: number }>("/external-nodes/batch-doh", {
      ids,
      ...input,
    }),
  batchSetCloudflare: (ids: number[], input: ExternalBulkCloudflareInput) =>
    client.post<{ updated: number }>("/external-nodes/batch-cf", {
      ids,
      ...input,
    }),
  testProxy: (input: ProxyTestInput) =>
    client.post<ProxyTestResult>("/external-nodes/test-proxy", input),
}

export interface BatchSyncResult {
  synced: number
  failed: number
  errors: string[]
}

export interface ProxyTestInput {
  proxy_url: string
  proxy_dns_url: string
  ddns_source_domain: string
  allow_private: boolean
}

export interface ProxyTestDetail {
  label: string
  source: string
  ok: boolean
  latency_ms: number
  error?: string
}

export interface ProxyTestResult {
  ok: boolean
  latency_ms: number
  ip?: string
  error?: string
  total?: number
  healthy?: number
  failed?: number
  dns_failed?: number
  timed_out?: number
  active_label?: string
  details?: ProxyTestDetail[]
}

export interface ExternalNodeGroup {
  id: number
  name: string
  sort: number
  created_at: string
  updated_at: string
}

export interface ExternalNodeGroupInput {
  name: string
  sort: number
}

export interface ExternalImportInput {
  source: "clash" | "links"
  content: string
  group_ids: number[]
  plan_ids: number[]
  node_group_id: number | null
  show: boolean
  health_enabled: boolean
  allow_private: boolean
  proxy_dns_url: string
  proxy_url: string
  doh_conf_url: string
  ddns_enabled: boolean
  cf_api_token: string
  cf_zone_id: string
  ddns_domain_suffix: string
  ddns_record_type: "v4" | "v6" | "both"
  ddns_interval: number
}

export interface ExternalImportResult {
  imported: number
  skipped: number
  errors: string[]
}

export const externalNodeGroupsApi = {
  list: (signal: AbortSignal) =>
    client.get<ExternalNodeGroup[]>("/external-node-groups", signal),
  create: (input: ExternalNodeGroupInput) =>
    client.post<ExternalNodeGroup>("/external-node-groups", input),
  update: (id: number, input: ExternalNodeGroupInput) =>
    client.put<ExternalNodeGroup>(`/external-node-groups/${id}`, input),
  delete: (id: number) => client.delete(`/external-node-groups/${id}`),
}

// The API serialises a nil Go slice as `"errors": null` when every node was
// imported. Normalise the whole result so the UI can always read `errors` as
// an array instead of dereferencing `.length` on null.
export function normalizeImportResult(
  response: Partial<ExternalImportResult> | null | undefined
): ExternalImportResult {
  return {
    imported: Number(response?.imported) || 0,
    skipped: Number(response?.skipped) || 0,
    errors: Array.isArray(response?.errors)
      ? response.errors.filter((error): error is string => typeof error === "string")
      : [],
  }
}

export const externalNodesImportApi = {
  import: async (input: ExternalImportInput) =>
    normalizeImportResult(
      await client.post<Partial<ExternalImportResult> | null>(
        "/external-nodes/import",
        input
      )
    ),
}
