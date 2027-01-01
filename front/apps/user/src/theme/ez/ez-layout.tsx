import { Dialog } from "@base-ui/react/dialog"
import { Brand } from "@goboard/shared/components/brand"
import { Preferences } from "@goboard/shared/components/preferences"
import { Loading } from "@goboard/shared/components/query-view"
import { SkipLink } from "@goboard/shared/components/navigation"
import { useAutoRefresh, useQuery } from "@goboard/shared/hooks/use-query"
import { msg, t } from "@goboard/shared/lib/i18n"
import {
  Bell,
  Ellipsis,
  FileText,
  LifeBuoy,
  LogOut,
  MessagesSquare,
  Send,
  TicketPercent,
  X,
} from "lucide-react"
import { Suspense, useEffect, useRef, useState } from "react"
import { Link, NavLink, Outlet, useLocation } from "react-router"

import { ticketsApi } from "../../api/tickets"
import { CustomHtml } from "../../components/custom-html"
import { Crisp } from "../../crisp"
import { navigation, type UserNavGroup, type UserNavItem } from "../../navigation"
import { usePrivateConfig, useSiteConfig } from "../../site-config"
import { EzLanguageMenu, EzThemeToggle } from "./controls"

export function EzLayout() {
  const [open, setOpen] = useState(false)
  const config = useSiteConfig()
  const privateConfig = usePrivateConfig()
  const { pathname } = useLocation()
  const unread = useQuery((signal) => ticketsApi.unread(signal))
  useAutoRefresh(unread, false)

  const groups: UserNavGroup[] = navigation.map((group) => ({
    ...group,
    items: group.items.map((item) =>
      item.to === "/tickets" ? { ...item, pending: unread.data?.count } : item
    ),
  }))
  const links: UserNavItem[] = []
  if (privateConfig?.telegram_discuss_link) {
    links.push({
      to: privateConfig.telegram_discuss_link,
      label: msg("Telegram 讨论群"),
      icon: Send,
    })
  }
  if (config?.tos_url) {
    links.push({ to: config.tos_url, label: msg("服务条款"), icon: FileText })
  }
  if (links.length > 0) groups.push({ label: msg("其他"), items: links })
  const items = groups.flatMap(({ items }) => items)
  const primary = items.filter(({ primary }) => primary)
  const secondary = items.filter(({ primary }) => !primary)
  const current = [...items]
    .filter(({ to }) => to.startsWith("/"))
    .sort((a, b) => b.to.length - a.to.length)
    .find(({ to }) =>
      to === "/" ? pathname === "/" : pathname === to || pathname.startsWith(`${to}/`)
    )

  useEffect(() => {
    setOpen(false)
  }, [pathname])

  // 自定义 HTML 可能依赖客服脚本，配置更新后重新识别。
  useEffect(() => {
    const controller = new AbortController()
    Crisp.identify(controller.signal).catch(() => {})
    return () => {
      controller.abort()
      Crisp.signOut()
    }
  }, [config])

  const support = privateConfig?.telegram_discuss_link

  return (
    <div className="ez-shell">
      <SkipLink />
      <EzBackground url={config?.appearance.background_url} />
      <aside className="ez-sidebar">
        <Link to="/" className="ez-sidebar-brand">
          <Brand
            name={config?.name}
            logo={config?.logo_url}
            className="ez-brand"
          />
          {config?.description && (
            <span className="ez-sidebar-tagline">{config.description}</span>
          )}
        </Link>
        <EzNav groups={groups} />
        <div className="ez-sidebar-support">
          <span className="ez-support-icon">
            <LifeBuoy aria-hidden />
          </span>
          <p className="ez-support-title">{t("需要帮助？")}</p>
          <p className="ez-support-text">
            {t("遇到问题可以提交工单，我们会尽快处理。")}
          </p>
          <Link
            to={support || "/tickets"}
            {...(support && { target: "_blank", rel: "noreferrer" })}
            className="ez-support-link"
          >
            {support ? t("加入讨论群") : t("提交工单")}
          </Link>
        </div>
        <Link to="/logout" className="ez-sidebar-logout">
          <LogOut aria-hidden className="rtl:-scale-x-100" />
          {t("退出登录")}
        </Link>
      </aside>

      <div className="ez-main-column">
        <header className="ez-header">
          <div className="ez-header-inner">
            <Link to="/" className="ez-mobile-brand">
              <Brand
                name={config?.name}
                logo={config?.logo_url}
                className="ez-brand"
              />
            </Link>
            <div className="ez-header-title">
              <span className="ez-header-eyebrow">{t("会员中心")}</span>
              <span className="ez-header-heading">
                {current ? t(current.label) : config?.name}
              </span>
            </div>
            <div className="ez-header-actions ez-header-actions-desktop">
              <Link
                to="/notices"
                className="ez-icon-btn"
                aria-label={t("公告")}
                title={t("公告")}
              >
                <Bell aria-hidden />
              </Link>
              <Link
                to="/gift-cards"
                className="ez-icon-btn"
                aria-label={t("礼品卡")}
                title={t("礼品卡")}
              >
                <TicketPercent aria-hidden />
              </Link>
              <EzThemeToggle />
              <EzLanguageMenu />
            </div>
            <div className="ez-header-actions ez-header-actions-mobile">
              <EzLanguageMenu />
              <Link
                to="/notices"
                className="ez-icon-btn"
                aria-label={t("公告")}
                title={t("公告")}
              >
                <Bell aria-hidden />
              </Link>
              <Link
                to="/gift-cards"
                className="ez-icon-btn"
                aria-label={t("礼品卡")}
                title={t("礼品卡")}
              >
                <TicketPercent aria-hidden />
              </Link>
              <button
                type="button"
                className="ez-icon-btn relative"
                aria-label={t("打开菜单")}
                title={t("打开菜单")}
                onClick={() => setOpen(true)}
              >
                <Ellipsis aria-hidden />
                {secondary.some(({ pending }) => (pending ?? 0) > 0) && (
                  <span className="ez-icon-dot" aria-hidden />
                )}
              </button>
            </div>
          </div>
        </header>

        <main
          id="main"
          tabIndex={-1}
          className="ez-main"
        >
          <div className="ez-content">
            <Suspense fallback={<Loading />}>
              <Outlet context={unread.refresh} />
            </Suspense>
            <CustomHtml />
          </div>
        </main>

        <nav aria-label={t("主导航")} className="ez-mobile-nav">
          {primary.map(({ to, label, mobileLabel, icon: Icon }) => (
            <NavLink
              key={to}
              to={to}
              end={to === "/"}
              className="ez-mobile-tab"
            >
              <Icon aria-hidden />
              <span className="max-w-full truncate">
                {t(mobileLabel ?? label)}
              </span>
            </NavLink>
          ))}
          {secondary.length > 0 && (
            <button
              type="button"
              className={
                "ez-mobile-tab" +
                (secondary.some(
                  ({ to }) => pathname === to || pathname.startsWith(`${to}/`)
                )
                  ? " is-current"
                  : "")
              }
              aria-label={t("更多")}
              onClick={() => setOpen(true)}
            >
              <Ellipsis aria-hidden />
              <span>{t("更多")}</span>
              {secondary.some(({ pending }) => (pending ?? 0) > 0) && (
                <span className="ez-mobile-count" aria-hidden />
              )}
            </button>
          )}
        </nav>
      </div>

      <EzDrawer
        open={open}
        onOpenChange={setOpen}
        title={config?.name ?? ""}
        logo={config?.logo_url}
        groups={groups}
        discuss={support}
      />
    </div>
  )
}

function EzBackground({ url }: { url?: string }) {
  if (!url) return null
  return (
    <div aria-hidden className="ez-background">
      <div
        className="ez-background-image"
        style={{ backgroundImage: `url("${url}")` }}
      />
      <div className="ez-background-veil" />
    </div>
  )
}

// 侧栏和抽屉共用的导航列表。外部链接新标签打开。
function EzNav({
  groups,
  onNavigate,
}: {
  groups: UserNavGroup[]
  onNavigate?: () => void
}) {
  const { pathname } = useLocation()
  const nav = useRef<HTMLElement>(null)

  // 直接打开深层页面时，把当前菜单滚动到可见位置。
  useEffect(() => {
    nav.current
      ?.querySelector("[aria-current=page]")
      ?.scrollIntoView({ block: "nearest" })
  }, [pathname])

  return (
    <nav ref={nav} aria-label={t("主导航")} className="ez-nav">
      {groups.map(({ label, items }, index) => (
        <div key={label ?? index} className="ez-nav-group">
          {label && <p className="ez-nav-label">{t(label)}</p>}
          {items.map(({ to, label: name, icon: Icon, pending = 0 }) => {
            const content = (
              <>
                <Icon aria-hidden className="ez-nav-icon" />
                <span className="ez-nav-text">{t(name)}</span>
                {pending > 0 && (
                  <span className="ez-nav-count">{pending}</span>
                )}
              </>
            )
            return /^https?:/.test(to) ? (
              <a
                key={to}
                href={to}
                target="_blank"
                rel="noreferrer"
                className="ez-nav-link"
                onClick={onNavigate}
              >
                {content}
              </a>
            ) : (
              <NavLink
                key={to}
                to={to}
                end={to === "/"}
                className="ez-nav-link"
                onClick={onNavigate}
              >
                {content}
              </NavLink>
            )
          })}
        </div>
      ))}
    </nav>
  )
}

function EzDrawer({
  open,
  onOpenChange,
  title,
  logo,
  groups,
  discuss,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  title: string
  logo?: string
  groups: UserNavGroup[]
  discuss?: string
}) {
  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Backdrop className="ez-drawer-backdrop" />
        <Dialog.Popup className="ez-drawer">
          <div className="ez-drawer-head">
            <div className="ez-drawer-brand">
              <Brand name={title} logo={logo} className="ez-brand" />
            </div>
            <Dialog.Close
              render={
                <button
                  type="button"
                  className="ez-icon-btn"
                  aria-label={t("关闭菜单")}
                />
              }
            >
              <X aria-hidden />
            </Dialog.Close>
          </div>
          <Dialog.Title className="sr-only">{title}</Dialog.Title>
          <EzNav groups={groups} onNavigate={() => onOpenChange(false)} />
          <div className="ez-drawer-footer">
            {discuss && (
              <a
                href={discuss}
                target="_blank"
                rel="noreferrer"
                className="ez-drawer-support"
              >
                <Send aria-hidden className="size-4" />
                {t("加入 Telegram 讨论群")}
              </a>
            )}
            <div className="ez-drawer-prefs">
              <p className="ez-drawer-prefs-title">
                <MessagesSquare aria-hidden className="size-4" />
                {t("偏好设置")}
              </p>
              <Preferences />
            </div>
            <Link to="/logout" className="ez-drawer-logout">
              <LogOut aria-hidden />
              {t("退出登录")}
            </Link>
          </div>
        </Dialog.Popup>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
