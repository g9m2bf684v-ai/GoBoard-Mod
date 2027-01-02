import { describe, expect, it } from "vitest"

import { crispColor, crispLocale, validCrispWebsiteID } from "./crisp"

describe("Crisp helpers", () => {
  it("maps all eight portal languages to Crisp locales", () => {
    expect(crispLocale("zh-CN")).toBe("zh-cn")
    expect(crispLocale("zh-TW")).toBe("zh-tw")
    expect(crispLocale("en-US")).toBe("en")
    expect(crispLocale("vi-VN")).toBe("vi")
    expect(crispLocale("ja-JP")).toBe("ja")
    expect(crispLocale("ko-KR")).toBe("ko")
    expect(crispLocale("ru-RU")).toBe("ru")
    expect(crispLocale("fa-IR")).toBe("fa")
  })

  it("maps seasons to Crisp theme colors", () => {
    expect(crispColor("default")).toBe("#f97316")
    expect(crispColor("spring")).toBe("#ec4899")
    expect(crispColor("summer")).toBe("#0ea5e9")
    expect(crispColor("autumn")).toBe("#d97706")
    expect(crispColor("winter")).toBe("#6366f1")
  })

  it("accepts only UUID-shaped website ids", () => {
    expect(validCrispWebsiteID("123e4567-e89b-12d3-a456-426614174000")).toBe(true)
    expect(validCrispWebsiteID("123E4567-E89B-12D3-A456-426614174000")).toBe(true)
    expect(validCrispWebsiteID("bad")).toBe(false)
    expect(validCrispWebsiteID("")).toBe(false)
    expect(validCrispWebsiteID("123e4567e89b12d3a456426614174000")).toBe(false)
  })
})
