import { afterEach, describe, expect, it, vi } from "vitest"

import { isAppleDevice } from "./device"

function mockNavigator(value: {
  userAgent: string
  platform?: string
  maxTouchPoints?: number
}) {
  vi.stubGlobal("navigator", {
    userAgent: value.userAgent,
    platform: value.platform ?? "",
    maxTouchPoints: value.maxTouchPoints ?? 0,
  })
}

afterEach(() => vi.unstubAllGlobals())

describe("isAppleDevice", () => {
  it("recognizes iPhone, iPad, iPod, macOS and iPadOS desktop UA", () => {
    mockNavigator({ userAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X)" })
    expect(isAppleDevice()).toBe(true)
    mockNavigator({ userAgent: "Mozilla/5.0 (iPad; CPU OS 18_0 like Mac OS X)" })
    expect(isAppleDevice()).toBe(true)
    mockNavigator({ userAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)" })
    expect(isAppleDevice()).toBe(true)
    mockNavigator({
      userAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
      platform: "MacIntel",
      maxTouchPoints: 5,
    })
    expect(isAppleDevice()).toBe(true)
  })

  it("hides the Nextin card on Windows, Android and Linux", () => {
    mockNavigator({ userAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64)", platform: "Win32" })
    expect(isAppleDevice()).toBe(false)
    mockNavigator({ userAgent: "Mozilla/5.0 (Linux; Android 15; Pixel 8)", platform: "Linux armv8l" })
    expect(isAppleDevice()).toBe(false)
    mockNavigator({ userAgent: "Mozilla/5.0 (X11; Linux x86_64)", platform: "Linux x86_64" })
    expect(isAppleDevice()).toBe(false)
  })
})
