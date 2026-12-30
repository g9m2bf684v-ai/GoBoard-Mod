import { describe, expect, it } from "vitest"

import { normalizeImportResult } from "./external-nodes"

describe("normalizeImportResult", () => {
  it("turns a nil errors slice (null in JSON) into an empty array", () => {
    expect(
      normalizeImportResult({ imported: 3, skipped: 0, errors: null as never })
    ).toEqual({ imported: 3, skipped: 0, errors: [] })
  })

  it("drops non-string entries and keeps valid messages", () => {
    expect(
      normalizeImportResult({
        imported: 1,
        skipped: 2,
        errors: ["bad node", 42 as never, null as never],
      })
    ).toEqual({ imported: 1, skipped: 2, errors: ["bad node"] })
  })

  it("falls back safely for a missing or malformed response", () => {
    expect(normalizeImportResult(null)).toEqual({
      imported: 0,
      skipped: 0,
      errors: [],
    })
    expect(
      normalizeImportResult({
        imported: "4" as never,
        skipped: undefined,
        errors: "nope" as never,
      })
    ).toEqual({ imported: 4, skipped: 0, errors: [] })
  })
})
