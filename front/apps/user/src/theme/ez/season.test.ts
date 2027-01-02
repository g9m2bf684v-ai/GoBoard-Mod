import { describe, expect, it } from "vitest"

import { resolveEzSeason } from "./season"

describe("resolveEzSeason", () => {
  it("resolves auto across all 12 months", () => {
    const expected = {
      1: "winter",
      2: "winter",
      3: "spring",
      4: "spring",
      5: "spring",
      6: "summer",
      7: "summer",
      8: "summer",
      9: "autumn",
      10: "autumn",
      11: "autumn",
      12: "winter",
    } as const
    for (let month = 1; month <= 12; month++) {
      expect(resolveEzSeason("auto", new Date(2026, month - 1, 1))).toBe(
        expected[month as keyof typeof expected]
      )
    }
  })

  it("uses explicit seasons and default fallback", () => {
    expect(resolveEzSeason("spring")).toBe("spring")
    expect(resolveEzSeason("summer")).toBe("summer")
    expect(resolveEzSeason("autumn")).toBe("autumn")
    expect(resolveEzSeason("winter")).toBe("winter")
    expect(resolveEzSeason("default")).toBe("default")
    expect(resolveEzSeason("garbage")).toBe("default")
    expect(resolveEzSeason(undefined)).toBe("default")
  })
})
