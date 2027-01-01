import { Brand } from "@goboard/shared/components/brand"
import { Button } from "@goboard/shared/components/button"
import { Preferences } from "@goboard/shared/components/preferences"
import { t } from "@goboard/shared/lib/i18n"
import { LogOut, Menu, X } from "lucide-react"
import { useEffect, useState } from "react"
import { NavLink, Outlet, useNavigate } from "react-router"

import { auth } from "./api/client"
import type { SiteConfig } from "./api/site"
import { navigation } from "./navigation"
import { ClientOnlyContext } from "./site-config"

export function Layout({ site }: { site?: SiteConfig }) {
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)
  useEffect(() => {
    document.title = site?.name ? `${site.name} · ${t("员工后台")}` : t("员工后台")
  }, [site])
  useEffect(() => {
    if (!open) return
    const close = (event: KeyboardEvent) => {
      if (event.key === "Escape") setOpen(false)
    }
    window.addEventListener("keydown", close)
    return () => window.removeEventListener("keydown", close)
  }, [open])

  function logout() {
    auth.logout()
    navigate("/login")
  }

  const links = navigation.flatMap((group) => group.items)
  const nav = (
    <nav className="grid gap-1">
      {links.map(({ to, label, icon: Icon }) => (
        <NavLink
          key={to}
          to={to}
          end={to === "/"}
          onClick={() => setOpen(false)}
          className={({ isActive }) =>
            `flex items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition-colors ${
              isActive
                ? "bg-primary text-primary-foreground"
                : "text-muted-foreground hover:bg-accent hover:text-foreground"
            }`
          }
        >
          <Icon className="size-4 shrink-0" />
          <span>{t(label)}</span>
        </NavLink>
      ))}
    </nav>
  )

  return (
    <div className="min-h-svh bg-muted/30">
      <header className="sticky top-0 z-20 border-b bg-background/95 backdrop-blur">
        <div className="mx-auto flex h-14 max-w-6xl items-center gap-2 px-3 sm:px-5">
          <Button
            variant="ghost"
            size="icon"
            className="md:hidden"
            aria-label={t("打开菜单")}
            onClick={() => setOpen(true)}
          >
            <Menu className="size-5" />
          </Button>
          <Brand
            className="min-w-0 flex-1"
            name={site?.name ? `${site.name} · ${t("员工后台")}` : t("员工后台")}
            logo={site?.logo_url}
          />
          <Preferences />
          <Button
            variant="ghost"
            size="sm"
            className="hidden sm:inline-flex"
            onClick={logout}
          >
            <LogOut className="size-4" />
            {t("退出登录")}
          </Button>
        </div>
      </header>

      {open && (
        <div className="fixed inset-0 z-30 md:hidden">
          <button
            type="button"
            aria-label={t("关闭菜单")}
            className="absolute inset-0 bg-black/40"
            onClick={() => setOpen(false)}
          />
          <aside className="absolute inset-y-0 start-0 flex w-72 max-w-[85vw] flex-col gap-4 border-e bg-background p-4 shadow-xl">
            <div className="flex items-center justify-between">
              <Brand name={site?.name ? `${site.name} · ${t("员工后台")}` : t("员工后台")} logo={site?.logo_url} />
              <Button
                variant="ghost"
                size="icon"
                aria-label={t("关闭菜单")}
                onClick={() => setOpen(false)}
              >
                <X className="size-5" />
              </Button>
            </div>
            {nav}
            <div className="mt-auto grid gap-2">
              <Button variant="outline" onClick={logout}>
                <LogOut className="size-4" />
                {t("退出登录")}
              </Button>
            </div>
          </aside>
        </div>
      )}

      <div className="mx-auto grid max-w-6xl gap-5 px-3 py-5 sm:px-5 md:grid-cols-[13rem_minmax(0,1fr)]">
        <aside className="hidden md:block">
          <div className="sticky top-20 rounded-xl border bg-background p-2">{nav}</div>
        </aside>
        <main className="min-w-0">
          <ClientOnlyContext value={!!site?.client_only}>
            <Outlet />
          </ClientOnlyContext>
        </main>
      </div>
    </div>
  )
}
