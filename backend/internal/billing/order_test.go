package billing

import "testing"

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
