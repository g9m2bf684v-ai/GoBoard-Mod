export interface SiteConfig {
  name: string
  description: string
  logo_url: string
}

export async function siteConfig(signal: AbortSignal): Promise<SiteConfig> {
  const response = await fetch("/api/v1/user/config", { signal })
  if (!response.ok) throw new Error("site config failed")
  const body = (await response.json()) as { data: SiteConfig }
  return body.data
}
