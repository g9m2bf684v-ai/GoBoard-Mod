import tailwindcss from "@tailwindcss/vite"
import react from "@vitejs/plugin-react"
import { defineConfig } from "vite"

export default defineConfig({
  plugins: [react(), tailwindcss()],
  publicDir: "../../packages/shared/public",
  build: { license: true },
  experimental: {
    renderBuiltUrl: (_, { hostType }) =>
      hostType === "html" ? undefined : { relative: true },
  },
  server: {
    port: 5175,
    strictPort: true,
    proxy: { "/api": process.env.GOBOARD_API ?? "http://127.0.0.1:8080" },
  },
})
