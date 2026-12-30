import { afterEach, describe, expect, it, vi } from "vitest"

import {
  COMMAND_USAGE_KEY,
  readCommandUsage,
  recordCommandUsage,
} from "./command-history"

function memoryStorage(initial: Record<string, string> = {}): Storage {
  const data = new Map(Object.entries(initial))
  return {
    get length() {
      return data.size
    },
    clear: () => data.clear(),
    getItem: (key: string) => data.get(key) ?? null,
    key: (index: number) => [...data.keys()][index] ?? null,
    removeItem: (key: string) => void data.delete(key),
    setItem: (key: string, value: string) => void data.set(key, value),
  }
}

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe("command usage history", () => {
  it("reads malformed or non-positive entries safely", () => {
    vi.stubGlobal(
      "localStorage",
      memoryStorage({
        [COMMAND_USAGE_KEY]: JSON.stringify({
          "/users": { count: 2, lastUsed: 100 },
          "/broken": { count: "not-a-number", lastUsed: 100 },
          "/zero": { count: 0, lastUsed: 100 },
          "/array": [],
        }),
      })
    )
    expect(readCommandUsage()).toEqual({ "/users": { count: 2, lastUsed: 100 } })
    vi.stubGlobal("localStorage", memoryStorage({ [COMMAND_USAGE_KEY]: "{" }))
    expect(readCommandUsage()).toEqual({})
  })

  it("increments count and refreshes lastUsed", () => {
    vi.useFakeTimers()
    vi.setSystemTime(1000)
    vi.stubGlobal("localStorage", memoryStorage())
    recordCommandUsage("/external-nodes")
    expect(readCommandUsage()).toEqual({
      "/external-nodes": { count: 1, lastUsed: 1000 },
    })
    vi.setSystemTime(2000)
    recordCommandUsage("/external-nodes")
    expect(readCommandUsage()).toEqual({
      "/external-nodes": { count: 2, lastUsed: 2000 },
    })
  })

  it("does not throw when storage is blocked", () => {
    const blocked = {
      getItem: () => {
        throw new Error("blocked")
      },
      setItem: () => {
        throw new Error("blocked")
      },
    }
    vi.stubGlobal("localStorage", blocked)
    expect(readCommandUsage()).toEqual({})
    expect(() => recordCommandUsage("/users")).not.toThrow()
  })
})
