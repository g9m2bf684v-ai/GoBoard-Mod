import { client } from "./client"

export interface AuditRuleInput {
  name: string
  matches: string[]
  all_servers: boolean
  server_ids: number[]
}

export interface AuditRule extends AuditRuleInput {
  id: number
}

export const auditRulesApi = {
  list: (signal: AbortSignal) => client.get<AuditRule[]>("/audit-rules", signal),
  create: (input: AuditRuleInput) =>
    client.post<{ id: number }>("/audit-rules", input),
  update: (id: number, input: AuditRuleInput) =>
    client.put<null>(`/audit-rules/${id}`, input),
  delete: (id: number) => client.delete(`/audit-rules/${id}`),
}
