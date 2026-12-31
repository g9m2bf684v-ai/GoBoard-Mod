// Invite links must point at the user site, not a staff-only sub-site host.
export function inviteLink(
  siteURL: string | null | undefined,
  code: string | null | undefined,
  origin?: string
): string {
  if (!code) return ""
  const base = (siteURL || origin || window.location.origin).replace(/\/+$/, "")
  return `${base}/register?code=${encodeURIComponent(code)}`
}
