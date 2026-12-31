import "@goboard/shared/globals.css"

import { ErrorBoundary } from "@goboard/shared/components/error-boundary"

import { I18n, type Messages } from "@goboard/shared/lib/i18n"
import { StrictMode } from "react"
import { createRoot } from "react-dom/client"
import { createBrowserRouter, useRouteError } from "react-router"
import { RouterProvider } from "react-router/dom"

import { App } from "./App"
import { basePath } from "./base-path"

const locales = import.meta.glob<Messages>("./locales/*.json", {
  import: "default",
})

await I18n.start(["zh-CN", "en-US", "vi-VN", "ru-RU"], (language) =>
  locales[`./locales/${language}.json`]!()
)

function Rethrow(): never {
  throw useRouteError()
}

const router = createBrowserRouter(
  [{ path: "*", element: <App />, errorElement: <Rethrow /> }],
  { basename: basePath }
)

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <ErrorBoundary>
      <RouterProvider router={router} />
    </ErrorBoundary>
  </StrictMode>
)
