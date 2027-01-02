import { describe, expect, it } from "vitest"

import type { Plan } from "./api/plans"
import { PlanPeriods, availablePlanCycles } from "./plan-periods"

const plan: Plan = {
  id: 1,
  name: "100GB",
  description: "",
  traffic_limit: 100,
  speed_limit: null,
  device_limit: null,
  reset_method: "never",
  prices: {
    weekly: 1000,
    monthly: 3000,
    quarterly: 8000,
    half_yearly: 15000,
    yearly: 28000,
    two_yearly: 52000,
    three_yearly: 76000,
    onetime: 9900,
    reset_traffic: 500,
  },
  tags: [],
  remaining: null,
  availability: "available",
  current: false,
  resettable: false,
  order_types: {},
}

describe("PlanPeriods cycle mapping", () => {
  it("maps every GoBoard period to the expected cycle group", () => {
    expect(PlanPeriods.cycleOf("weekly")).toBe("week")
    expect(PlanPeriods.cycleOf("monthly")).toBe("month")
    expect(PlanPeriods.cycleOf("quarterly")).toBe("quarter")
    expect(PlanPeriods.cycleOf("half_yearly")).toBe("long")
    expect(PlanPeriods.cycleOf("yearly")).toBe("long")
    expect(PlanPeriods.cycleOf("two_yearly")).toBe("long")
    expect(PlanPeriods.cycleOf("three_yearly")).toBe("long")
    expect(PlanPeriods.cycleOf("onetime")).toBe("onetime")
    expect(PlanPeriods.cycleOf("reset_traffic")).toBeUndefined()
  })

  it("returns only the periods in the selected cycle", () => {
    expect(PlanPeriods.inCycle(plan, "week")).toEqual(["weekly"])
    expect(PlanPeriods.inCycle(plan, "month")).toEqual(["monthly"])
    expect(PlanPeriods.inCycle(plan, "quarter")).toEqual(["quarterly"])
    expect(PlanPeriods.inCycle(plan, "long")).toEqual([
      "half_yearly",
      "yearly",
      "two_yearly",
      "three_yearly",
    ])
    expect(PlanPeriods.inCycle(plan, "onetime")).toEqual(["onetime"])
    expect(PlanPeriods.inCycle(plan, "all")).not.toContain("reset_traffic")
  })
})

describe("availablePlanCycles", () => {
  it("hides cycle tabs with no plans", () => {
    const monthly = { ...plan, prices: { monthly: 1000 } }
    expect(availablePlanCycles([monthly]).map(({ value }) => value)).toEqual([
      "all",
      "month",
    ])
    expect(availablePlanCycles([{ ...plan, prices: {} }])).toEqual([])
    expect(availablePlanCycles([plan]).map(({ value }) => value)).toEqual([
      "all",
      "week",
      "month",
      "quarter",
      "long",
      "onetime",
    ])
  })
})
