import { client } from "./client"

export interface GuardTestResult {
  count: number
  names: string[]
}

export const guardApi = {
  testExternalClash: (input: {
    id: number
    enabled: boolean
    name: string
    url: string
    prefix: string
    filter_regex: string
    cache_minutes: number
    target_type: string
    target_plans: number[]
    target_users: string[]
    target_groups: number[]
    fetch_ua: string
    ua_whitelist: string[]
    ua_rule_ids: number[]
  }) => client.post<GuardTestResult>("/guard/external-clash/test", input),
  refreshExternalClash: () =>
    client.post<{ cleared: boolean }>("/guard/external-clash/refresh"),
}
