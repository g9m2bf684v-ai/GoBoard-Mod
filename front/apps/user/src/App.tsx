import { DirectionProvider } from "@base-ui/react/direction-provider"
import { Loading } from "@goboard/shared/components/query-view"
import {
  Logout,
  SignedIn,
  SignedOut,
} from "@goboard/shared/components/session"
import { ThemeProvider } from "@goboard/shared/components/theme-provider"
import { Toaster } from "@goboard/shared/components/toast"
import { useAutoRefresh, useQuery } from "@goboard/shared/hooks/use-query"
import { Money } from "@goboard/shared/lib/money"
import { page } from "@goboard/shared/lib/page"
import { Suspense, useLayoutEffect, useSyncExternalStore } from "react"
import { useTranslation } from "react-i18next"
import {
  BrowserRouter,
  Navigate,
  Outlet,
  Route,
  Routes,
  useLocation,
} from "react-router"

import { auth, tokens } from "./api/client"
import { siteApi, type SiteConfig } from "./api/site"
import { LoginLink } from "./login-link"
import { PrivateConfigContext, SiteConfigContext } from "./site-config"
import { SiteDocument } from "./site-document"
import { SiteNotice } from "./components/site-notice"
import { CrispChat } from "./crisp-chat"
import { EZ_THEME_ID } from "./theme"
import { resolveEzSeason } from "./theme/ez/season"

const Layout = page(() => import("./Layout"), "Layout")
const DownloadPage = page(() => import("./pages/DownloadPage"), "DownloadPage")

// 未登录时的页面，每个一行，键为路径
const guestPages = {
  "/login": page(() => import("./pages/LoginPage"), "LoginPage"),
  "/register": page(() => import("./pages/RegisterPage"), "RegisterPage"),
  "/forgot-password": page(
    () => import("./pages/ForgotPasswordPage"),
    "ForgotPasswordPage"
  ),
  "/mail-login": page(() => import("./pages/MailLoginPage"), "MailLoginPage"),
}

// 登录后的页面，每个一行，键为路径
const pages = {
  "/": page(() => import("./pages/HomePage"), "HomePage"),
  "/plans": page(() => import("./pages/PlansPage"), "PlansPage"),
  "/plans/:id": page(() => import("./pages/PlanPage"), "PlanPage"),
  "/orders": page(() => import("./pages/OrdersPage"), "OrdersPage"),
  "/orders/:no": page(() => import("./pages/OrderPage"), "OrderPage"),
  "/gift-cards": page(() => import("./pages/GiftCardsPage"), "GiftCardsPage"),
  "/servers": page(() => import("./pages/ServersPage"), "ServersPage"),
  "/notices": page(() => import("./pages/NoticesPage"), "NoticesPage"),
  "/notices/:id": page(() => import("./pages/NoticePage"), "NoticePage"),
  "/knowledge": page(() => import("./pages/KnowledgePage"), "KnowledgePage"),
  "/knowledge/:id": page(() => import("./pages/ArticlePage"), "ArticlePage"),
  "/tickets": page(() => import("./pages/TicketsPage"), "TicketsPage"),
  "/tickets/:id": page(() => import("./pages/TicketPage"), "TicketPage"),
  "/invites": page(() => import("./pages/InvitesPage"), "InvitesPage"),
  "/traffic": page(() => import("./pages/TrafficPage"), "TrafficPage"),
  "/devices": page(() => import("./pages/DevicesPage"), "DevicesPage"),
  "/account": page(() => import("./pages/AccountPage"), "AccountPage"),
}

export function App({ initialConfig }: { initialConfig?: SiteConfig }) {
  // 订阅语言变化，切换后重新渲染整棵树
  const { i18n } = useTranslation()
  const token = useSyncExternalStore(tokens.subscribe, tokens.get)
  const configQuery = useQuery(
    async (signal) => {
      const config = await siteApi.config(signal)
      SiteDocument.apply(config)
      return config
    },
    "",
    { retry: true }
  )
  // 管理员在主题配置中保存后，用户端最多一分钟内刷新主题、公告和品牌信息。
  useAutoRefresh(configQuery, false, 60_000)
  const config = configQuery.data ?? initialConfig
  const ezTheme = config?.appearance.theme_id === EZ_THEME_ID
  const season = ezTheme ? resolveEzSeason(config?.appearance.ez_season) : undefined

  // 主题样式挂在 html 上，弹窗和提示等 Portal 内容也能继承。若构建产物内嵌的
  // 首屏配置与接口结果不同，使用接口结果覆盖。
  useLayoutEffect(() => {
    const root = document.documentElement
    if (ezTheme) {
      root.dataset.uiTheme = EZ_THEME_ID
      root.dataset.themeVariant = "ez"
      root.dataset.season = season
    } else {
      delete root.dataset.uiTheme
      delete root.dataset.themeVariant
      delete root.dataset.season
    }
    return () => {
      delete root.dataset.uiTheme
      delete root.dataset.themeVariant
      delete root.dataset.season
    }
  }, [ezTheme, season])
  const { data: privateConfig } = useQuery(
    async (signal) => {
      if (token === null) return undefined
      const config = await siteApi.privateConfig(signal)
      Money.symbol = config.currency_symbol
      return config
    },
    token ?? "",
    { retry: true }
  )

  return (
    <DirectionProvider direction={i18n.dir()}>
      <ThemeProvider
        color={config?.appearance.theme_color}
        storageKey="goboard.user.theme"
        allowCustom={config?.appearance.allow_custom_theme !== false}
      >
        <SiteConfigContext value={config}>
          <PrivateConfigContext value={privateConfig}>
            <SiteNotice />
            <CrispChat />
            <BrowserRouter basename={import.meta.env.BASE_URL}>
              <Suspense fallback={<Loading />}>
                <Routes>
                  <Route element={<Guest />}>
                    {Object.entries(guestPages).map(([path, Page]) => (
                      <Route key={path} path={path} element={<Page />} />
                    ))}
                  </Route>
                  <Route path="/logout" element={<Logout auth={auth} />} />
                  <Route path="/download" element={<DownloadPage />} />
                  <Route
                    element={
                      <SignedIn tokens={tokens}>
                        <Layout />
                      </SignedIn>
                    }
                  >
                    {Object.entries(pages).map(([path, Page]) => (
                      <Route key={path} path={path} element={<Page />} />
                    ))}
                  </Route>
                  <Route path="*" element={<Navigate to="/" replace />} />
                </Routes>
              </Suspense>
            </BrowserRouter>
          </PrivateConfigContext>
        </SiteConfigContext>
      </ThemeProvider>
      <Toaster />
    </DirectionProvider>
  )
}

// 已登录时不停留在登录、注册等页面，用登录链接打开的转到链接指定的页面
function Guest() {
  const { hash } = useLocation()
  return (
    <SignedOut tokens={tokens} redirect={new LoginLink(hash).redirect}>
      <Outlet />
    </SignedOut>
  )
}
