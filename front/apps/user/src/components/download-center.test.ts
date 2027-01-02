import type { ClientDownload } from "@goboard/shared/lib/clients"
import { describe, expect, it } from "vitest"

import { usableClientDownloads } from "./download-center"

const base: ClientDownload = {
  platform: "ios",
  name: "Nextin",
  description: "",
  url: "https://example.com/nextin",
  icon: "",
  use_site_logo: false,
  enabled: true,
}

describe("usableClientDownloads", () => {
  it("只保留已启用且链接为 http/https 的平台", () => {
    const items = usableClientDownloads([
      base,
      { ...base, platform: "android", enabled: false },
      { ...base, platform: "macos", url: "" },
      { ...base, platform: "windows", url: "javascript:alert(1)" },
      { ...base, platform: "linux", url: "http://example.com/linux" },
    ])
    expect(items.map((item) => item.platform)).toEqual(["ios", "linux"])
  })
})
