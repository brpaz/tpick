package cart

import "testing"

func TestTotal(t *testing.T) {
	if got := Total([]int{1000, 2500}, 0); got != 3500 {
		t.Errorf("Total() = %d, want 3500", got)
	}
}

func TestTotalWithDiscount(t *testing.T) {
	if got := Total([]int{2000, 2000}, 25); got != 3000 {
		t.Errorf("Total() = %d, want 3000", got)
	}
}

// Fails on purpose, so the demo has a failure to show.
func TestFreeShippingAtThreshold(t *testing.T) {
	if got := Shipping(5000); got != 0 {
		t.Errorf("Shipping(5000) = %d, want 0", got)
	}
}
