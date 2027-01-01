import { t } from "@goboard/shared/lib/i18n"

import type { SiteConfig } from "../../api/site"

type Provider = NonNullable<SiteConfig["login_providers"]>[number]

function ProviderIcon({ id }: { id: string }) {
  if (id === "google") {
    return (
      <svg aria-hidden viewBox="0 0 24 24" className="size-5">
        <path
          fill="#4285F4"
          d="M21.6 12.23c0-.71-.06-1.4-.18-2.05H12v3.88h5.38a4.6 4.6 0 0 1-2 3.02v2.5h3.24c1.9-1.75 2.98-4.32 2.98-7.35Z"
        />
        <path
          fill="#34A853"
          d="M12 22c2.7 0 4.97-.9 6.62-2.42l-3.24-2.5c-.9.6-2.05.96-3.38.96-2.6 0-4.8-1.76-5.6-4.12H3.06v2.58A10 10 0 0 0 12 22Z"
        />
        <path
          fill="#FBBC05"
          d="M6.4 13.92A6 6 0 0 1 6.08 12c0-.67.12-1.32.32-1.92V7.5H3.06A10 10 0 0 0 2 12c0 1.61.39 3.14 1.06 4.5l3.34-2.58Z"
        />
        <path
          fill="#EA4335"
          d="M12 5.96c1.47 0 2.79.5 3.83 1.5l2.87-2.87C16.96 2.97 14.7 2 12 2a10 10 0 0 0-8.94 5.5l3.34 2.58c.8-2.36 3-4.12 5.6-4.12Z"
        />
      </svg>
    )
  }
  if (id === "telegram") {
    return (
      <svg aria-hidden viewBox="0 0 24 24" className="size-5">
        <circle cx="12" cy="12" r="10" fill="#229ED9" />
        <path
          fill="#fff"
          d="m16.87 7.58-2.2 10.38c-.16.73-.6.9-1.22.56l-3.36-2.48-1.62 1.56c-.18.18-.33.33-.67.33l.24-3.42 6.22-5.62c.27-.24-.06-.38-.42-.14l-7.69 4.84-3.31-1.04c-.72-.22-.73-.72.15-1.07l12.94-4.99c.6-.22 1.12.14.94.99Z"
        />
      </svg>
    )
  }
  return (
    <span
      aria-hidden
      className="grid size-5 place-items-center rounded-full bg-primary/10 text-xs font-semibold text-primary"
    >
      {Array.from(id || "?")[0]?.toUpperCase()}
    </span>
  )
}

// 只有后端返回可用登录方式时才渲染。GoBoard 未开启第三方登录时整个区域自动隐藏。
export function EzThirdPartyLogin({ providers }: { providers?: Provider[] }) {
  if (!providers || providers.length === 0) return null
  return (
    <section className="ez-auth-third-party" aria-labelledby="third-party-title">
      <div className="ez-auth-divider">
        <span id="third-party-title">{t("第三方登录")}</span>
      </div>
      <div className="ez-provider-row">
        {providers.map((provider) => (
          <a
            key={provider.id}
            href={provider.url}
            className="ez-provider-button"
            aria-label={provider.label}
            title={provider.label}
          >
            <ProviderIcon id={provider.id} />
          </a>
        ))}
      </div>
    </section>
  )
}
