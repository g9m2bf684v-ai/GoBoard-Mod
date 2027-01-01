export interface SiteConfig {
  name: string
  description: string
  logo_url: string
  // 开启后用户端只显示官方客户端下载，员工端也不展示订阅链接
  client_only: boolean
}

export async function siteConfig(signal: AbortSignal): Promise<SiteConfig> {
  const response = await fetch("/api/v1/user/config", { signal })
  if (!response.ok) throw new Error("site config failed")
  const body = (await response.json()) as { data: SiteConfig }
  return body.data
}
