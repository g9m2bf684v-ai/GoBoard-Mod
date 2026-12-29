import { useSiteConfig } from "../site-config"

// Plain-text administrator notice. React escapes it; never use dangerouslySetInnerHTML here.
export function SiteNotice() {
  const notice = useSiteConfig()?.appearance.custom_notice.trim()
  if (!notice) return null
  return (
    <div
      role="note"
      className="border-b bg-primary/10 px-4 py-3 text-center text-sm wrap-anywhere whitespace-pre-line text-primary"
    >
      {notice}
    </div>
  )
}
