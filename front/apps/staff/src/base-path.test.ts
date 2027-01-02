import { describe, expect, it } from "vitest"

import { staffPathFromBasePath } from "./base-path"

describe("staffPathFromBasePath", () => {
  it("derives the staff_path from the active mount", () => {
    expect(staffPathFromBasePath("/abc123xyz/")).toBe("abc123xyz")
    expect(staffPathFromBasePath("/staff/")).toBe("staff")
  })

  it("returns an empty segment at the workspace root", () => {
    expect(staffPathFromBasePath("/")).toBe("")
  })
})
