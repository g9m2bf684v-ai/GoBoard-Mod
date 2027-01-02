import { describe, expect, it } from "vitest"

import { proxyPoolEntryCount } from "./proxy-pool"

describe("proxyPoolEntryCount", () => {
  it("ignores blanks, comments, unsupported lines and duplicates", () => {
    const text = [
      "# comment",
      "",
      "socks5://user:pass@proxy.example.com:1080",
      "  socks5://user:pass@proxy.example.com:1080  ",
      "https://sub.example.com/sub?token=secret",
      "ftp://unsupported.example.com:21",
    ].join("\r\n")
    expect(proxyPoolEntryCount(text)).toBe(2)
  })
})
