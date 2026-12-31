import { Loading } from "@goboard/shared/components/query-view"
import { Logout, SignedIn, SignedOut } from "@goboard/shared/components/session"
import { ThemeProvider } from "@goboard/shared/components/theme-provider"
import { Toaster } from "@goboard/shared/components/toast"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { Suspense } from "react"
import { Navigate, Route, Routes } from "react-router"

import { auth, tokens } from "./api/client"
import { siteConfig } from "./api/site"
import { Layout } from "./Layout"
import { AccountPage } from "./pages/AccountPage"
import { ClientDevicesPage } from "./pages/ClientDevicesPage"
import { ClientsPage } from "./pages/ClientsPage"
import { CommissionsPage } from "./pages/CommissionsPage"
import { DashboardPage } from "./pages/DashboardPage"
import { DevicesPage } from "./pages/DevicesPage"
import { LoginPage } from "./pages/LoginPage"
import { OrdersPage } from "./pages/OrdersPage"
import { SubSitesPage } from "./pages/SubSitesPage"
import { TicketPage } from "./pages/TicketPage"
import { TicketsPage } from "./pages/TicketsPage"

export function App() {
  const { data: site } = useQuery((signal) => siteConfig(signal), "")

  return (
    <ThemeProvider color="#4F46E5" storageKey="goboard.staff.theme">
      <Suspense fallback={<Loading />}>
        <Routes>
          <Route
            path="/login"
            element={
              <SignedOut tokens={tokens}>
                <LoginPage />
              </SignedOut>
            }
          />
          <Route path="/logout" element={<Logout auth={auth} />} />
          <Route
            element={
              <SignedIn tokens={tokens}>
                <Layout site={site} />
              </SignedIn>
            }
          >
            <Route path="/" element={<DashboardPage />} />
            <Route path="/clients" element={<ClientsPage />} />
            <Route path="/clients/:pubid" element={<ClientDevicesPage />} />
            <Route path="/devices" element={<DevicesPage />} />
            <Route path="/orders" element={<OrdersPage />} />
            <Route path="/commissions" element={<CommissionsPage />} />
            <Route path="/tickets" element={<TicketsPage />} />
            <Route path="/tickets/:id" element={<TicketPage />} />
            <Route path="/sub-sites" element={<SubSitesPage />} />
            <Route path="/account" element={<AccountPage />} />
          </Route>
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </Suspense>
      <Toaster />
    </ThemeProvider>
  )
}
