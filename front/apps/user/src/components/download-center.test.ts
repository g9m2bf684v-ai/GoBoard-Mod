import type { ClientDownload } from "@goboard/shared/lib/clients"
import { describe, expect, it } from "vitest"

import { hasDownloadGuide, usableClientDownloads } from "./download-center"

const base: ClientDownload = {
  id: "ios",
  platform: "ios",
  name: "Nextin",
  subtitle: "App Store · iPhone & iPad",
  description: "",
  url: "https://example.com/nextin",
  icon: "",
  use_site_logo: false,
  enabled: true,
  order: 1,
  guide: { title: {}, intro: {}, steps: [] },
}

describe("usableClientDownloads", () => {
  it("只保留已启用且链接为 http/https 的平台", () => {
    const items = usableClientDownloads([
      base,
      { ...base, id: "android", platform: "android", order: 2, enabled: false },
      { ...base, id: "macos", platform: "macos", order: 3, url: "" },
      { ...base, id: "windows", platform: "windows", order: 4, url: "javascript:alert(1)" },
      { ...base, id: "linux", platform: "linux", order: 5, url: "http://example.com/linux" },
    ])
    expect(items.map((item) => item.platform)).toEqual(["ios", "linux"])
  })

  it("按后台 order 排序", () => {
    const items = usableClientDownloads([
      { ...base, id: "macos", platform: "macos", order: 3 },
      { ...base, id: "ios", platform: "ios", order: 1 },
      { ...base, id: "android", platform: "android", order: 2 },
    ])
    expect(items.map((item) => item.platform)).toEqual([
      "ios",
      "android",
      "macos",
    ])
  })
})

describe("hasDownloadGuide", () => {
  it("recognizes tutorial HTML and legacy guide content", () => {
    expect(hasDownloadGuide({ ...base, tutorial_html: { en: "<p>guide</p>" } })).toBe(true)
    expect(
      hasDownloadGuide({
        ...base,
        guide: {
          title: {},
          intro: {},
          steps: [{ title: { en: "Step" }, desc: {}, note: {} }],
        },
      })
    ).toBe(true)
  })

  it("returns false when both HTML and legacy guide are empty", () => {
    expect(hasDownloadGuide(base)).toBe(false)
    expect(
      hasDownloadGuide({ ...base, tutorial_html: { en: "  " }, guide: undefined })
    ).toBe(false)
  })
})
