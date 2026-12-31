import { describe, expect, it } from "vitest"

import { inviteLink } from "./invite-link"

describe("inviteLink", () => {
  it("uses the configured main user site", () => {
    expect(inviteLink("https://user.example.com/", "ABCDEF", "https://staff.example.com")).toBe(
      "https://user.example.com/register?code=ABCDEF"
    )
  })

  it("falls back to the current origin and encodes the code", () => {
    expect(inviteLink("", "A+B", "https://panel.example.com")).toBe(
      "https://panel.example.com/register?code=A%2BB"
    )
  })

  it("returns an empty link before a code is generated", () => {
    expect(inviteLink("https://user.example.com", undefined)).toBe("")
  })
})
