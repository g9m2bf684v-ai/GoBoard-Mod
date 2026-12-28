package pubid

import "testing"

func TestNewInRangeAndUnique(t *testing.T) {
	seen := map[int64]bool{}
	for i := 0; i < 1000; i++ {
		v, err := New()
		if err != nil {
			t.Fatal(err)
		}
		if v < 1 || v > Max {
			t.Fatalf("out of range: %d", v)
		}
		if seen[v] {
			t.Fatalf("duplicate %d", v)
		}
		seen[v] = true
	}
}
