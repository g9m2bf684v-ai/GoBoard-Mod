package billing

import (
	"testing"
	"time"
)

func TestUpgradeCreditIsCappedAndNoRefund(t *testing.T) {
	a := NewAmounts(10000, 0, nil, 15000, 0)
	if a.Surplus != 10000 || a.SurplusCredit != 0 || a.Total != 0 {
		t.Fatalf("amounts = %+v", a)
	}
	if a.Price != a.CouponDiscount+a.UserDiscount+(a.Surplus-a.SurplusCredit)+a.Balance+a.Total {
		t.Fatalf("order sum does not balance: %+v", a)
	}
	b := NewAmounts(10000, 1000, nil, 5000, 2000)
	if b.Surplus != 5000 || b.SurplusCredit != 0 || b.Total != 2000 {
		t.Fatalf("partial credit = %+v", b)
	}
	c := NewAmounts(10000, 0, nil, 0, 20000)
	if c.Total != 0 || c.Balance != 10000 || c.SurplusCredit != 0 {
		t.Fatalf("balance = %+v", c)
	}
}

func TestWeeklyPeriodAddsSevenDays(t *testing.T) {
	if !Weekly.Valid() {
		t.Fatal("weekly period must be valid")
	}
	start := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	got := AddPeriod(start, Weekly)
	want := start.Add(7 * 24 * time.Hour)
	if !got.Equal(want) {
		t.Fatalf("weekly add = %s, want %s", got, want)
	}
	if Weekly.Months() != 0 {
		t.Fatalf("weekly months = %d", Weekly.Months())
	}
}
