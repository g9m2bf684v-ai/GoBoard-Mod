package risk

import (
	"net/netip"
	"testing"
	"time"
)

func TestCounterDistinctUsersWithinWindow(t *testing.T) {
	now := time.Unix(1000, 0)
	c := newCounterSet(2, 5, func() time.Time { return now })
	ip := netip.MustParseAddr("203.0.113.1")
	for id := int64(1); id <= 5; id++ {
		if got := c.Add(ip, id, time.Minute); got != int(id) {
			t.Fatalf("Add %d = %d", id, got)
		}
	}
	if got := c.Add(ip, 5, time.Minute); got != 5 {
		t.Fatalf("duplicate user = %d", got)
	}
	if got := c.Add(ip, 6, time.Minute); got != 5 {
		t.Fatalf("bounded users = %d", got)
	}
	now = now.Add(2 * time.Minute)
	if got := c.Add(ip, 7, time.Minute); got != 1 {
		t.Fatalf("after window = %d", got)
	}
}

func TestCounterBoundedMemoryAndReset(t *testing.T) {
	c := newCounterSet(2, 8, time.Now)
	a, b, d := netip.MustParseAddr("198.51.100.1"), netip.MustParseAddr("198.51.100.2"), netip.MustParseAddr("198.51.100.3")
	c.Add(a, 1, time.Hour)
	c.Add(b, 1, time.Hour)
	c.Add(d, 1, time.Hour)
	if c.Len() > 2 {
		t.Fatalf("buckets = %d", c.Len())
	}
	c.Add(a, 4, time.Hour)
	c.ResetPrefix(netip.MustParsePrefix("198.51.100.0/24"))
	if c.Len() != 0 {
		t.Fatalf("after reset = %d", c.Len())
	}
}

func TestCounterSweep(t *testing.T) {
	now := time.Unix(1000, 0)
	c := newCounterSet(10, 8, func() time.Time { return now })
	c.Add(netip.MustParseAddr("203.0.113.2"), 1, time.Second)
	now = now.Add(2 * time.Second)
	c.Sweep()
	if c.Len() != 0 {
		t.Fatalf("after sweep = %d", c.Len())
	}
}
